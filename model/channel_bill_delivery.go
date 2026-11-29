package model

import (
	"context"
	"time"

	"gorm.io/gorm"
)

// Persist the dirty day before acknowledging a durable delivery. A failed
// update leaves the outbox entry available for another acknowledgment.
func acknowledgeChannelBillConsumeLog(db *gorm.DB, log *Log) error {
	if log.Type != LogTypeConsume || log.CreatedAt <= 0 || log.CreatedAt >= BillingCalendarDay(time.Now()).Unix() {
		return nil
	}
	if !db.Migrator().HasTable(&ChannelBillDay{}) {
		return nil
	}
	ctx, cancel := context.WithTimeout(db.Statement.Context, 150*time.Millisecond)
	defer cancel()
	return markChannelBillLateLog(ctx, db, log.CreatedAt, true)
}
