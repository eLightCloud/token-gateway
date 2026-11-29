package service

import (
	"context"
	"errors"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
)

const billingDailyPilotTaskType = "billing_daily_pilot"

type billingDailyPilotHandler struct{}

func init() { RegisterSystemTaskHandler(billingDailyPilotHandler{}) }

func (billingDailyPilotHandler) Type() string            { return billingDailyPilotTaskType }
func (billingDailyPilotHandler) Interval() time.Duration { return time.Minute }
func (billingDailyPilotHandler) NewPayload() any         { return nil }
func (billingDailyPilotHandler) Enabled() bool           { return model.BillingDailyPilotEnabled() }

func (billingDailyPilotHandler) Run(ctx context.Context, task *model.SystemTask, runnerID string) {
	result := struct {
		HistoryAfter int64  `json:"history_after"`
		Day          int64  `json:"day,omitempty"`
		Status       string `json:"status"`
	}{Status: "deferred"}
	var previous model.SystemTask
	err := model.DB.WithContext(ctx).Select("result").
		Where("type = ? AND status IN ?", billingDailyPilotTaskType, []model.SystemTaskStatus{model.SystemTaskStatusSucceeded, model.SystemTaskStatusFailed}).
		Order("id DESC").Limit(1).Find(&previous).Error
	if err == nil && previous.Result != "" {
		var cursor struct {
			HistoryAfter int64 `json:"history_after"`
		}
		err = common.UnmarshalJsonStr(previous.Result, &cursor)
		result.HistoryAfter = cursor.HistoryAfter
	}
	if err == nil && model.BillingDailyPilotEnabled() {
		gate := newBillingReportAdmission()
		if gate.available() {
			var permit *heavyStatsPass
			var run context.Context
			run, permit, err = acquireHeavyStatsPass(ctx, model.HeavyStatsDomainOrganization, runnerID, task.TaskID)
			if err == nil {
				now := time.Now()
				result.Day, err = model.FindBillingDailyPilotWork(run, now)
				if err == nil && result.Day == 0 {
					result.HistoryAfter, err = model.CheckBillingDailyPilotHistory(run, result.HistoryAfter, model.BillingCalendarDay(now).Unix(), now)
				} else if err == nil {
					err = model.BuildScheduledBillingDailyPilotDay(run, result.Day, now, gate.available)
					if err != nil && run.Err() == nil && (!model.IsOrganizationStatsYield(err) || errors.Is(err, context.DeadlineExceeded)) {
						delay := 5 * time.Minute
						if errors.Is(err, model.ErrBillingReadLimit) {
							delay = time.Hour
						}
						result.Status = "retry"
						err = errors.Join(err, model.DeferBillingDailyPilotDay(ctx, result.Day, time.Now().Add(delay)))
					}
				}
				if err == nil {
					result.Status = "completed"
				}
				permit.release()
			}
		}
	}
	if err != nil && !errors.Is(err, model.ErrHeavyStatsPermitBusy) && !model.IsOrganizationStatsYield(err) {
		result.Status = "retry"
	}
	reason := ""
	status := model.SystemTaskStatusSucceeded
	if result.Status == "retry" {
		reason = err.Error()
		status = model.SystemTaskStatusFailed
	}
	if err := model.FinishSystemTask(task.TaskID, runnerID, status, result, reason); err != nil {
		logSystemTaskLockError(ctx, task, err)
	}
}
