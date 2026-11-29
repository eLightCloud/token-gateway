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
	count := 0
	for _, org := range organizations {
		pending, err := registerOrganizationInvoiceCalendar(ctx, org, now)
		if pending {
			count++
		}
		if err != nil {
			if ctx.Err() != nil {
				return after, count, err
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

func registerOrganizationInvoiceCalendar(ctx context.Context, organization model.Organization, now time.Time) (bool, error) {
	org := organization.Id
	today := model.BillingCalendarDay(now)
	yesterday := today.AddDate(0, 0, -1)
	month := time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, today.Location())
	first, err := model.OrganizationInvoiceFirstBillingAt(ctx, organization)
	if err != nil {
		return false, err
	}
	if first <= 0 || first > now.Unix() {
		return false, nil
	}
	var pending bool
	register := func(period model.OrganizationInvoicePeriod, refreshAt int64) error {
		if period.EndTimestamp < first {
			return nil
		}
		_, queued, err := model.ScheduleOrganizationInvoicePeriod(ctx, org, period, now, refreshAt)
		pending = pending || queued
		return err
	}
	if !yesterday.Before(month) {
		if err := register(invoiceCalendarPeriod(month, yesterday), 0); err != nil {
			return pending, err
		}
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

	// Close or rebuild at most one historical month per pass for each org.
	// Earlier months supply the opening balance of later periods.
	var rows []model.OrganizationInvoicePeriodSummary
	if err := db.Select("period_start", "period_end", "status", "failure_kind", "stats_retry_blocked", "finalized", "wallet_build_version").
		Where("organization_id = ? AND calculation_version = ? AND period_start >= ? AND period_start < ? AND period_end >= period_start + ?",
			org, model.OrganizationInvoiceSummaryCalculationVersion, start.Unix(), month.Unix(), 28*86400-1).
		Find(&rows).Error; err != nil {
		return pending, err
	}
	known := make(map[[2]int64]model.OrganizationInvoicePeriodSummary, len(rows))
	for _, row := range rows {
		known[[2]int64{row.PeriodStart, row.PeriodEnd}] = row
	}
	for cursor := start; cursor.Before(month); cursor = cursor.AddDate(0, 1, 0) {
		period := invoiceCalendarPeriod(cursor, cursor.AddDate(0, 1, -1))
		prior := known[[2]int64{period.StartTimestamp, period.EndTimestamp}]
		if prior.Status == model.OrganizationInvoiceSummaryStatusReady && prior.Finalized &&
			prior.WalletBuildVersion == model.OrganizationInvoiceWalletBuildVersion {
			continue
		}
		if prior.Status == model.OrganizationInvoiceSummaryStatusFailed && (prior.FailureKind == model.OrganizationInvoiceFailureKindData || prior.StatsRetryBlocked) {
			continue
		}
		_, queued, err := model.ScheduleOrganizationInvoicePeriod(ctx, org, period, now, 0)
		if err != nil {
			return pending, err
		}
		pending = pending || queued
		break
	}
	// Existing custom and daily publications also get a whole-period rebuild.
	var prior model.OrganizationInvoicePeriodSummary
	if err := db.Select("period_start", "period_end").
		Where("organization_id = ? AND calculation_version = ? AND period_end < ?",
			org, model.OrganizationInvoiceSummaryCalculationVersion, yesterday.Unix()).
		Where("(status = ? AND wallet_build_version = 0) OR (status = ? AND finalized = ? AND stats_retry_blocked = ? AND stats_retry_reason = ?)",
			model.OrganizationInvoiceSummaryStatusReady, model.OrganizationInvoiceSummaryStatusFailed, false, true, "boundary").
		Order("period_start, period_end").Limit(1).Find(&prior).Error; err != nil {
		return pending, err
	}
	if prior.PeriodStart > 0 {
		period := invoiceCalendarPeriod(time.Unix(prior.PeriodStart, 0).In(today.Location()), time.Unix(prior.PeriodEnd, 0).In(today.Location()))
		if err := register(period, 0); err != nil {
			return pending, err
		}
	}
	changed, err := model.RecheckHistoricalOrganizationInvoiceFunding(ctx, org, now)
	return pending || changed, err
}
