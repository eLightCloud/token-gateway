package service

import (
	"context"
	"errors"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type organizationDigestHandler struct{}

func (organizationDigestHandler) Type() string            { return model.OrganizationDigestKind }
func (organizationDigestHandler) Interval() time.Duration { return time.Minute }
func (organizationDigestHandler) NewPayload() any         { return nil }

func organizationDigestDueRows(ctx context.Context, day string, now int64) *gorm.DB {
	return model.DB.WithContext(ctx).Model(&model.OperationsDelivery{}).
		Where("day = ? AND kind = ?", day, model.OrganizationDigestKind).
		Where("status IN ? AND attempts < 3 AND next_attempt <= ?", []string{"pending", "failed"}, now)
}

func (organizationDigestHandler) Enabled() bool {
	config := operations.config.Load()
	now := time.Now().In(operationsLocation)
	if config == nil || !config.MailReady || !config.Digest.Enabled || now.Format("15:04") < config.Digest.SendAt {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	day := now.Format(time.DateOnly)
	var count int64
	query := model.DB.WithContext(ctx).Model(&model.OperationsDelivery{}).Where("day = ? AND kind = ?", day, model.OrganizationDigestKind)
	if err := query.Count(&count).Error; err != nil {
		return false
	}
	if count == 0 {
		return true
	}
	return organizationDigestDueRows(ctx, day, now.Unix()).Count(&count).Error == nil && count > 0
}

func (organizationDigestHandler) Run(ctx context.Context, task *model.SystemTask, runnerID string) {
	sent, err := runOrganizationDigest(ctx, task.TaskID, runnerID, time.Now())
	if err != nil && !errors.Is(err, model.ErrHeavyStatsPermitBusy) {
		failSystemTask(task, runnerID, err)
		return
	}
	if err := model.FinishSystemTask(task.TaskID, runnerID, model.SystemTaskStatusSucceeded, map[string]int{"submitted": sent}, ""); err != nil {
		logSystemTaskLockError(ctx, task, err)
	}
}

func runOrganizationDigest(ctx context.Context, taskID, runnerID string, now time.Time) (int, error) {
	now = now.In(operationsLocation)
	day := now.Format(time.DateOnly)
	settings, err := model.LoadOrganizationDigestSettings(ctx)
	if err != nil || !settings.Enabled || now.Format("15:04") < settings.SendAt {
		return 0, err
	}
	var count int64
	if err := model.DB.WithContext(ctx).Model(&model.OperationsDelivery{}).Where("day = ? AND kind = ?", day, model.OrganizationDigestKind).Count(&count).Error; err != nil {
		return 0, err
	}
	if count == 0 {
		run, permit, err := acquireHeavyStatsPass(ctx, model.HeavyStatsDomainOrganization, runnerID, taskID)
		if err != nil {
			return 0, err
		}
		report, err := model.ReadOrganizationDigest(run, now)
		permit.release()
		if err != nil {
			return 0, err
		}
		rows := organizationDigestMail(report)
		for i := range rows {
			rows[i].Recipient = settings.Recipient
		}
		// All parts share a single snapshot. A conflicting daily key rolls back the entire set.
		if err := model.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error { return tx.CreateInBatches(rows, 10).Error }); err != nil {
			return 0, err
		}
	}
	var rows []model.OperationsDelivery
	if err := organizationDigestDueRows(ctx, day, now.Unix()).Order(clause.OrderByColumn{Column: clause.Column{Name: "key"}}).Find(&rows).Error; err != nil {
		return 0, err
	}
	sent := 0
	for _, row := range rows {
		current, err := model.LoadOrganizationDigestSettings(ctx)
		if err != nil || !current.Enabled || now.Format("15:04") < current.SendAt {
			return sent, err
		}
		row.Recipient = current.Recipient
		accepted, err := submitOperationsDelivery(ctx, row, common.EmailOperationsReport)
		if accepted {
			sent++
		}
		if err != nil {
			return sent, err
		}
	}
	return sent, nil
}
