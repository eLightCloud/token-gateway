package service

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/model"
	"gorm.io/gorm"
)

func registerOrganizationInvoiceSchedule(ctx context.Context, now time.Time, after int) (int, int, error) {
	const organizationsPerPass = 16
	db := model.DB.WithContext(ctx)
	var organizations []model.Organization
	if err := db.Select("id", "created_at").Where("id > ?", after).Order("id").Limit(organizationsPerPass).Find(&organizations).Error; err != nil {
		return after, 0, err
	}
	through, err := model.OrganizationInvoiceSourceThrough(ctx, now)
	if err != nil {
		return after, 0, err
	}
	count := 0
	for _, org := range organizations {
		pending, err := registerOrganizationInvoiceCalendar(ctx, org, now, through)
		if pending {
			count++
		}
		if err != nil {
			if ctx.Err() != nil {
				return org.Id, count, err
			}
			logger.LogWarn(ctx, fmt.Sprintf("organization invoice scheduling failed: org=%d err=%v", org.Id, err))
		}
		after = org.Id
	}
	if len(organizations) < organizationsPerPass {
		after = 0
	}
	return after, count, nil
}

func invoiceCalendarPeriod(start, end time.Time) model.OrganizationInvoicePeriod {
	return model.OrganizationInvoicePeriod{
		StartDate: start.Format(time.DateOnly), EndDate: end.Format(time.DateOnly), Timezone: model.OrganizationInvoiceTimezone,
		StartTimestamp: start.Unix(), EndTimestamp: end.AddDate(0, 0, 1).Unix() - 1,
	}
}

func registerOrganizationInvoiceCalendar(ctx context.Context, organization model.Organization, now time.Time, through int64) (bool, error) {
	org := organization.Id
	today := model.BillingCalendarDay(now)
	yesterday := today.AddDate(0, 0, -1)
	if through <= 0 {
		return false, nil
	}
	first, err := model.OrganizationInvoiceFirstBillingAt(ctx, organization)
	if err != nil {
		return false, err
	}
	if first <= 0 || first > now.Unix() {
		return false, nil
	}
	var pending bool
	register := func(period model.OrganizationInvoicePeriod, refreshAt int64) error {
		if period.EndTimestamp < first || period.StartTimestamp > through || (period.EndTimestamp > through && period.StartTimestamp < today.Unix()) {
			return nil
		}
		_, queued, err := model.ScheduleOrganizationInvoicePeriod(ctx, org, period, now, refreshAt)
		pending = pending || queued
		return err
	}
	if err := register(invoiceCalendarPeriod(yesterday, yesterday), 0); err != nil {
		return pending, err
	}
	window := today.Add(now.Sub(today).Truncate(model.BillingTodaySnapshotInterval)).Unix()
	if err := register(invoiceCalendarPeriod(today, today), window); err != nil {
		return pending, err
	}
	db := model.DB.WithContext(ctx)
	start := time.Unix(first, 0).In(today.Location())
	if baseline, err := model.GetOrganizationInvoiceBaseline(org); err == nil {
		at, err := time.ParseInLocation("2006-01", model.FormatOrganizationInvoiceMonth(baseline.StartMonth), today.Location())
		if err != nil {
			return pending, err
		}
		if at.Before(start) {
			start = at
		}
	} else if !errors.Is(err, gorm.ErrRecordNotFound) {
		return pending, err
	}
	start = time.Date(start.Year(), start.Month(), 1, 0, 0, 0, 0, today.Location())

	// Only the first hole is queued per organization and pass. Ordinary
	// calendar passes project dates only and never refresh an entire month.
	var existing []int64
	until := min(yesterday.Unix(), through+1)
	if start.Unix() < until {
		if err := db.Model(&model.OrganizationInvoicePeriodSummary{}).
			Where("organization_id = ? AND calculation_version = ? AND period_start >= ? AND period_start < ? AND period_end = period_start + ?", org, model.OrganizationInvoiceSummaryCalculationVersion, start.Unix(), until, 86400-1).
			Where("status <> ? AND (finalized = ? OR status = ?)", model.OrganizationInvoiceSummaryStatusUncovered, true, model.OrganizationInvoiceSummaryStatusBuilding).
			Order("period_start").Pluck("period_start", &existing).Error; err != nil {
			return pending, err
		}
		for _, at := range existing {
			if start.Unix() != at {
				break
			}
			start = start.AddDate(0, 0, 1)
		}
		if start.Unix() < until {
			_, queued, err := model.ScheduleOrganizationInvoicePeriod(ctx, org, invoiceCalendarPeriod(start, start), now, 0)
			if err != nil {
				return pending, err
			}
			pending = pending || queued
		}
	}
	// Late changes must not prevent registration of today's work.
	if err := model.RefreshOrganizationInvoiceChanges(ctx, org, now); err != nil {
		return pending, err
	}
	changed, err := model.RecheckHistoricalOrganizationInvoiceFunding(ctx, org, now)
	return pending || changed, err
}
