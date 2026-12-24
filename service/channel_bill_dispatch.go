package service

import (
	"context"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/model"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

const channelBillTestDispatch = "channel_bill_test_dispatch"

type channelBillTestRunKey struct{}

type channelBillTestRun struct {
	actorID int
	trigger string
	taskID  string
}

func WithChannelBillTestRun(ctx context.Context, actorID int, trigger, taskID string) context.Context {
	return context.WithValue(ctx, channelBillTestRunKey{}, channelBillTestRun{actorID, trigger, taskID})
}

type channelBillDispatch struct {
	db      *gorm.DB
	attempt model.ChannelBillAttempt
}

var channelBillDispatches = make(chan channelBillDispatch, 4096)
var startChannelBillDispatchWriter sync.Once

func CaptureChannelBillHTTPDispatch(c *gin.Context, info *relaycommon.RelayInfo, at time.Time, response *http.Response, err error) {
	db := model.DB
	if info.ChannelMeta == nil || info.ChannelId <= 0 || db == nil || (!info.IsChannelTest && !model.ChannelBillSnapshotEnabled()) {
		return
	}
	outcome := "response"
	if response != nil && response.StatusCode >= 400 {
		outcome = "upstream_error"
	} else if err != nil || response == nil {
		outcome = "response_unknown"
	}
	attempt := model.ChannelBillAttempt{ID: common.GetUUID(), OccurredAt: at.Unix(), ChannelID: info.ChannelId, Model: info.GetUpstreamModelName(),
		Request: info.RequestId, Upstream: channelBillUpstreamRequestID(response), ActorID: info.UserId, Test: info.IsChannelTest, Outcome: outcome}
	if info.IsChannelTest {
		if info.IsPlayground {
			// Manual tests are wallet-backed calls. The settlement journal
			// delivers their log, so do not also count a diagnostic attempt.
			if attempt.Upstream == "" && response != nil {
				attempt.Upstream = common.BoundedUpstreamRequestID(response.Header.Get("Request-Id"))
			}
			c.Set(common.UpstreamRequestIdKey, attempt.Upstream)
			return
		}
		raw, _ := c.Get(channelBillTestDispatch)
		attempts, _ := raw.([]model.ChannelBillAttempt)
		c.Set(channelBillTestDispatch, append(attempts, attempt))
		return
	}
	startChannelBillDispatchWriter.Do(func() { go writeChannelBillDispatches() })
	select {
	case channelBillDispatches <- channelBillDispatch{db: db, attempt: attempt}:
	default:
		common.ReportOperationsFault("channel_bill_dispatch_queue_full")
	}
}

func FinishChannelBillTest(c *gin.Context, info *relaycommon.RelayInfo, actorID int, at time.Time, testCompleted bool, prompt, completion int, cost *model.ChannelBillCost) {
	db := model.DB
	if db == nil {
		return
	}
	raw, _ := c.Get(channelBillTestDispatch)
	attempts, _ := raw.([]model.ChannelBillAttempt)
	if len(attempts) == 0 {
		// A completed dedicated-transport test proves a call even when that
		// transport exposes no per-attempt callback.
		if !testCompleted {
			return
		}
		attempts = []model.ChannelBillAttempt{{ID: common.GetUUID(), OccurredAt: at.Unix(), ChannelID: info.ChannelId,
			Model: info.GetUpstreamModelName(), Request: info.RequestId, Upstream: common.BoundedUpstreamRequestID(c.GetString(common.UpstreamRequestIdKey)), Test: true}}
	}
	run := channelBillTestRun{actorID: actorID, trigger: "manual_single"}
	if c.Request != nil {
		if scoped, ok := c.Request.Context().Value(channelBillTestRunKey{}).(channelBillTestRun); ok {
			run = scoped
		}
	}
	for i := range attempts {
		attempts[i].ActorID, attempts[i].Trigger, attempts[i].TaskID = run.actorID, run.trigger, run.taskID
	}
	last := &attempts[len(attempts)-1]
	if testCompleted {
		last.Outcome = "test_completed"
		last.Prompt, last.Completion = int64(prompt), int64(completion)
	} else if last.Outcome == "response" {
		last.Outcome = "test_failed"
	}
	if cost != nil && last.Upstream == "" {
		last.Upstream = cost.Reference
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	err := model.SaveChannelBillDiagnostic(ctx, db, attempts, cost)
	cancel()
	if err != nil {
		common.ReportOperationsFault("channel_bill_test_dispatch_write")
		payload := channelBillDiagnosticDelivery{Attempts: attempts, Cost: cost}
		if retryErr := saveChannelBillDiagnosticRetry(channelBillDiagnosticRetryDir(), payload); retryErr != nil {
			common.ReportOperationsFault("channel_bill_test_dispatch_retry_write")
			logger.LogWarn(ctx, fmt.Sprintf("could not retain channel diagnostic attempt %s for retry: %v", last.ID, retryErr))
			return
		}
		logger.LogWarn(ctx, fmt.Sprintf("channel diagnostic attempt %s retained for retry", last.ID))
	}
}

func writeChannelBillDispatches() {
	for first := range channelBillDispatches {
		// Keep each event with the database that was active when it was observed.
		batches := map[*gorm.DB][]model.ChannelBillAttempt{first.db: {first.attempt}}
		timer := time.NewTimer(20 * time.Millisecond)
	collect:
		for range 99 {
			select {
			case event := <-channelBillDispatches:
				batches[event.db] = append(batches[event.db], event.attempt)
			case <-timer.C:
				break collect
			}
		}
		timer.Stop()
		for db, batch := range batches {
			for attempt := range 3 {
				ctx, cancel := context.WithTimeout(context.Background(), time.Second)
				err := model.SaveChannelBillAttempts(ctx, db, batch)
				cancel()
				if err == nil {
					break
				}
				if attempt == 2 {
					common.ReportOperationsFault("channel_bill_dispatch_write")
					break
				}
				time.Sleep(100 * time.Millisecond)
			}
		}
	}
}
