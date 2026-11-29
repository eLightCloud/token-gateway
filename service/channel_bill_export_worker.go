package service

import (
	"context"
	"errors"
	"time"

	"github.com/QuantumNous/new-api/model"
)

const ChannelBillExportTaskType = "channel_bill_export"

type channelBillExportHandler struct{}

func init() { RegisterSystemTaskHandler(channelBillExportHandler{}) }

func (channelBillExportHandler) Type() string            { return ChannelBillExportTaskType }
func (channelBillExportHandler) Interval() time.Duration { return 15 * time.Second }
func (channelBillExportHandler) NewPayload() any         { return nil }
func (channelBillExportHandler) Enabled() bool           { return model.ChannelBillExportMaintenanceDue() }

func (channelBillExportHandler) Run(ctx context.Context, task *model.SystemTask, runnerID string) {
	gate := newBillingReportAdmission()
	status, reason := model.SystemTaskStatusSucceeded, ""
	if gate.available() {
		run, permit, err := acquireHeavyStatsPass(ctx, model.HeavyStatsDomainOrganization, runnerID, task.TaskID)
		if err == nil {
			err = model.PruneExpiredChannelBillExport(run)
			for err == nil && gate.available() && run.Err() == nil {
				var worked bool
				worked, err = model.BuildNextChannelBillExport(run)
				if err != nil || !worked {
					break
				}
			}
			permit.release()
		}
		if err != nil && !errors.Is(err, model.ErrHeavyStatsPermitBusy) && !errors.Is(err, context.DeadlineExceeded) && !errors.Is(err, context.Canceled) {
			status, reason = model.SystemTaskStatusFailed, err.Error()
		}
	}
	if err := model.FinishSystemTask(task.TaskID, runnerID, status, nil, reason); err != nil {
		logSystemTaskLockError(ctx, task, err)
	}
}
