package model

import (
	"context"
	"time"

	"gorm.io/gorm"
)

const OrganizationInvoiceWalletBuildVersion = 2

// Calendar work takes precedence over even explicitly requested history (priority 10).
const organizationInvoiceRecentPriority = 20

// Open daily previews deliberately keep their last publication. The next
// calendar window captures fresh facts; the closed day is repaired normally.
func excludeOpenDailyInvoicePreview(db *gorm.DB) *gorm.DB {
	today := BillingCalendarDay(time.Now()).Unix()
	return db.Where("(period_start <> ? OR period_end <> ?)", today, today+billingDaySeconds-1)
}

func organizationInvoiceDailyPeriod(period OrganizationInvoicePeriod, day time.Time) bool {
	return period.StartTimestamp == day.Unix() && period.EndTimestamp == day.Unix()+billingDaySeconds-1
}

// ScheduleOrganizationInvoicePeriod adopts existing work. Replacing a ready
// generation retains its publication and source-validated day caches.
func ScheduleOrganizationInvoicePeriod(ctx context.Context, org int, period OrganizationInvoicePeriod, now time.Time, refreshAt int64) (OrganizationInvoicePeriodSummary, bool, error) {
	summary, pending, err := RegisterOrganizationInvoiceSummary(org, period, false, now.Unix())
	if err != nil {
		return summary, pending, err
	}
	today := BillingCalendarDay(now)
	priority := 0
	if organizationInvoiceDailyPeriod(period, today) || organizationInvoiceDailyPeriod(period, today.AddDate(0, 0, -1)) {
		priority = organizationInvoiceRecentPriority
	}
	if pending {
		return summary, pending, prioritizeOrganizationInvoiceBuild(summary, priority)
	}
	if summary.Status == OrganizationInvoiceSummaryStatusReady && summary.Finalized &&
		summary.WalletBuildVersion == OrganizationInvoiceWalletBuildVersion &&
		summary.FundingCheckedAt <= now.Add(-organizationInvoiceFundingCheckInterval).Unix() {
		var stored struct{ FundingEvidence []byte }
		read := DB.WithContext(ctx).Model(&OrganizationInvoicePeriodSummary{}).
			Where("id = ? AND revision = ? AND status = ?", summary.Id, summary.Revision, summary.Status).
			Select("funding_evidence").Find(&stored)
		if read.Error != nil {
			return summary, false, read.Error
		}
		if read.RowsAffected == 0 {
			return adoptOrganizationInvoiceRegistration(org, period, ErrOrganizationInvoiceBuildSuperseded)
		}
		summary.FundingEvidence = stored.FundingEvidence
		changed, err := recheckOrganizationInvoiceFunding(ctx, summary, now)
		if err != nil {
			return summary, false, err
		}
		if changed {
			summary, pending, err = RegisterOrganizationInvoiceSummary(org, period, false, now.Unix())
			if err != nil || !pending {
				return summary, pending, err
			}
			return summary, true, prioritizeOrganizationInvoiceBuild(summary, priority)
		}
	}
	// Earlier versions counted a resource refusal as "boundary". Reopen
	// those previews once on the next window or at their final close.
	legacyBlocked := summary.Status == OrganizationInvoiceSummaryStatusFailed && !summary.Finalized &&
		summary.StatsRetryBlocked && summary.StatsRetryReason == "boundary" &&
		((refreshAt > 0 && summary.SourceAsOf < refreshAt) || now.Unix() > period.EndTimestamp)
	if !legacyBlocked && (summary.Status != OrganizationInvoiceSummaryStatusReady ||
		(summary.WalletBuildVersion == OrganizationInvoiceWalletBuildVersion && summary.SourceAsOf >= refreshAt)) {
		return summary, false, nil
	}
	periods := []OrganizationInvoicePeriod{period}
	token := organizationInvoiceRecalculationToken(org, periods, []OrganizationInvoicePeriodSummary{summary})
	if err := recalculateOrganizationInvoicePeriods(ctx, org, periods, token, now.Unix()); err != nil {
		return summary, false, err
	}
	current, err := LookupOrganizationInvoiceSummary(org, period, false)
	if err == nil && current != nil {
		return *current, current.Status == OrganizationInvoiceSummaryStatusBuilding, prioritizeOrganizationInvoiceBuild(*current, priority)
	}
	return summary, false, err
}

func OrganizationInvoiceFirstBillingAt(ctx context.Context, organization Organization) (int64, error) {
	var first int64
	if err := DB.WithContext(ctx).Model(&OrganizationMember{}).Where("organization_id = ?", organization.Id).
		Select("COALESCE(MIN(CASE WHEN billing_start_at > 0 THEN billing_start_at ELSE joined_at END),0)").Scan(&first).Error; err != nil {
		return 0, err
	}
	if first <= 0 || (organization.CreatedAt > 0 && organization.CreatedAt < first) {
		first = organization.CreatedAt
	}
	return first, nil
}

// The latest recorded consumption bounds automatic closure on restored or
// delayed log stores. Silence after the last observation cannot prove zero use.
// A live day remains a preview even when the last event is very recent.
func OrganizationInvoiceSourceThrough(ctx context.Context, now time.Time) (int64, error) {
	var latest int64
	if err := LOG_DB.WithContext(ctx).Model(&Log{}).Where("type = ? AND created_at <= ?", LogTypeConsume, now.Unix()).Select("created_at").Order("created_at DESC").Limit(1).Scan(&latest).Error; err != nil {
		return 0, err
	}
	if latest <= 0 {
		return 0, nil
	}
	if latest >= BillingCalendarDay(now).Unix() {
		return now.Unix(), nil
	}
	return BillingCalendarDay(time.Unix(latest, 0)).Unix() - 1, nil
}
