package model

import (
	"context"
	"errors"
	"time"

	"gorm.io/gorm"
)

// A daily opening is either the frozen baseline on its first day or the
// preceding published closing. Never replay the month's wallet activity here.
func organizationInvoiceDailyOpening(ctx context.Context, org int, scopes []organizationInvoiceAccountScope, period OrganizationInvoicePeriod) (map[int]int64, map[int]bool, error) {
	db := DB.WithContext(ctx)
	amounts := make(map[int]int64, len(scopes))
	known := make(map[int]bool, len(scopes))
	baseline, err := getOrganizationInvoiceBaseline(db, org)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return amounts, known, nil
	}
	if err != nil {
		return nil, nil, err
	}
	first, err := time.ParseInLocation("2006-01", FormatOrganizationInvoiceMonth(baseline.StartMonth), organizationInvoiceLocation)
	if err != nil {
		return nil, nil, err
	}
	if period.StartTimestamp < first.Unix() || len(scopes) == 0 {
		return amounts, known, nil
	}
	if period.StartTimestamp == first.Unix() {
		ids := make([]int, 0, len(scopes))
		for _, scope := range scopes {
			ids = append(ids, scope.userId)
		}
		var rows []OrganizationInvoiceAccountBaseline
		if err := db.Select("user_id", "opening_quota").Where("organization_id = ? AND user_id IN ?", org, ids).Find(&rows).Error; err != nil {
			return nil, nil, err
		}
		for _, row := range rows {
			amounts[row.UserId] = row.OpeningQuota
			known[row.UserId] = true
		}
		return amounts, known, nil
	}
	var prior OrganizationInvoicePeriodSummary
	err = db.Select("id,organization_id,period_start,period_end,revision,status,wallet_build_version,wallet_payload").Where("organization_id = ? AND period_start = ? AND period_end = ? AND calculation_version = ?", org, period.StartTimestamp-billingDaySeconds, period.StartTimestamp-1, OrganizationInvoiceSummaryCalculationVersion).
		Where("status = ? AND finalized = ? AND wallet_dependency_pending = ?", OrganizationInvoiceSummaryStatusReady, true, false).Limit(1).Find(&prior).Error
	if err != nil {
		return nil, nil, err
	}
	if prior.Id == 0 {
		return nil, nil, nil
	}
	snapshot, err := PublishedOrganizationInvoiceDay(prior, InvoiceOverview)
	if err != nil {
		return nil, nil, err
	}
	if snapshot == nil || snapshot.SourceAsOf != period.StartTimestamp-1 {
		return nil, nil, nil
	}
	for _, account := range snapshot.Accounts {
		f := account.Financials
		if f.walletBalances != nil && f.SourceFactsComplete && f.ClosingBalanceAmountUSD != "" && (f.ReconciliationStatus == "derived" || f.ReconciliationStatus == "reconciled") {
			amounts[account.UserId] = f.walletBalances.Closing
			known[account.UserId] = true
		}
	}
	return amounts, known, nil
}
