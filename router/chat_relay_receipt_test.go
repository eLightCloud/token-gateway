package router

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/controller"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/internal/failurereporttest"
	"github.com/QuantumNous/new-api/middleware"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/pkg/failurereport"
	"github.com/QuantumNous/new-api/relay/helper"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/config"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/QuantumNous/new-api/setting/perf_metrics_setting"
	"github.com/QuantumNous/new-api/setting/ratio_setting"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

type chatReceiptRecorder struct {
	*httptest.ResponseRecorder
	writeDeadlines int
	cancel         context.CancelFunc
	flushErr       error
}

func (r *chatReceiptRecorder) SetWriteDeadline(time.Time) error {
	r.writeDeadlines++
	return nil
}

func (r *chatReceiptRecorder) Write(data []byte) (int, error) {
	n, err := r.ResponseRecorder.Write(data)
	if r.cancel != nil && bytes.Contains(r.Body.Bytes(), []byte("test reply")) {
		r.cancel()
	}
	return n, err
}

func (r *chatReceiptRecorder) WriteString(data string) (int, error) {
	return r.Write([]byte(data))
}

func (r *chatReceiptRecorder) FlushError() error { return r.flushErr }

func TestChatReceiptPreservesFlushErrors(t *testing.T) {
	recorder := &chatReceiptRecorder{
		ResponseRecorder: httptest.NewRecorder(),
		flushErr:         errors.New("client flush failed"),
	}
	engine := gin.New()
	var streamErr error
	engine.POST("/chat/completions", controller.GuardChatRelay, func(c *gin.Context) {
		helper.SetEventStreamHeaders(c)
		streamErr = helper.StringData(c, "fixture chunk")
	})
	engine.ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, "/chat/completions", nil))
	require.ErrorIs(t, streamErr, recorder.flushErr)
}

func setupRelayReceiptTestDB(t *testing.T) {
	t.Helper()
	require.NoError(t, i18n.Init())
	// This fixture swaps Redis globals. Keep the unrelated metrics worker
	// from reading them after the request has finished.
	metricsEnabled := perf_metrics_setting.GetSetting().Enabled
	require.NoError(t, config.GlobalConfig.LoadFromDB(map[string]string{"perf_metrics_setting.enabled": "false"}))
	t.Cleanup(func() {
		require.NoError(t, config.GlobalConfig.LoadFromDB(map[string]string{"perf_metrics_setting.enabled": strconv.FormatBool(metricsEnabled)}))
	})
	dsn := os.Getenv("RELAY_RECEIPT_TEST_DSN")
	if dsn != "" {
		require.Regexp(t, `^(postgres://[^@]+@127\.0\.0\.1:[0-9]+|[^@]+@tcp\(127\.0\.0\.1:[0-9]+\))/relay_receipt_test_[a-z_0-9]+(\?.*)?$`, dsn)
	}
	t.Setenv("SQL_DSN", dsn)
	t.Setenv("LOG_SQL_DSN", "")
	t.Setenv("SQL_MAX_OPEN_CONNS", "1")

	beforeDB, beforeLogDB := model.DB, model.LOG_DB
	beforeMainType, beforeLogType := common.MainDatabaseType(), common.LogDatabaseType()
	beforePath, beforeMaster := common.SQLitePath, common.IsMasterNode
	beforeRedis, beforeMemory := common.RedisEnabled, common.MemoryCacheEnabled
	beforeLog, beforeExport := common.LogConsumeEnabled, common.DataExportEnabled
	beforeCount, beforeSecret := constant.CountToken, common.CryptoSecret
	beforeTrust := operation_setting.GetQuotaSetting().TrustQuotaUSD
	beforePrices := ratio_setting.ModelPrice2JSONString()
	beforeRatios := ratio_setting.ModelRatio2JSONString()
	beforeCompletion := ratio_setting.CompletionRatio2JSONString()
	t.Cleanup(func() {
		model.DB, model.LOG_DB = beforeDB, beforeLogDB
		common.SetDatabaseTypes(beforeMainType, beforeLogType)
		common.SQLitePath, common.IsMasterNode = beforePath, beforeMaster
		common.RedisEnabled, common.MemoryCacheEnabled = beforeRedis, beforeMemory
		common.LogConsumeEnabled, common.DataExportEnabled = beforeLog, beforeExport
		constant.CountToken, common.CryptoSecret = beforeCount, beforeSecret
		operation_setting.GetQuotaSetting().TrustQuotaUSD = beforeTrust
		require.NoError(t, ratio_setting.UpdateModelPriceByJSONString(beforePrices))
		require.NoError(t, ratio_setting.UpdateModelRatioByJSONString(beforeRatios))
		require.NoError(t, ratio_setting.UpdateCompletionRatioByJSONString(beforeCompletion))
	})

	common.SQLitePath = filepath.Join(t.TempDir(), "relay.db")
	if path := os.Getenv("RELAY_RECEIPT_TEST_SQLITE"); path != "" {
		require.True(t, strings.HasPrefix(filepath.Base(path), "relay_receipt_test_"))
		common.SQLitePath = path
	}
	common.IsMasterNode = true
	common.RedisEnabled, common.MemoryCacheEnabled = false, false
	common.LogConsumeEnabled, common.DataExportEnabled = true, false
	constant.CountToken = true
	common.CryptoSecret = "test-only-chat-receipts"
	operation_setting.GetQuotaSetting().TrustQuotaUSD = 0
	require.NoError(t, ratio_setting.UpdateModelPriceByJSONString(`{}`))
	require.NoError(t, ratio_setting.UpdateModelRatioByJSONString(`{"gpt-4o-mini":1}`))
	require.NoError(t, ratio_setting.UpdateCompletionRatioByJSONString(`{"gpt-4o-mini":1}`))
	for startup := range 2 {
		require.NoError(t, model.InitDB())
		require.NoError(t, model.InitLogDB())
		if os.Getenv("RELAY_RECEIPT_TEST_UPGRADE") == "true" {
			var original model.User
			require.NoError(t, model.DB.Where("username = ?", "released-user").First(&original).Error)
			assert.EqualValues(t, 45910, original.Quota)
			var historical model.Log
			require.NoError(t, model.LOG_DB.Where("request_id = ?", "released-log").First(&historical).Error)
			assert.EqualValues(t, original.Id, historical.UserId)
			assert.EqualValues(t, 40, historical.Quota)
			var token model.Token
			require.NoError(t, model.DB.Where(&model.Token{UserId: original.Id, Key: "released-token"}).First(&token).Error)
			assert.EqualValues(t, 500, token.RemainQuota)
		}
		if startup == 0 {
			require.NoError(t, model.CloseDB())
		}
	}
	t.Cleanup(func() { require.NoError(t, model.CloseDB()) })
	var version string
	switch common.MainDatabaseType() {
	case common.DatabaseTypeMySQL, common.DatabaseTypePostgreSQL:
		require.NoError(t, model.DB.Raw("SELECT VERSION()").Scan(&version).Error)
	default:
		require.NoError(t, model.DB.Raw("SELECT sqlite_version()").Scan(&version).Error)
	}
	t.Logf("real database %s version %s", common.MainDatabaseType(), version)
}

