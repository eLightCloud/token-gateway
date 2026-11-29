package model

import (
	"context"
	"time"

	"gorm.io/gorm/clause"
)

const BillingTodaySnapshotInterval = 2 * time.Hour

func BillingCalendarDay(at time.Time) time.Time {
	at = at.In(BillingDailyPilotZone)
	return time.Date(at.Year(), at.Month(), at.Day(), 0, 0, 0, 0, at.Location())
}

// QueueBillingDailyPilotDays is a durable request. The currently published
// payload remains available while a replacement is queued or being computed.
func QueueBillingDailyPilotDays(ctx context.Context, from, until int64, now time.Time) error {
	if from < 0 || until <= from || (until-from)%billingDaySeconds != 0 ||
		until-from > billingDailyPilotMaxDays*billingDaySeconds || until > BillingCalendarDay(now).Unix()+billingDaySeconds {
		return ErrBillingDailyPilotInvalid
	}
	rows := make([]BillingDailyPilotDay, 0, (until-from)/billingDaySeconds)
	for day := from; day < until; day += billingDaySeconds {
		rows = append(rows, BillingDailyPilotDay{DayStart: day, RequestedAt: now.UnixNano(), Data: []byte("[]")})
	}
	return DB.WithContext(ctx).Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "day_start"}},
		DoUpdates: clause.AssignmentColumns([]string{"requested_at"}),
	}).Create(&rows).Error
}

func FindBillingDailyPilotWork(ctx context.Context, now time.Time) (int64, error) {
	today := BillingCalendarDay(now)
	yesterday := today.AddDate(0, 0, -1).Unix()
	// One accounting month is prebuilt in the shadow pilot. Older ranges
	// remain eligible for an explicit queued backfill.
	start := today.AddDate(0, 0, -(billingDailyPilotMaxDays - 1)).Unix()
	var days []BillingDailyPilotDay
	if err := DB.WithContext(ctx).Select("day_start", "revision", "built_at", "retry_after").
		Where("day_start >= ? AND day_start <= ?", start, today.Unix()).Find(&days).Error; err != nil {
		return 0, err
	}
	known := make(map[int64]BillingDailyPilotDay, len(days))
	for _, day := range days {
		known[day.DayStart] = day
	}
	if day := known[yesterday]; day.RetryAfter <= now.Unix() && (day.Revision != billingDailyPilotRevision || day.BuiltAt < today.Unix()) {
		return yesterday, nil
	}
	window := today.Add(now.Sub(today).Truncate(BillingTodaySnapshotInterval)).Unix()
	if day := known[today.Unix()]; day.RetryAfter <= now.Unix() && (day.Revision != billingDailyPilotRevision || day.BuiltAt < window) {
		return today.Unix(), nil
	}
	var requested BillingDailyPilotDay
	if err := DB.WithContext(ctx).Select("day_start").Where("requested_at > 0 AND day_start < ? AND retry_after <= ?", today.Unix(), now.Unix()).Order("requested_at, day_start").Limit(1).Find(&requested).Error; err != nil {
		return 0, err
	}
	if requested.DayStart > 0 {
		return requested.DayStart, nil
	}
	for day := yesterday; day >= start; day -= billingDaySeconds {
		if entry := known[day]; entry.RetryAfter <= now.Unix() && entry.Revision != billingDailyPilotRevision {
			return day, nil
		}
	}
	return 0, nil
}

// Delay only the failed date, leaving independent days available to the worker.
func DeferBillingDailyPilotDay(ctx context.Context, dayStart int64, retryAfter time.Time) error {
	row := BillingDailyPilotDay{DayStart: dayStart, RetryAfter: retryAfter.Unix(), Data: []byte("[]")}
	return DB.WithContext(ctx).Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "day_start"}},
		DoUpdates: clause.AssignmentColumns([]string{"retry_after"}),
	}).Create(&row).Error
}

// CheckBillingDailyPilotHistory checks one already published closed day. Count
// detects a late commit whose ID is smaller than an already published event.
func CheckBillingDailyPilotHistory(ctx context.Context, after, before int64, now time.Time) (int64, error) {
	var day BillingDailyPilotDay
	query := DB.WithContext(ctx).Select("day_start", "records", "last_id").Where("day_start < ? AND revision = ?", before, billingDailyPilotRevision)
	if err := query.Where("day_start > ?", after).Order("day_start").Limit(1).Find(&day).Error; err != nil {
		return after, err
	}
	if day.DayStart == 0 {
		return 0, nil
	}
	return day.DayStart, CheckBillingDailyPilotDay(ctx, day.DayStart, now)
}

func CheckBillingDailyPilotDay(ctx context.Context, dayStart int64, now time.Time) error {
	var day BillingDailyPilotDay
	if err := DB.WithContext(ctx).Select("day_start", "records", "last_id").Where("day_start = ? AND revision = ?", dayStart, billingDailyPilotRevision).Limit(1).Find(&day).Error; err != nil {
		return err
	}
	if day.DayStart == 0 {
		return nil
	}
	var source BillingDailyPilotDay
	check, cancel := context.WithTimeout(ctx, 3*time.Second)
	err := billingDailyPilotEvents(DB.WithContext(check), dayStart, dayStart+billingDaySeconds).
		Select("count(*) AS records, COALESCE(max(id),0) AS last_id").Scan(&source).Error
	cancel()
	if err != nil {
		return err
	}
	if source.Records != day.Records || source.LastID != day.LastID {
		return QueueBillingDailyPilotDays(ctx, dayStart, dayStart+billingDaySeconds, now)
	}
	return nil
}
