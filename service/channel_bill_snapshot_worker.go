package service

import (
	"context"
	"time"

	"github.com/QuantumNous/new-api/model"
)

type channelBillSnapshotHandler struct{}

func init() { RegisterSystemTaskHandler(channelBillSnapshotHandler{}) }

func (channelBillSnapshotHandler) Type() string            { return "channel_bill_snapshot" }
func (channelBillSnapshotHandler) Interval() time.Duration { return time.Minute }
func (channelBillSnapshotHandler) NewPayload() any         { return nil }
func (channelBillSnapshotHandler) Enabled() bool           { return model.ChannelBillSnapshotEnabled() }

func (channelBillSnapshotHandler) Run(ctx context.Context, task *model.SystemTask, runnerID string) {
	gate := newBillingReportAdmission()
	status, reason := model.SystemTaskStatusSucceeded, ""
	if gate.available() && model.ChannelBillSnapshotEnabled() {
		run, permit, err := acquireHeavyStatsPass(ctx, model.HeavyStatsDomainOrganization, runnerID, task.TaskID)
		if err == nil {
			err = model.QueueRecentChannelBillSnapshots(run, time.Now())
			if err == nil && gate.available() {
				err = model.PruneChannelBillSnapshots(run)
			}
			for err == nil && gate.available() && run.Err() == nil {
				var worked bool
				worked, err = model.BuildNextChannelBillSnapshot(run, time.Now())
				if err != nil || !worked {
					break
				}
			}
			permit.release()
		}
		if err != nil && !model.IsOrganizationStatsYield(err) {
			status, reason = model.SystemTaskStatusFailed, err.Error()
		}
	}
	if err := model.FinishSystemTask(task.TaskID, runnerID, status, nil, reason); err != nil {
		logSystemTaskLockError(ctx, task, err)
	}
}