func TestChatRelayReceipt(t *testing.T) {
	setupRelayReceiptTestDB(t)

	const request = `{"model":"gpt-4o-mini","messages":[{"role":"user","content":"hello"}]}`
	const streamRequest = `{"model":"gpt-4o-mini","stream":true,"messages":[{"role":"user","content":"hello"}]}`
	const reply = `{"id":"fixture-response","model":"gpt-4o-mini","choices":[{"index":0,"message":{"role":"assistant","content":"test reply"},"finish_reason":"stop"}],"usage":{"prompt_tokens":8,"completion_tokens":2,"total_tokens":10}}`
	const chunk = `data: {"id":"fixture-stream","object":"chat.completion.chunk","model":"gpt-4o-mini","choices":[{"index":0,"delta":{"content":"test reply"},"finish_reason":"stop"}],"usage":{"prompt_tokens":8,"completion_tokens":2,"total_tokens":10}}` + "\n\n"
	var upstreamCalls atomic.Int32
	var leakedKey atomic.Bool
	firstEntered := make(chan struct{})
	streamRelease := make(chan struct{}, 2)
	releaseFirst := make(chan struct{})
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Idempotency-Key") != "" || r.Header.Get("X-Idempotency-Key") != "" {
			leakedKey.Store(true)
		}
		if upstreamCalls.Add(1) == 1 {
			close(firstEntered)
			<-releaseFirst
		}
		input, _ := io.ReadAll(r.Body)
		if bytes.Contains(input, []byte(`"stream":true`)) {
			w.Header().Set("Content-Type", "text/event-stream")
			if bytes.Contains(input, []byte("flush fixture")) {
				_, _ = io.WriteString(w, chunk+chunk)
				w.(http.Flusher).Flush()
				select {
				case <-streamRelease:
				case <-r.Context().Done():
					return
				}
			}
			if bytes.Contains(input, []byte("large reply")) {
				largeChunk := strings.Replace(chunk, "test reply", strings.Repeat("x", 256<<10), 1)
				for range 17 {
					_, _ = io.WriteString(w, largeChunk)
				}
			}
			_, _ = io.WriteString(w, chunk+"data: [DONE]\n\n")
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if bytes.Contains(input, []byte("large reply")) {
			_, _ = io.WriteString(w, strings.Replace(reply, "test reply", strings.Repeat("x", 4<<20), 1))
			return
		}
		_, _ = io.WriteString(w, reply)
	}))
	t.Cleanup(upstream.Close)
	t.Cleanup(func() {
		select {
		case <-releaseFirst:
		default:
			close(releaseFirst)
		}
	})
	service.InitHttpClient()

	user := model.User{Username: "receipt-user", AffCode: "rcpt", Group: "default",
		Role: common.RoleCommonUser, Status: common.UserStatusEnabled, Quota: 100000, Setting: `{"billing_preference":"wallet_only"}`}
	require.NoError(t, model.DB.Create(&user).Error)
	makeToken := func(key string) model.Token {
		token := model.Token{UserId: user.Id, Key: key, Status: common.TokenStatusEnabled,
			ExpiredTime: -1, RemainQuota: 10000}
		require.NoError(t, model.DB.Create(&token).Error)
		return token
	}
	firstToken, secondToken := makeToken("receiptfixtureone"), makeToken("receiptfixturetwo")
	headers := `{"*":""}`
	channel := model.Channel{Name: "receipt-upstream", Key: "localfixture", Type: constant.ChannelTypeOpenAI,
		Status: common.ChannelStatusEnabled, Group: "default", Models: "gpt-4o-mini", BaseURL: &upstream.URL, HeaderOverride: &headers}
	require.NoError(t, channel.Insert())

	var rejectSettlement atomic.Bool
	require.NoError(t, model.DB.Callback().Create().Before("gorm:create").Register("test:reject_settlement", func(tx *gorm.DB) {
		if journal, ok := tx.Statement.Dest.(*model.TaskSettlementJournal); ok && rejectSettlement.Load() && journal.Operation == model.TaskSettlementOperationSettle {
			_ = tx.AddError(fmt.Errorf("fixture rejects settlement"))
		}
	}))

	engine := gin.New()
	engine.Use(middleware.PanicRecover(), middleware.RequestId(), middleware.Version())
	engine.Use(func(c *gin.Context) {
		id := c.GetString(common.RequestIdKey)
		assert.NotEmpty(t, id)
		assert.Equal(t, id, c.Request.Context().Value(common.RequestIdKey))
		assert.Equal(t, id, c.Writer.Header().Get("X-Lighting-Request-Id"))
		c.Next()
	})
	SetRelayRouter(engine)
	call := func(token model.Token, key, payload string) *chatReceiptRecorder {
		recorder := &chatReceiptRecorder{ResponseRecorder: httptest.NewRecorder()}
		req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(payload))
		if key == "interrupted-stream" || strings.Contains(payload, "close after reply") {
			ctx, cancel := context.WithCancel(req.Context())
			defer cancel()
			recorder.cancel = cancel
			req = req.WithContext(ctx)
		}
		req.Header.Set("Authorization", "Bearer sk-"+token.Key)
		req.Header.Set("Content-Type", "application/json")
		if key != "" {
			req.Header.Set("Idempotency-Key", key)
			req.Header.Set("X-Idempotency-Key", key)
		}
		engine.ServeHTTP(recorder, req)
		return recorder
	}

	spool := enableFailureArchive(t)
	original := make(chan *chatReceiptRecorder, 1)
	go func() { original <- call(firstToken, "same-key", request) }()
	select {
	case <-firstEntered:
	case <-time.After(10 * time.Second):
		t.Fatal("first request did not reach upstream")
	}
	second := call(firstToken, "same-key", request)
	close(releaseFirst)
	var first *chatReceiptRecorder
	select {
	case first = <-original:
	case <-time.After(10 * time.Second):
		t.Fatal("first request did not complete")
	}
	require.Equal(t, http.StatusOK, first.Code, first.Body.String())
	assert.Equal(t, common.Version, first.Header().Get("X-Lighting-Version"))
	assert.Empty(t, first.Header().Get("X-New-Api-Version"))
	assert.Empty(t, first.Header().Get("X-Oneapi-Request-Id"))
	assert.Empty(t, first.Header().Get("X-Lighting-Attempt-Id"))
	assert.Empty(t, second.Header().Get("X-Lighting-Attempt-Id"))
	require.Equal(t, http.StatusOK, second.Code, second.Body.String())
	assert.NotEmpty(t, first.Header().Get(common.LightingRequestIDHeader))
	assert.NotEqual(t, first.Header().Get(common.LightingRequestIDHeader), second.Header().Get(common.LightingRequestIDHeader))
	assert.EqualValues(t, 2, upstreamCalls.Load())

	require.NoError(t, model.DB.Model(&firstToken).Updates(map[string]any{
		"model_limits_enabled": true, "model_limits": "gpt-4.1-mini",
	}).Error)
	modelDenied := call(firstToken, "same-key", request)
	assert.Equal(t, http.StatusForbidden, modelDenied.Code)
	assert.NotContains(t, modelDenied.Body.String(), "test reply")
	assert.Equal(t, http.StatusForbidden, call(firstToken, "authorized-later", request).Code)
	assert.EqualValues(t, 2, upstreamCalls.Load())
	require.NoError(t, model.DB.Model(&firstToken).Update("model_limits", "gpt-4o-mini").Error)
	allowed := call(firstToken, "same-key", request)
	require.Equal(t, http.StatusOK, allowed.Code, allowed.Body.String())
	assert.Equal(t, first.Body.String(), allowed.Body.String())

	other := call(secondToken, "same-key", request)
	require.Equal(t, http.StatusOK, other.Code, other.Body.String())
	assert.NotEqual(t, first.Header().Get(common.LightingRequestIDHeader), other.Header().Get(common.LightingRequestIDHeader))

	stream := call(firstToken, "same-key", streamRequest)
	require.Equal(t, http.StatusOK, stream.Code, stream.Body.String())
	require.Contains(t, stream.Body.String(), "data: [DONE]")
	assert.GreaterOrEqual(t, stream.writeDeadlines, 2, "stream data and terminal frame must reach the connection write budget")
	assert.Equal(t, "no", stream.Header().Get("X-Accel-Buffering"))

	for _, tc := range []struct {
		key     string
		payload string
		large   bool
		done    bool
	}{
		{"large-body", strings.Replace(request, "hello", "large reply", 1), true, false},
		{"large-stream", strings.Replace(streamRequest, "hello", "large reply", 1), true, true},
		{"interrupted-stream", streamRequest, false, false},
	} {
		t.Run(tc.key, func(t *testing.T) {
			response := call(firstToken, tc.key, tc.payload)
			require.Equal(t, http.StatusOK, response.Code)
			if tc.large {
				assert.Greater(t, response.Body.Len(), 4<<20)
			} else {
				assert.Contains(t, response.Body.String(), "test reply")
			}
			assert.Equal(t, tc.done, bytes.Contains(response.Body.Bytes(), []byte("data: [DONE]")))
			var log model.Log
			require.NoError(t, model.LOG_DB.First(&log, "request_id = ? AND type = ?", response.Header().Get(common.LightingRequestIDHeader), model.LogTypeConsume).Error)
			assert.Equal(t, 10, log.Quota)
		})
	}

	rejectSettlement.Store(true)
	failed := call(firstToken, "fault-key", request)
	require.Equal(t, http.StatusServiceUnavailable, failed.Code)
	assert.NotContains(t, failed.Body.String(), "test reply")
	var failedConsumeCount int64
	require.NoError(t, model.LOG_DB.Model(&model.Log{}).
		Where("request_id = ? AND type = ?", failed.Header().Get(common.LightingRequestIDHeader), model.LogTypeConsume).
		Count(&failedConsumeCount).Error)
	assert.Zero(t, failedConsumeCount)
	failedStream := call(firstToken, "", streamRequest)
	assert.Contains(t, failedStream.Body.String(), "billing_settlement_unavailable")
	assert.NotContains(t, failedStream.Body.String(), "data: [DONE]")

	require.NoError(t, model.DB.Model(&firstToken).Update("status", common.TokenStatusDisabled).Error)
	denied := call(firstToken, "same-key", request)
	assert.Equal(t, http.StatusUnauthorized, denied.Code)
	assert.NotContains(t, denied.Body.String(), "test reply")

	var logs []model.Log
	require.NoError(t, model.LOG_DB.Where("user_id = ? AND type = ?", user.Id, model.LogTypeConsume).Find(&logs).Error)
	require.Len(t, logs, 8)
	for _, log := range logs {
		assert.Equal(t, 10, log.Quota)
	}
	require.NoError(t, model.DB.First(&user, user.Id).Error)
	assert.EqualValues(t, 80, 100000-user.Quota)
	var walletMovements []model.WalletMovement
	require.NoError(t, model.DB.Where("user_id = ?", user.Id).Find(&walletMovements).Error)
	var walletDelta int64
	walletOperations := make(map[string]bool, len(walletMovements))
	for _, movement := range walletMovements {
		walletDelta += movement.Delta
		walletOperations[movement.OperationID] = true
	}
	assert.EqualValues(t, -80, walletDelta)
	for _, log := range logs {
		require.NotNil(t, log.BillingOperationId)
		assert.True(t, walletOperations[*log.BillingOperationId])
	}
	require.NoError(t, model.DB.First(&firstToken, firstToken.Id).Error)
	require.NoError(t, model.DB.First(&secondToken, secondToken.Id).Error)
	assert.EqualValues(t, 70, 10000-firstToken.RemainQuota)
	assert.EqualValues(t, 10, 10000-secondToken.RemainQuota)
	assert.EqualValues(t, 10, upstreamCalls.Load())
	assert.False(t, leakedKey.Load())
	var operations int64
	require.NoError(t, model.DB.Model(&model.RelayOperation{}).Count(&operations).Error)
	assert.Zero(t, operations)

	report, body := archivedClientResponse(t, spool, failed.Header().Get(common.LightingRequestIDHeader))
	assert.Equal(t, failed.Body.String(), body)
	for _, part := range report.Parts {
		if part.Direction == failurereport.Delivered {
			assert.Equal(t, http.StatusServiceUnavailable, part.HTTPStatus)
		}
	}
	_, body = archivedClientResponse(t, spool, failedStream.Header().Get(common.LightingRequestIDHeader))
	assert.Equal(t, failedStream.Body.String(), body)
	rejectSettlement.Store(false)
	jsonSuccess := call(secondToken, "fault-key", request)
	assert.Equal(t, first.Code, jsonSuccess.Code)
	assert.Equal(t, first.Body.String(), jsonSuccess.Body.String())
	_, _, _, err := failurereporttest.OpenSpool(spool, jsonSuccess.Header().Get(common.LightingRequestIDHeader))
	assert.ErrorIs(t, err, os.ErrNotExist)
	// Receiving the final byte and closing the connection is not a timeout.
	full := strings.Replace(request, "hello", "close after reply", 1)
	before := upstreamCalls.Load()
	for range 2 {
		require.Equal(t, http.StatusOK, call(secondToken, "", full).Code)
	}
	assert.Equal(t, before+2, upstreamCalls.Load())

	gateway := httptest.NewServer(engine)
	defer gateway.Close()
	readStream := func() (string, string) {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, gateway.URL+"/v1/chat/completions",
			strings.NewReader(strings.Replace(streamRequest, "hello", "flush fixture", 1)))
		require.NoError(t, err)
		req.Header.Set("Authorization", "Bearer sk-"+secondToken.Key)
		req.Header.Set("Content-Type", "application/json")
		resp, err := gateway.Client().Do(req)
		require.NoError(t, err)
		defer resp.Body.Close()
		require.Equal(t, http.StatusOK, resp.StatusCode)
		prefix := make([]byte, len("data: "))
		_, err = io.ReadFull(resp.Body, prefix)
		require.NoError(t, err, "the first event must arrive while upstream still waits")
		streamRelease <- struct{}{}
		rest, err := io.ReadAll(resp.Body)
		require.NoError(t, err)
		return string(prefix) + string(rest), resp.Header.Get(common.LightingRequestIDHeader)
	}
	got, successID := readStream()
	assert.Contains(t, got, "data: [DONE]")
	_, _, _, err = failurereporttest.OpenSpool(spool, successID)
	assert.ErrorIs(t, err, os.ErrNotExist)
	failurereport.Configure(`{"enabled":false}`)
	baseline, _ := readStream()
	assert.Equal(t, baseline, got)
}

