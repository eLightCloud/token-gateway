package model

import (
	"context"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// ChannelBillAttempt is an observed application-level dispatch. A response
// status does not establish provider payment or successful stream completion.
type ChannelBillAttempt struct {
	ID           string `gorm:"primaryKey;size:36"`
	OccurredAt   int64  `gorm:"index"`
	ChannelID    int
	Model        string `gorm:"size:512"`
	Request      string `gorm:"size:64"`
	Upstream     string `gorm:"size:128"`
	ActorID      int
	Test         bool
	Outcome      string `gorm:"size:32"`
	Trigger      string `gorm:"size:24"`
	TaskID       string `gorm:"size:64"`
	Prompt       int64
	Completion   int64
	CostRevision int
}

func SaveChannelBillAttempts(ctx context.Context, db *gorm.DB, attempts []ChannelBillAttempt) error {
	if len(attempts) == 0 {
		return nil
	}
	if db == nil {
		return gorm.ErrInvalidDB
	}
	if err := db.WithContext(ctx).Clauses(clause.OnConflict{DoNothing: true}).CreateInBatches(attempts, 50).Error; err != nil {
		return err
	}
	today := BillingCalendarDay(time.Now()).Unix()
	late := make(map[int64]bool)
	for _, attempt := range attempts {
		if attempt.OccurredAt < today {
			late[BillingCalendarDay(time.Unix(attempt.OccurredAt, 0)).Unix()] = true
		}
	}
	for at := range late {
		if err := markChannelBillLateLog(ctx, db, at, false); err != nil {
			return err
		}
	}
	return nil
}

// SaveChannelBillDiagnostic commits the attempts, optional provider cost and
// publication invalidation together. A repeated delivery uses the same IDs.
func SaveChannelBillDiagnostic(ctx context.Context, db *gorm.DB, attempts []ChannelBillAttempt, cost *ChannelBillCost) error {
	if db == nil {
		return gorm.ErrInvalidDB
	}
	return db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := SaveChannelBillAttempts(ctx, tx, attempts); err != nil {
			return err
		}
		if cost == nil || len(attempts) == 0 {
			return nil
		}
		var last ChannelBillAttempt
		if err := lockForUpdate(tx).Select("id", "cost_revision").First(&last, "id = ?", attempts[len(attempts)-1].ID).Error; err != nil {
			return err
		}
		if last.CostRevision > 0 {
			return nil // A previous delivery or a later operator revision already owns the cost.
		}
		_, err := RecordChannelBillCost(ctx, tx, last.ID, 0, *cost)
		return err
	})
}
