package service

import (
	"context"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
)

const (
	relayAlertMinRequests    = 20
	relayAlertFailurePercent = 50
)

func (r *operationsRuntime) healthEvent(now time.Time, sample operationsAlert, bad bool) {
	key := sample.Key
	state := r.alerts[key]
	if state == nil {
		if len(r.alerts) >= 128 {
			r.dropped.Add(1)
			return
		}
		state = &operationsAlertState{}
		r.alerts[key] = state
	}
	// Health checks run once per minute, unlike the 15-second resource sampler.
	state.LastSample = now
	value := 0.0
	if bad {
		value = 1
	}
	hold := 2 * time.Minute
	if key == "billing_conflict" || key == "relay_failures" || strings.HasPrefix(key, "model_unavailable:") {
		hold = 0
	}
	alert := state.evaluate(now, key, value, true, 1, 0.5, hold)
	if alert != nil {
		sample.ObservedAt, sample.Since, sample.Recovery = now, alert.Since, alert.Recovery
		r.enqueue(sample)
	}
}
func (r *operationsRuntime) checkHealth(ctx context.Context, now time.Time) {
	r.recentMu.Lock()
	requests, failures := r.recentRequests, r.recentFailures
	if r.recentStarted.IsZero() {
		r.recentStarted = now
	}
	if now.Sub(r.recentStarted) >= 5*time.Minute {
		windowStart := r.recentStarted
		for name, modelState := range r.modelHealth {
			r.healthEvent(now, operationsAlert{Key: "model_unavailable:" + name, WindowStart: windowStart, Requests: modelState.Requests, Failures: modelState.Failures}, modelState.Failures >= 3 && modelState.Failures == modelState.Requests)
		}
		r.modelHealth = map[string]operationsModelHealth{}
		r.recentRequests, r.recentFailures = 0, 0
		r.recentStarted = now

		r.healthEvent(now, operationsAlert{Key: "relay_failures", WindowStart: windowStart, Requests: requests, Failures: failures}, requests >= relayAlertMinRequests && failures*100 >= requests*relayAlertFailurePercent)
	}
	r.recentMu.Unlock()
	for i, kind := range []string{"usage_log_write", "audit_log_write", "billing_conflict"} {
		failures := r.faults[i].Swap(0)
		minimum := int64(3)
		if kind == "billing_conflict" {
			minimum = 1
		}
		r.healthEvent(now, operationsAlert{Key: kind, Failures: failures}, failures >= minimum)
	}
	healthCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	var journal model.TaskSettlementJournal
	err := model.DB.WithContext(healthCtx).Select("id").Where("applied = ? AND created_at < ?", false, now.Add(-15*time.Minute).Unix()).Limit(1).Find(&journal).Error
	if err != nil {
		r.healthEvent(now, operationsAlert{Key: "database_health"}, true)
		return
	}
	r.healthEvent(now, operationsAlert{Key: "database_health"}, false)
	r.healthEvent(now, operationsAlert{Key: "settlement_backlog"}, journal.Id != 0)
	var logJournal model.TaskSettlementJournal
	err = model.DB.WithContext(healthCtx).Select("id").Where("log_done = ? AND log_payload <> ? AND created_at < ?", false, "", now.Add(-15*time.Minute).Unix()).Limit(1).Find(&logJournal).Error
	if err != nil {
		return
	}
	r.healthEvent(now, operationsAlert{Key: "billing_log_backlog"}, logJournal.Id != 0)
	var task model.Task
	err = model.DB.WithContext(healthCtx).Select("id").Where("status IN ? AND submit_time > ? AND submit_time < ?", []model.TaskStatus{model.TaskStatusNotStart, model.TaskStatusSubmitted, model.TaskStatusQueued, model.TaskStatusInProgress}, 0, now.Add(-30*time.Minute).Unix()).Limit(1).Find(&task).Error
	if err != nil {
		return
	}
	r.healthEvent(now, operationsAlert{Key: "task_backlog"}, task.ID != 0)
	if common.IsMasterNode {
		var stalled model.SystemTask
		activeLeases := model.DB.WithContext(healthCtx).Model(&model.SystemTaskLock{}).Select("task_id").Where("locked_until > ?", now.Unix())
		err = model.DB.WithContext(healthCtx).Select("id").Where("type <> ? AND updated_at < ?", model.OperationsTaskType, now.Add(-15*time.Minute).Unix()).Where("status = ? OR (status = ? AND task_id NOT IN (?))", model.SystemTaskStatusPending, model.SystemTaskStatusRunning, activeLeases).Limit(1).Find(&stalled).Error
		if err == nil {
			r.healthEvent(now, operationsAlert{Key: "system_task_stalled"}, stalled.ID != 0)
		}
	}
}
