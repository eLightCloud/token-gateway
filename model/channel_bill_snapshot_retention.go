package model

import (
	"context"
	"time"

	"github.com/QuantumNous/new-api/common"
	"gorm.io/gorm"
)

const channelBillPruneBatch = 1000

func PruneChannelBillSnapshots(ctx context.Context) error {
	return DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := validateHeavyStatsPermitTx(tx, ctx); err != nil {
			return err
		}
		var retired ChannelBillRetiredSnapshot
		if err := lockForUpdate(tx).Order("generation").Limit(1).Find(&retired).Error; err != nil {
			return err
		}
		if retired.Generation != "" {
			var ids []int64
			if err := tx.Model(&ChannelBillSnapshotEntry{}).Where("generation = ?", retired.Generation).Limit(channelBillPruneBatch).Pluck("id", &ids).Error; err != nil {
				return err
			}
			if len(ids) > 0 {
				return tx.Delete(&ChannelBillSnapshotEntry{}, ids).Error
			}
			if err := tx.Where("generation = ?", retired.Generation).Delete(&ChannelBillSnapshotGroup{}).Error; err != nil {
				return err
			}
			return tx.Delete(&retired).Error
		}
		cleared, err := channelBillCoverage(tx, common.GetTimestamp(), false)
		if err != nil || cleared <= 0 {
			return err
		}
		var ids []int64
		if err := tx.Model(&ChannelBillSnapshotEntry{}).Where("occurred_at < ? AND test = ? AND dispatch = ?", cleared, false, false).Limit(channelBillPruneBatch).Pluck("id", &ids).Error; err != nil {
			return err
		}
		if len(ids) > 0 {
			return tx.Delete(&ChannelBillSnapshotEntry{}, ids).Error
		}
		var attempts []string
		if err := tx.Model(&ChannelBillAttempt{}).Where("occurred_at < ? AND test = ? AND cost_revision = ?", cleared, false, 0).Limit(channelBillPruneBatch).Pluck("id", &attempts).Error; err != nil {
			return err
		}
		if len(attempts) > 0 {
			// A concurrent cost registration takes the same attempt row lock.
			return tx.Where("id IN ? AND test = ? AND cost_revision = ?", attempts, false, 0).Delete(&ChannelBillAttempt{}).Error
		}
		return nil
	})
}

func PruneExpiredChannelBillExport(ctx context.Context) error {
	return DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var job ChannelBillExportJob
		if err := lockForUpdate(tx).Where("deadline <= ?", time.Now().Unix()).Order("deadline").Limit(1).Find(&job).Error; err != nil || job.ID == "" {
			return err
		}
		var chunks []int
		if err := tx.Model(&ChannelBillExportChunk{}).Where("job_id = ?", job.ID).Limit(10).Pluck("number", &chunks).Error; err != nil {
			return err
		}
		if len(chunks) != 0 {
			return tx.Where("job_id = ? AND number IN ?", job.ID, chunks).Delete(&ChannelBillExportChunk{}).Error
		}
		return tx.Delete(&job).Error
	})
}

// Expiration is independent of the switch that pauses building snapshots.
func ChannelBillExportMaintenanceDue() bool {
	if DB == nil {
		return false
	}
	if ChannelBillExportWorkDue() {
		return true
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	var job ChannelBillExportJob
	result := DB.WithContext(ctx).Select("id").Where("deadline <= ?", common.GetTimestamp()).Limit(1).Find(&job)
	return result.Error == nil && job.ID != ""
}
