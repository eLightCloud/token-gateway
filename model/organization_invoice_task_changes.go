package model

import (
	"context"

	"gorm.io/gorm"
)

// Drain pre-upgrade intents. Current billing and delivery never write this table.
type OrganizationInvoiceTaskChange struct {
	Id      int64 `gorm:"primaryKey"`
	UserId  int   `gorm:"not null;index"`
	Origin  int64 `gorm:"not null"`
	LogId   int
	LogAt   int64
	LogType int
	TaskId  string `gorm:"type:text"`
}

func applyOrganizationInvoiceTaskChanges(ctx context.Context) error {
	db := DB.WithContext(ctx)
	var changes []OrganizationInvoiceTaskChange
	if err := db.Order("id").Limit(64).Find(&changes).Error; err != nil {
		return err
	}
	for _, change := range changes {
		var orgs []int
		if err := db.Model(&OrganizationMember{}).Where("user_id = ?", change.UserId).Distinct().Pluck("organization_id", &orgs).Error; err != nil {
			return err
		}
		days := make(organizationInvoiceChangedDays)
		if change.TaskId != "" {
			var task Task
			if err := db.Select("created_at,invoice_origin_at").Where("user_id = ? AND task_id = ?", change.UserId, change.TaskId).Limit(1).Find(&task).Error; err != nil {
				return err
			}
			change.Origin = task.InvoiceOriginAt
			if change.Origin == 0 {
				change.Origin = task.CreatedAt
			}
			if change.Origin == 0 {
				var mj Midjourney
				if err := db.Select("submit_time,invoice_origin_at").Where("user_id = ? AND mj_id = ?", change.UserId, change.TaskId).Limit(1).Find(&mj).Error; err != nil {
					return err
				}
				change.Origin = mj.InvoiceOriginAt
				if change.Origin == 0 {
					change.Origin = mj.SubmitTime / 1000
				}
			}
		}
		days.add(change.Origin, 0)
		days.add(change.LogAt, 0)
		if err := db.Transaction(func(tx *gorm.DB) error {
			done := tx.Delete(&OrganizationInvoiceTaskChange{}, change.Id)
			if done.Error != nil || done.RowsAffected == 0 {
				return done.Error
			}
			for _, org := range orgs {
				if err := days.invalidate(tx, org, nil); err != nil {
					return err
				}
				if change.LogId > 0 {
					if err := rewindOrganizationInvoiceLogCursor(tx, org, change.UserId, int64(change.LogId)); err != nil {
						return err
					}
				}
			}
			return nil
		}); err != nil {
			return err
		}
	}
	return nil
}

func hasOrganizationInvoiceTaskChanges(tx *gorm.DB, org int, end int64) (bool, error) {
	query := tx.Model(&OrganizationInvoiceTaskChange{})
	if org > 0 {
		users := tx.Model(&OrganizationInvoiceSourceCursor{}).Select("user_id").Where("organization_id = ?", org)
		query = query.Where("user_id IN (?) AND origin <= ?", users, end)
	}
	var ids []int64
	err := query.Limit(1).Pluck("id", &ids).Error
	return len(ids) > 0, err
}