func TestTextRelayIndependentRequests(t *testing.T) {
	setupRelayReceiptTestDB(t)
	beforeTimeout := constant.StreamingTimeout
	constant.StreamingTimeout = 10
	t.Cleanup(func() { constant.StreamingTimeout = beforeTimeout })
	const ratios = `{"gemini-4-neon":1,"claude-test":1,"gpt-4o-receipt":1}`
	require.NoError(t, ratio_setting.UpdateModelRatioByJSONString(ratios))
	require.NoError(t, ratio_setting.UpdateCompletionRatioByJSONString(ratios))
	user := model.User{Username: "text-receipt", AffCode: "txt", Group: "default", Role: common.RoleCommonUser,
		Status: common.UserStatusEnabled, Quota: 100000, Setting: `{"billing_preference":"wallet_only"}`}
	require.NoError(t, model.DB.Create(&user).Error)
	token := model.Token{UserId: user.Id, Key: "textreceiptfixture", Status: common.TokenStatusEnabled, ExpiredTime: -1, RemainQuota: 100000}
	require.NoError(t, model.DB.Create(&token).Error)

	const geminiPath = "/v1beta/models/gemini-4-neon:generateContent"
	const geminiRequest = `{"contents":[{"role":"user","parts":[{"text":"hello"}]}]}`
	const geminiReply = `{"candidates":[{"content":{"role":"model","parts":[{"text":"reply"}]},"finishReason":"STOP"}],"usageMetadata":{"promptTokenCount":8,"candidatesTokenCount":2,"totalTokenCount":10}}`
	const claudeRequest = `{"model":"claude-test","messages":[{"role":"user","content":"hello"}],"max_tokens":10}`
	const responsesRequest = `{"model":"gpt-4o-receipt","input":"hello"}`
	const responsesReply = `{"id":"resp_test","object":"response","status":"completed","output":[],"usage":{"input_tokens":8,"output_tokens":2,"total_tokens":10}}`
	var calls atomic.Int32
	var leakedKey atomic.Bool
	entered, release := make(chan struct{}), make(chan struct{})
	var rejectOnce, disconnectOnce atomic.Bool
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		input, _ := io.ReadAll(r.Body)
		if r.Header.Get("Idempotency-Key") != "" || r.Header.Get("X-Idempotency-Key") != "" {
			leakedKey.Store(true)
		}
		if calls.Add(1) == 1 {
			close(entered)
			<-release
		}
		if rejectOnce.Swap(false) {
			w.WriteHeader(http.StatusTooManyRequests)
			io.WriteString(w, `{"error":{"code":429,"message":"rate limit","status":"RESOURCE_EXHAUSTED"}}`)
			return
		}
		if disconnectOnce.Swap(false) {
			panic(http.ErrAbortHandler)
		}
		w.Header().Set("Content-Type", "application/json")
		stream := bytes.Contains(input, []byte(`"stream":true`))
		switch {
		case strings.Contains(r.URL.Path, ":streamGenerateContent"):
			w.Header().Set("Content-Type", "text/event-stream")
			reply := geminiReply
			if bytes.Contains(input, []byte("truncated")) {
				reply = strings.Replace(reply, `,"finishReason":"STOP"`, "", 1)
			}
			fmt.Fprintf(w, "data: %s\n\n", reply)
		case strings.Contains(r.URL.Path, ":generateContent"):
			io.WriteString(w, geminiReply)
		case r.URL.Path == "/v1/chat/completions" && stream:
			w.Header().Set("Content-Type", "text/event-stream")
			if !bytes.Contains(input, []byte("truncated")) {
				fmt.Fprintln(w, `data: {"id":"chatcmpl_test","choices":[{"index":0,"delta":{"content":"fallback"},"finish_reason":"stop"}],"usage":{"prompt_tokens":8,"completion_tokens":2,"total_tokens":10}}`)
				io.WriteString(w, "\ndata: [DONE]\n\n")
				return
			}
			fmt.Fprintln(w, `data: {"id":"chatcmpl_test","choices":[{"index":0,"delta":{"content":"partial"}}],"usage":{"prompt_tokens":8,"completion_tokens":2,"total_tokens":10}}`)
		case r.URL.Path == "/v1/chat/completions":
			io.WriteString(w, `{"id":"chatcmpl_test","model":"gpt-4o-receipt","choices":[{"index":0,"message":{"role":"assistant","content":"ok"},"finish_reason":"stop"}],"usage":{"prompt_tokens":8,"completion_tokens":2,"total_tokens":10}}`)
		case r.URL.Path == "/v1/messages" && stream:
			w.Header().Set("Content-Type", "text/event-stream")
			fmt.Fprintln(w, `data: {"type":"message_start","message":{"id":"msg_test","model":"claude-test","usage":{"input_tokens":8}}}`)
			fmt.Fprintln(w, `data: {"type":"message_delta","delta":{"stop_reason":"end_turn"},"usage":{"output_tokens":2}}`)
			fmt.Fprintln(w, `data: {"type":"message_stop"}`)
		case r.URL.Path == "/v1/messages":
			io.WriteString(w, `{"id":"msg_test","type":"message","role":"assistant","content":[{"type":"text","text":"reply"}],"usage":{"input_tokens":8,"output_tokens":2}}`)
		case r.URL.Path == "/v1/responses" && stream:
			w.Header().Set("Content-Type", "text/event-stream")
			fmt.Fprintf(w, "data: {\"type\":\"response.completed\",\"response\":%s}\n\n", responsesReply)
		case r.URL.Path == "/v1/responses/compact":
			io.WriteString(w, strings.Replace(responsesReply, `"object":"response"`, `"object":"response.compaction"`, 1))
		case r.URL.Path == "/v1/responses":
			io.WriteString(w, responsesReply)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(upstream.Close)
	t.Cleanup(func() {
		select {
		case <-release:
		default:
			close(release)
		}
	})
	service.InitHttpClient()
	headers := `{"*":""}`
	for name, channelType := range map[string]int{"gemini-4-neon": constant.ChannelTypeGemini, "claude-test": constant.ChannelTypeAnthropic, "gpt-4o-receipt": constant.ChannelTypeOpenAI} {
		channel := model.Channel{Name: name, Type: channelType, Key: "localfixture", Models: name,
			Status: common.ChannelStatusEnabled, Group: "default", BaseURL: &upstream.URL, HeaderOverride: &headers}
		require.NoError(t, channel.Insert())
	}
	engine := gin.New()
	engine.Use(middleware.PanicRecover(), middleware.RequestId())
	SetRelayRouter(engine)
	SetTaskPluginProtocolRouter(engine)
	call := func(ctx context.Context, path, body, key, version string) *httptest.ResponseRecorder {
		req := httptest.NewRequestWithContext(ctx, http.MethodPost, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer sk-"+token.Key)
		if key != "" {
			req.Header.Set("Idempotency-Key", key)
			req.Header.Set("X-Idempotency-Key", key)
		}
		if version != "" {
			req.Header.Set("Anthropic-Version", version)
		}
		w := httptest.NewRecorder()
		engine.ServeHTTP(w, req)
		return w
	}

	// The caller times out after dispatch and retries before the original
	// generation finishes. Each incoming request settles independently.
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	first := make(chan *httptest.ResponseRecorder, 1)
	go func() { first <- call(ctx, geminiPath, geminiRequest, "", "") }()
	select {
	case <-entered:
	case early := <-first:
		t.Fatalf("request failed before reaching upstream: %d %s", early.Code, early.Body.String())
	case <-time.After(5 * time.Second):
		t.Fatal("request did not reach upstream")
	}
	cancel()
	retry := call(t.Context(), geminiPath, geminiRequest, "", "")
	close(release)
	original := <-first
	require.Equal(t, http.StatusOK, retry.Code, retry.Body.String())
	assert.JSONEq(t, geminiReply, retry.Body.String())
	assert.NotEqual(t, original.Header().Get(common.LightingRequestIDHeader), retry.Header().Get(common.LightingRequestIDHeader))
	for _, response := range []*httptest.ResponseRecorder{original, retry} {
		var logs []model.Log
		require.NoError(t, model.LOG_DB.Where("request_id = ? AND type = ?", response.Header().Get(common.LightingRequestIDHeader), model.LogTypeConsume).Find(&logs).Error)
		require.Len(t, logs, 1)
		assert.Equal(t, 10, logs[0].Quota)
	}
	require.NoError(t, model.DB.Model(&token).Updates(map[string]any{"model_limits_enabled": true, "model_limits": "claude-test"}).Error)
	denied := call(t.Context(), geminiPath, geminiRequest, "lesson", "")
	assert.Equal(t, http.StatusForbidden, denied.Code)
	assert.NotContains(t, denied.Body.String(), "reply")
	require.NoError(t, model.DB.Model(&token).Update("model_limits_enabled", false).Error)
	var balance model.User
	require.NoError(t, model.DB.First(&balance, user.Id).Error)
	assert.EqualValues(t, 20, user.Quota-balance.Quota)
	require.EqualValues(t, 2, calls.Load())
	previous := common.RetryTimes
	common.RetryTimes = 2
	t.Cleanup(func() { common.RetryTimes = previous })

	for _, tc := range []struct {
		name, path, body, terminal string
	}{
		{"Gemini v1", "/v1/models/gemini-4-neon:generateContent", geminiRequest, ""},
		{"Gemini SSE", "/v1beta/models/gemini-4-neon:streamGenerateContent?alt=sse", geminiRequest, "finishReason"},
		{"Chat", "/v1/chat/completions", `{"model":"gpt-4o-receipt","messages":[{"role":"user","content":"hello"}]}`, ""},
		{"Claude", "/v1/messages", claudeRequest, ""},
		{"Claude SSE", "/v1/messages", strings.Replace(claudeRequest, "{", `{"stream":true,`, 1), "message_stop"},
		{"Responses", "/v1/responses", responsesRequest, ""},
		{"Responses SSE", "/v1/responses", strings.Replace(responsesRequest, "{", `{"stream":true,`, 1), "response.completed"},
		{"Responses compact", "/v1/responses/compact", responsesRequest, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			before := calls.Load()
			key := "lesson"
			a := call(t.Context(), tc.path, tc.body, key, "2023-06-01")
			require.Equal(t, 200, a.Code, a.Body.String())
			require.NotEmpty(t, a.Body.String())
			b := call(t.Context(), tc.path, tc.body, key, "2023-06-01")
			require.Equal(t, 200, b.Code, b.Body.String())
			ids := []string{a.Header().Get(common.LightingRequestIDHeader), b.Header().Get(common.LightingRequestIDHeader)}
			assert.NotEqual(t, ids[0], ids[1])
			for _, id := range ids {
				var count int64
				require.NoError(t, model.LOG_DB.Model(&model.Log{}).Where("request_id = ? AND type = ?", id, model.LogTypeConsume).Count(&count).Error)
				assert.EqualValues(t, 1, count)
			}
			if tc.terminal != "" {
				assert.Contains(t, b.Body.String(), tc.terminal)
				assert.NotContains(t, b.Body.String(), "[DONE]")
				assert.Contains(t, b.Header().Get("Content-Type"), "text/event-stream")
			}
			assert.Equal(t, before+2, calls.Load())
		})
	}
	for _, tc := range []struct{ path, body string }{
		{"/v1beta/models/gemini-4-neon:streamGenerateContent?alt=sse", strings.Replace(geminiRequest, "hello", "truncated", 1)},
		{"/v1/chat/completions", `{"model":"gpt-4o-receipt","stream":true,"messages":[{"role":"user","content":"truncated"}]}`},
	} {
		t.Run("truncated "+tc.path, func(t *testing.T) {
			before := calls.Load()
			require.Equal(t, http.StatusOK, call(t.Context(), tc.path, tc.body, "cut", "").Code)
			assert.Equal(t, before+1, calls.Load())
		})
	}
	for _, tc := range []struct {
		name    string
		failure *atomic.Bool
	}{
		{"response lost after dispatch", &disconnectOnce},
		{"rate limited", &rejectOnce},
	} {
		t.Run(tc.name+" follows configured retries and settles once", func(t *testing.T) {
			before := calls.Load()
			require.NoError(t, model.DB.First(&balance, user.Id).Error)
			quota := balance.Quota
			tc.failure.Store(true)
			response := call(t.Context(), geminiPath, geminiRequest, "", "")
			require.Equal(t, http.StatusOK, response.Code, response.Body.String())
			assert.Equal(t, before+2, calls.Load())
			require.NoError(t, model.DB.First(&balance, user.Id).Error)
			assert.EqualValues(t, 10, quota-balance.Quota)
		})
	}
	t.Run("channel policy for an empty stream", func(t *testing.T) {
		var emptyCalls atomic.Int32
		empty := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			emptyCalls.Add(1)
			w.Header().Set("Content-Type", "text/event-stream")
			io.WriteString(w, "data: [DONE]\n\n")
		}))
		defer empty.Close()
		priority := int64(10)
		primary := model.Channel{Name: "empty-stream", Key: "emptyfixture", Type: constant.ChannelTypeOpenAI,
			Status: common.ChannelStatusEnabled, Group: "default", Models: "gpt-4o-receipt", BaseURL: &empty.URL, Priority: &priority}
		require.NoError(t, primary.Insert())
		const path = "/v1/chat/completions"
		const body = `{"model":"gpt-4o-receipt","messages":[{"role":"user","content":"hello"}],"stream":true,"stream_options":{"include_usage":false}}`
		before := calls.Load()
		charged := call(t.Context(), path, body, "", "")
		require.Equal(t, http.StatusOK, charged.Code, charged.Body.String())
		assert.Equal(t, 1, strings.Count(charged.Body.String(), "data: [DONE]"))
		assert.Equal(t, before, calls.Load())
		var estimated model.Log
		require.NoError(t, model.LOG_DB.Where("request_id = ? AND type = ?", charged.Header().Get(common.LightingRequestIDHeader), model.LogTypeConsume).First(&estimated).Error)
		assert.Positive(t, estimated.Quota)

		require.NoError(t, model.DB.Model(&primary).Update("setting", `{"no_charge_empty_failure":true}`).Error)
		require.NoError(t, model.DB.First(&balance, user.Id).Error)
		quota := balance.Quota
		recovered := call(t.Context(), path, body, "", "")
		require.Equal(t, http.StatusOK, recovered.Code, recovered.Body.String())
		assert.Contains(t, recovered.Body.String(), "fallback")
		assert.Equal(t, 1, strings.Count(recovered.Body.String(), "data: [DONE]"))
		assert.Equal(t, before+1, calls.Load())
		require.NoError(t, model.DB.First(&balance, user.Id).Error)
		assert.EqualValues(t, 10, quota-balance.Quota)
		var logs []model.Log
		require.NoError(t, model.LOG_DB.Where("request_id = ? AND type = ?", recovered.Header().Get(common.LightingRequestIDHeader), model.LogTypeConsume).Find(&logs).Error)
		require.Len(t, logs, 1)
		assert.NotEqual(t, primary.Id, logs[0].ChannelId)

		// An already delivered usage frame rules out another answer.
		failed := call(t.Context(), path, strings.Replace(body, "false", "true", 1), "", "")
		assert.Contains(t, failed.Body.String(), "empty_response")
		assert.NotContains(t, failed.Body.String(), "data: [DONE]")
		assert.EqualValues(t, 3, emptyCalls.Load())
		assert.Equal(t, before+1, calls.Load())
		require.NoError(t, model.DB.First(&balance, user.Id).Error)
		assert.EqualValues(t, 10, quota-balance.Quota)
		var failure model.Log
		require.NoError(t, model.LOG_DB.Where("request_id = ? AND type = ?", failed.Header().Get(common.LightingRequestIDHeader), model.LogTypeError).First(&failure).Error)
		assert.Contains(t, failure.Other, `"empty_failure":true`)

		// Native Gemini emits no synthetic final frame. The retry budget
		// determines whether a second channel can answer this request.
		settings := `{"no_charge_empty_failure":true}`
		gemini := model.Channel{Name: "empty-gemini", Key: "geminifixture", Type: constant.ChannelTypeGemini,
			Status: common.ChannelStatusEnabled, Group: "default", Models: "gemini-4-neon", BaseURL: &empty.URL,
			Priority: &priority, Setting: &settings}
		require.NoError(t, gemini.Insert())
		const streamPath = "/v1beta/models/gemini-4-neon:streamGenerateContent?alt=sse"
		quota = balance.Quota
		previousRetries := common.RetryTimes
		t.Cleanup(func() { common.RetryTimes = previousRetries })
		common.RetryTimes = 0
		unanswered := call(t.Context(), streamPath, geminiRequest, "", "")
		require.Equal(t, http.StatusBadGateway, unanswered.Code, unanswered.Body.String())
		assert.Contains(t, unanswered.Body.String(), "empty_response")
		require.NoError(t, model.DB.First(&balance, user.Id).Error)
		assert.Equal(t, quota, balance.Quota)
		common.RetryTimes = 1
		answered := call(t.Context(), streamPath, geminiRequest, "", "")
		require.Equal(t, http.StatusOK, answered.Code, answered.Body.String())
		assert.Contains(t, answered.Body.String(), "finishReason")
		assert.EqualValues(t, 5, emptyCalls.Load())
		assert.Equal(t, before+2, calls.Load())
		require.NoError(t, model.DB.First(&balance, user.Id).Error)
		assert.EqualValues(t, 10, quota-balance.Quota)
	})
	assert.False(t, leakedKey.Load())
}

