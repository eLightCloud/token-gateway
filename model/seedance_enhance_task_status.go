package model

import (
	"errors"
	"slices"
	"time"

	"github.com/QuantumNous/new-api/pkg/seedanceenhance"
	"github.com/tidwall/gjson"
	"gorm.io/gorm"
)

func (task *Task) IsSeedanceEnhanceTask() bool {
	if task == nil || task.Platform != "doubao" {
		return false
	}
	base, enhanced := seedanceenhance.SplitEnhanced(task.Properties.OriginModelName)
	if !enhanced {
		return false
	}
	// The original built-in names were reserved even for records without
	// plugin state. Other names could have been ordinary generation aliases
	// before channel-derived enhancement was available.
	return slices.Contains(seedanceenhance.Models, base) || gjson.GetBytes(task.PrivateData.PluginState, "seedance_enhance").IsObject()
}

func (execution *SeedanceEnhanceExecution) ProtectsCompletedVideo(now int64) bool {
	return execution.Stage == "succeeded" || (execution.Stage == "output_storing" && execution.LeaseUntil > now)
}

// Status writers may hold snapshots from before a delivery reservation. Merge
// the journal-owned quota under the same task lock used by reservations, so a
// timeout can neither erase a top-up nor refund only the original reservation.
func updateSeedanceEnhanceTaskStatus(task *Task, from TaskStatus) (bool, error) {
	won := false
	err := DB.Transaction(func(tx *gorm.DB) error {
		var current Task
		if err := lockForUpdate(tx).First(&current, task.ID).Error; err != nil {
			return err
		}
		if current.Status != from {
			return nil
		}
		bc := current.PrivateData.BillingContext
		if task.Status == TaskStatusFailure && bc != nil && bc.SeedanceBillingVersion == SeedanceAdditiveBilling {
			// A timeout candidate can finish before this CAS. Lock the task
			// first, then the execution. A worker saves only its leased execution.
			var execution SeedanceEnhanceExecution
			err := lockForUpdate(tx).Where("task_id = ?", current.TaskID).First(&execution).Error
			if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
				return err
			}
			if err == nil {
				if execution.ProtectsCompletedVideo(time.Now().Unix()) {
					return nil
				}
				if execution.Stage != "failed" {
					// Fence an expired worker so it cannot save 'succeeded' after a
					// successful timeout and refund.
					if err = tx.Model(&execution).Updates(map[string]any{"stage": "failed", "error_code": "task_failed", "lease_owner": "", "lease_until": 0}).Error; err != nil {
						return err
					}
				}
			}
		}
		task.Quota = current.Quota
		if task.UsagePending && current.Status != TaskStatusSuccess && task.PrivateData.UsageReconciliation != nil {
			task.PrivateData.UsageReconciliation.ReservedQuota = current.Quota
		}
		result := tx.Model(task).Where("status = ?", from).Select("*").Omit("invoice_origin_at", "invoice_expense_quota", "invoice_expense_confirmed_at", "invoice_expense_source", "invoice_expense_applied").Updates(task)
		won = result.RowsAffected > 0
		return result.Error
	})
	return won, err
}
