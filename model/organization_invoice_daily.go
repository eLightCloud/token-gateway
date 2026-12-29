package model

import (
	"context"
	"errors"
	"time"

	"gorm.io/gorm"
)

// Intervals are inclusive Beijing dates. AsOf is the actual cutoff of the last
// publication. A partial last day never implies that the day has closed.
type OrganizationInvoiceCoverage struct {
	Status           string      `json:"status"`
	CoveredIntervals [][2]string `json:"covered_intervals"`
	MissingIntervals [][2]string `json:"missing_intervals"`
	AsOf             int64       `json:"as_of"`
}

func OrganizationInvoiceDays(period OrganizationInvoicePeriod) ([]OrganizationInvoicePeriod, error) {
	if _, err := organizationInvoiceMonths(period); err != nil {
		return nil, err
	}
	if period.StartTimestamp <= 0 || period.EndTimestamp < period.StartTimestamp {
		return nil, errors.New("invalid invoice date range")
	}
	var days []OrganizationInvoicePeriod
	for start := time.Unix(period.StartTimestamp, 0).In(organizationInvoiceLocation); start.Unix() <= period.EndTimestamp; start = start.AddDate(0, 0, 1) {
		day := start.Format(time.DateOnly)
		days = append(days, OrganizationInvoicePeriod{StartDate: day, EndDate: day, Timezone: OrganizationInvoiceTimezone, StartTimestamp: start.Unix(), EndTimestamp: start.AddDate(0, 0, 1).Unix() - 1})
	}
	return days, nil
}

func invoiceDailyRange(tx *gorm.DB, org int, period OrganizationInvoicePeriod) *gorm.DB {
	return tx.Model(&OrganizationInvoicePeriodSummary{}).
		Where("organization_id = ? AND calculation_version = ? AND period_start BETWEEN ? AND ? AND period_end = period_start + ?", org, OrganizationInvoiceSummaryCalculationVersion, period.StartTimestamp, period.EndTimestamp, billingDaySeconds-1).
		Order("period_start")
}

type OrganizationInvoiceView int

const (
	InvoiceStatusOnly OrganizationInvoiceView = iota
	InvoiceOverview
	InvoiceFull
)

// A single range query binds the token to the columns actually read. Empty
// payloads on invalidated and uncovered days cannot be served as publications.
func ReadOrganizationInvoiceDays(ctx context.Context, org int, period OrganizationInvoicePeriod, days []OrganizationInvoicePeriod, view OrganizationInvoiceView) ([]OrganizationInvoicePeriodSummary, string, error) {
	cols := []string{"id", "period_start", "period_end", "revision", "status", "stage", "source_as_of", "wallet_dependency_pending"}
	query := invoiceDailyRange(DB.WithContext(ctx), org, period)
	if view != InvoiceStatusOnly {
		cols = append(cols, "failure_kind", "stats_retry_revision", "stats_retry_blocked", "stats_retry_reason", "finalized", "wallet_build_version", "wallet_payload")
		if view == InvoiceFull {
			cols = append(cols, "payload")
		}
	}
	var rows []OrganizationInvoicePeriodSummary
	if err := query.Select(cols).Find(&rows).Error; err != nil {
		return nil, "", err
	}
	for i := range rows {
		rows[i].OrganizationId = org
		rows[i].CalculationVersion = OrganizationInvoiceSummaryCalculationVersion
	}
	return rows, organizationInvoiceRecalculationToken(org, days, rows), nil
}

// Retain the published revision during an explicit refresh. A source
// invalidation clears payload and cannot be mistaken for a valid publication.
func PublishedOrganizationInvoiceDay(row OrganizationInvoicePeriodSummary, view OrganizationInvoiceView) (*OrganizationInvoice, error) {
	if row.Status == OrganizationInvoiceSummaryStatusInvalidated || row.Status == OrganizationInvoiceSummaryStatusUncovered || len(row.WalletPayload) == 0 {
		if row.Status == OrganizationInvoiceSummaryStatusReady {
			return nil, errors.New("published invoice day has no payload")
		}
		return nil, nil
	}
	if row.WalletBuildVersion != OrganizationInvoiceWalletBuildVersion {
		return nil, errors.New("invoice day requires snapshot migration")
	}
	day, err := decodeOrganizationInvoiceDay(row, view == InvoiceOverview)
	if err != nil {
		return nil, err
	}
	if day.Period.StartTimestamp != row.PeriodStart || day.Period.EndTimestamp != row.PeriodEnd || day.SourceAsOf < row.PeriodStart || day.SourceAsOf > row.PeriodEnd {
		return nil, errors.New("invoice publication is outside its day")
	}
	if day.SourceAsOf < row.PeriodEnd && row.PeriodEnd < time.Now().Unix() {
		return nil, nil
	}
	if row.WalletDependencyPending {
		for i := range day.Accounts {
			f := &day.Accounts[i].Financials
			f.OpeningBalanceAmountUSD, f.ClosingBalanceAmountUSD = "", ""
			f.ReconciliationDifferenceAmountUSD = nil
			if f.walletBalances != nil {
				f.walletBalances.Difference = nil
			}
			if f.ReconciliationStatus != "unavailable" {
				f.ReconciliationStatus = "incomplete"
			}
		}
	}
	return day, nil
}

func (c *OrganizationInvoiceCoverage) RecordDay(date string, covered bool) {
	intervals := &c.MissingIntervals
	if covered {
		intervals = &c.CoveredIntervals
	}
	n := len(*intervals)
	if n > 0 {
		last := &(*intervals)[n-1]
		previous, _ := time.Parse(time.DateOnly, last[1])
		if previous.AddDate(0, 0, 1).Format(time.DateOnly) == date {
			last[1] = date
			return
		}
	}
	*intervals = append(*intervals, [2]string{date, date})
}

func (inv *OrganizationInvoice) Partial() bool {
	return inv.Coverage != nil && inv.Coverage.Status == "partial"
}