func enableFailureArchive(t *testing.T) string {
	t.Helper()
	path, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	config, err := common.Marshal(failurereport.Settings{Enabled: true, Directory: path, MaxMiB: 16})
	require.NoError(t, err)
	failurereport.Start()
	failurereport.Configure(string(config))
	t.Cleanup(func() { failurereport.Configure(`{"enabled":false}`) })
	require.Eventually(t, func() bool {
		report := failurereport.Begin(common.NewRequestId())
		if report == nil {
			return false
		}
		report.Finish()
		return true
	}, 5*time.Second, 10*time.Millisecond)
	return path
}

func archivedClientResponse(t *testing.T, dir, id string) (*failurereport.Report, string) {
	t.Helper()
	var report *failurereport.Report
	var body string
	require.Eventually(t, func() bool {
		file, result, offset, err := failurereporttest.OpenSpool(dir, id)
		if err != nil {
			return false
		}
		defer file.Close()
		report = result
		for _, part := range result.Parts {
			if part.Direction != failurereport.Delivered {
				continue
			}
			raw, err := io.ReadAll(io.NewSectionReader(file, offset+part.Offset, int64(part.Length)))
			body = string(raw)
			return err == nil
		}
		return false
	}, 5*time.Second, 10*time.Millisecond)
	return report, body
}

