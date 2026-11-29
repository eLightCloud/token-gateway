package model

import (
	"context"

	"github.com/QuantumNous/new-api/common"
	"gorm.io/gorm"
)

// OrganizationInvoiceTaskChange records task expense and log deliveries for
// the invoice worker. Expense changes are appended in the funding transaction.
type OrganizationInvoiceTaskChange struct {
	Id      int64 `gorm:"primaryKey"`
	UserId  int   `gorm:"not null;index"`
	Origin  int64 `gorm:"not null"`
	LogId   int
	LogAt   int64
	LogType int
	TaskId  string `gorm:"type:text"`
}

func queueOrganizationInvoiceTaskChange(tx *gorm.DB, userId int, origin int64) error {
	if !tx.Migrator().HasTable(&OrganizationInvoicePeriodSummary{}) {
		return nil
	}
	var memberships []int
	if err := tx.Model(&OrganizationMember{}).Where("user_id = ?", userId).Limit(1).Pluck("id", &memberships).Error; err != nil {
		return err
	}
	if len(memberships) == 0 {
		return nil
	}
	return tx.Create(&OrganizationInvoiceTaskChange{UserId: userId, Origin: origin}).Error
}

func applyOrganizationInvoiceTaskChanges(ctx context.Context) error {
	db := DB.WithContext(ctx)
	var changes []OrganizationInvoiceTaskChange
	if err := db.Order("id").Limit(64).Find(&changes).Error; err != nil {
		return err
	}
	for _, change := range changes {
		if err := db.Transaction(func(tx *gorm.DB) error {
			// Claim only this primary key. Deletion and invalidation share a
			// transaction, so a failed repair leaves the intent available.
			done := tx.Delete(&OrganizationInvoiceTaskChange{}, change.Id)
			if done.Error != nil || done.RowsAffected == 0 {
				return done.Error
			}
			if change.LogType != 0 {
				metadata, err := common.Marshal(map[string]any{"is_task": true, "task_id": change.TaskId})
				if err != nil {
					return err
				}
				return acknowledgeOrganizationInvoiceLogOn(tx, &Log{
					Id: change.LogId, UserId: change.UserId, CreatedAt: change.LogAt, Type: change.LogType, Other: string(metadata),
				}, false)
			}
			orgs := tx.Model(&OrganizationMember{}).Select("organization_id").Where("user_id = ?", change.UserId)
			if err := tx.Model(&OrganizationInvoicePeriodSummary{}).
				Where("organization_id IN (?) AND period_end >= ? AND status <> ?", orgs, change.Origin, OrganizationInvoiceSummaryStatusInvalidated).
				Scopes(excludeOpenDailyInvoicePreview).
				Updates(map[string]any{"status": OrganizationInvoiceSummaryStatusInvalidated, "payload": nil, "wallet_payload": nil, "error": "task expense evidence changed", "updated_at": common.GetTimestamp()}).Error; err != nil {
				return err
			}
			return tx.Model(&OrganizationInvoiceDayCache{}).
				Where("organization_id IN (?) AND (? <= 0 OR (start_at <= ? AND end_at > ?))", orgs, change.Origin, change.Origin, change.Origin).
				Updates(map[string]any{"usage": nil, "coverage": nil, "wallet_log_facts": nil, "wallet": nil}).Error
		}); err != nil {
			return err
		}
	}
	return nil
}

func hasOrganizationInvoiceTaskChanges(tx *gorm.DB, org int, end int64) (bool, error) {
	query := tx.Model(&OrganizationInvoiceTaskChange{})
	if org > 0 {
		users := tx.Model(&OrganizationMember{}).Select("user_id").Where("organization_id = ?", org)
		query = query.Where("user_id IN (?) AND origin <= ?", users, end)
	}
	var ids []int64
	err := query.Limit(1).Pluck("id", &ids).Error
	return len(ids) > 0, err
}
