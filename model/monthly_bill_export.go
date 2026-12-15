package model

import (
	"context"
	"errors"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

type MonthlyBillCatalog struct {
	Users    map[int]MonthlyBillUser
	Channels map[int]string
	Until    int64
	Limited  bool
}

type MonthlyBillUser struct {
	Username, DisplayName, Kind string
}

type MonthlyBillRow struct {
	ID, At                    int64
	UserID, ChannelID         int
	Model, Request, Upstream  string
	Prompt, Completion, Quota int64
	QuotaPerUSD               decimal.Decimal
	Refund                    bool
	Status                    string
}

// StreamMonthlyBill reads a half-open Beijing period. The consumer must only
// publish its files after this returns nil, including the final control totals.
func StreamMonthlyBill(ctx context.Context, kind string, from, until int64, begin func(MonthlyBillCatalog) error, emit func(MonthlyBillRow) error) error {
	if from <= 0 || until <= from || until-from > 31*billingDaySeconds || begin == nil || emit == nil {
		return errors.New("invalid monthly bill request")
	}
	switch kind {
	case "customer":
		return withBillingStatementSources(ctx, BillingStatementFilter{View: BillingStatementPlatform}, func(main, logs *gorm.DB) error {
			return streamMonthlyCustomerBill(ctx, main, logs, from, until, begin, emit)
		})
	case "channel":
		return WithBillingStatementMainRead(ctx, func(tx *gorm.DB) error {
			return streamMonthlyChannelBill(ctx, tx, from, until, begin, emit)
		})
	default:
		return errors.New("invalid monthly bill kind")
	}
}

func streamMonthlyChannelBill(ctx context.Context, tx *gorm.DB, from, until int64, begin func(MonthlyBillCatalog) error, emit func(MonthlyBillRow) error) error {
	now := common.GetTimestamp()
	cleared, err := channelBillCoverage(tx, now, true)
	if err != nil {
		return err
	}
	if !common.LogConsumeEnabled || from < cleared {
		return ErrChannelBillVersionChanged
	}
	days, err := channelBillSnapshotDays(tx, from, until)
	if err != nil {
		return err
	}
	today := BillingCalendarDay(time.Unix(now, 0)).Unix()
	next := from
	units := make(map[string]decimal.Decimal, len(days))
	for _, day := range days {
		generation := day.ConsumptionGeneration
		unit, err := decimal.NewFromString(day.QuotaPerUSD)
		_, duplicate := units[generation]
		if day.Day != next || generation == "" || duplicate || day.ConsumptionDirtyAt != 0 || day.Limited ||
			err != nil || !unit.IsPositive() || day.Until <= day.Day || day.Until > day.Day+billingDaySeconds ||
			(day.Day != today && day.Until < min(until, day.Day+billingDaySeconds)) {
			return ErrChannelBillVersionChanged
		}
		units[generation] = unit
		next += billingDaySeconds
	}
	if next < until {
		return ErrChannelBillVersionChanged
	}
	channels, err := readPublishedChannelBillNames(tx)
	if err != nil {
		return err
	}
	// Only today's preview can lag the requested month-to-date cutoff.
	until = min(until, days[len(days)-1].Until)
	if err := begin(MonthlyBillCatalog{Channels: channels, Until: until}); err != nil {
		return err
	}
	for _, day := range days {
		if err := streamMonthlyChannelDay(ctx, tx, day, until, units[day.ConsumptionGeneration], emit); err != nil {
			return err
		}
	}
	return ctx.Err()
}

// A generation can contain many partial groups for one channel and model.
// Keep only that day's counters and reconcile every group with its detail rows.
func streamMonthlyChannelDay(ctx context.Context, tx *gorm.DB, day ChannelBillDay, until int64, unit decimal.Decimal, emit func(MonthlyBillRow) error) error {
	source := tx.Where("generation = ? AND test = ? AND dispatch = ?", day.ConsumptionGeneration, false, false).Session(&gorm.Session{})
	groups, err := source.Model(&ChannelBillSnapshotGroup{}).
		Select("channel_id, model, records, prompt, completion, quota").Rows()
	if err != nil {
		return err
	}
	defer groups.Close()
	remaining := make(map[channelBillSnapshotKey]ChannelBillTotals)
	for groups.Next() {
		var key channelBillSnapshotKey
		var group ChannelBillTotals
		if err := groups.Scan(&key.channel, &key.model, &group.Records, &group.Prompt, &group.Completion, &group.Quota); err != nil {
			return err
		}
		if group.Records <= 0 || group.Quota < 0 || group.Prompt < 0 || group.Completion < 0 {
			return ErrChannelBillVersionChanged
		}
		total := remaining[key]
		if err := total.add(group); err != nil {
			return err
		}
		remaining[key] = total
	}
	if err := groups.Err(); err != nil {
		return err
	}
	// Use the generation/time/id index and a streaming cursor. ID is the
	// published entry's primary key, not the ID from the original log store.
	rows, err := source.Model(&ChannelBillSnapshotEntry{}).
		Select("id, occurred_at, channel_id, model, request, upstream, prompt, completion, quota").
		Order("occurred_at, id").Rows()
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		if err := ctx.Err(); err != nil {
			return err
		}
		row := MonthlyBillRow{QuotaPerUSD: unit}
		if err := rows.Scan(&row.ID, &row.At, &row.ChannelID, &row.Model, &row.Request, &row.Upstream, &row.Prompt, &row.Completion, &row.Quota); err != nil {
			return err
		}
		key := channelBillSnapshotKey{row.ChannelID, row.Model}
		total := remaining[key]
		if row.At < day.Day || row.At >= day.Until || total.Records < 1 ||
			row.Quota < 0 || row.Quota > total.Quota || row.Prompt < 0 || row.Prompt > total.Prompt ||
			row.Completion < 0 || row.Completion > total.Completion {
			return ErrChannelBillVersionChanged
		}
		total.Records--
		total.Quota -= row.Quota
		total.Prompt -= row.Prompt
		total.Completion -= row.Completion
		remaining[key] = total
		if row.At < until {
			if err := emit(row); err != nil {
				return err
			}
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for _, total := range remaining {
		if total.Records != 0 || total.Quota != 0 || total.Prompt != 0 || total.Completion != 0 {
			return ErrChannelBillVersionChanged
		}
	}
	return nil
}