func TestFailureReportRecordsRecoveryResponse(t *testing.T) {
	spool := enableFailureArchive(t)
	engine := gin.New()
	engine.Use(middleware.PanicRecover(), middleware.RequestId())
	engine.POST("/fixture", middleware.RouteTag("relay"), func(c *gin.Context) {
		_, _ = io.ReadAll(c.Request.Body)
		panic("recovery fixture")
	})
	for _, route := range []string{"/v1/audio/speech", "/v1/audio/transcriptions", "/v1/audio/translations", "/v1/realtime"} {
		engine.Any(route, middleware.RouteTag("relay"), func(c *gin.Context) {
			assert.Nil(t, failurereport.FromGin(c))
			c.String(http.StatusBadRequest, "fixture error")
		})
	}
	recorder := httptest.NewRecorder()
	engine.ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, "/fixture", strings.NewReader("input")))
	require.Equal(t, http.StatusInternalServerError, recorder.Code)
	report, body := archivedClientResponse(t, spool, recorder.Header().Get(common.LightingRequestIDHeader))
	assert.Equal(t, recorder.Body.String(), body)
	assert.Contains(t, report.Reasons, "gateway_panic")
	for _, route := range []string{"/v1/audio/speech", "/v1/audio/transcriptions", "/v1/audio/translations", "/v1/realtime"} {
		recorder := httptest.NewRecorder()
		engine.ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, route, nil))
		assert.Equal(t, http.StatusBadRequest, recorder.Code, route)
	}
}
