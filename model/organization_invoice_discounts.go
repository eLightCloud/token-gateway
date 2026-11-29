package model

import (
	"context"
	"errors"
	"sort"

	"github.com/QuantumNous/new-api/common"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

type OrganizationInvoiceDiscounts struct {
	Reason                 string                                `json:"reason,omitempty"`
	Status                 string                                `json:"status"`
	RawRows                int64                                 `json:"raw_rows"`
	Rows                   []OrganizationInvoiceDiscountRow      `json:"rows"`
	FundingBridge          []OrganizationInvoiceFundingBridgeRow `json:"funding_bridge,omitempty"`
	Refunds                []OrganizationInvoiceRefundRow        `json:"refunds,omitempty"`
	RefundsAvailable       bool                                  `json:"refunds_available"`
	FundingBridgeAvailable bool                                  `json:"funding_bridge_available"`
}

type OrganizationInvoiceDiscountRow struct {
	UserID            int             `json:"user_id"`
	Model             string          `json:"model"`
	Source            string          `json:"source"`
	Ratio             int64           `json:"ratio"`
	Records           int64           `json:"records"`
	Base              int64           `json:"base_quota"`
	Charged           int64           `json:"charged_quota"`
	HistoricalRecords int64           `json:"historical_records"`
	HistoricalBase    decimal.Decimal `json:"historical_base_cny"`
	HistoricalCharged decimal.Decimal `json:"historical_charged_cny"`
}

type OrganizationInvoiceFundingBridgeRow struct {
	Kind      string `json:"kind"`
	UserID    int    `json:"user_id"`
	Date      string `json:"date"`
	Reference string `json:"reference"`
	Quota     int64  `json:"quota"`
}

type organizationInvoiceDiscountKey struct {
	userID        int
	model, source string
	ratio         int64
}

func buildOrganizationInvoiceDiscounts(ctx context.Context, org int, period OrganizationInvoicePeriod, invoice *OrganizationInvoice) (result *OrganizationInvoiceDiscounts, buildErr error) {
	projection := &OrganizationInvoiceDiscounts{Status: "unavailable", RawRows: invoice.ExpenseCoverage.TotalRows, Rows: []OrganizationInvoiceDiscountRow{}}
	defer func() {
		if buildErr != nil && result == nil {
			projection.Status = "unavailable"
			projection.Reason = "source_read_failed"
			projection.Rows = nil
			result = projection
		}
	}()
	var sectionErr error
	scopes, err := getOrganizationInvoiceAccountScopes(org, period)
	if err != nil {
		return nil, err
	}
	members, err := activeAndHistoricalOrganizationMembers(org, 0)
	if err != nil {
		return nil, err
	}
	byUser := make(map[int][]OrganizationMember)
	ids := make([]int, 0, len(scopes))
	for _, member := range members {
		byUser[member.UserId] = append(byUser[member.UserId], member)
	}
	for _, scope := range scopes {
		ids = append(ids, scope.userId)
	}
	if len(ids) == 0 {
		projection.Status = "complete"
		projection.FundingBridgeAvailable = true
		projection.RefundsAvailable = true
		return projection, nil
	}
	if period.StartDate == period.EndDate {
		projection.FundingBridgeAvailable = true
	} else {
		if err := buildOrganizationInvoiceFundingBridge(ctx, period, scopes, byUser, projection); err != nil {
			if ctx.Err() != nil || IsOrganizationStatsYield(err) {
				return nil, err
			}
			sectionErr = err
		}
	}
	source, ok := ctx.Value(organizationInvoiceSourceContextKey{}).(*organizationInvoiceSource)
	if !ok || common.UsingLogDatabase(common.DatabaseTypeClickHouse) || !common.LogConsumeEnabled {
		projection.Reason = "source_unavailable"
		return projection, sectionErr
	}
	if err := buildOrganizationInvoiceRefundEvidence(ctx, period, scopes, ids, source.logId, projection); err != nil && !errors.Is(err, errOrganizationInvoiceDiscountCapacity) {
		if ctx.Err() != nil || IsOrganizationStatsYield(err) {
			return nil, err
		}
		sectionErr = errors.Join(sectionErr, err)
	}
	if projection.RawRows == 0 && invoice.ExpenseCoverage.Status == "complete" {
		projection.Status = "complete"
		return projection, sectionErr
	}
	charges := make(map[organizationInvoiceDiscountKey]OrganizationInvoiceDiscountRow)
	err = forEachOrganizationInvoiceKeysetBatch[organizationInvoiceExpenseLog](ctx,
		[]string{"id", "user_id", "created_at", "type", "quota", "model_name", "other"},
		func(q *gorm.DB) *gorm.DB {
			return q.Where("user_id IN ? AND created_at >= ? AND created_at <= ? AND id <= ? AND type = ?", ids,
				max(period.StartTimestamp, source.clearedBefore), period.EndTimestamp, source.logId, LogTypeConsume).
				Where("other LIKE ? AND other LIKE ?", `%"base_quota"%`, `%"pricing_version"%`)
		},
		func(rows []organizationInvoiceExpenseLog) error {
			for _, log := range rows {
				if !organizationInvoiceSliceOwnsConsumption(byUser[log.UserId], organizationInvoiceTimeSlice{start: period.StartTimestamp, endExclusive: period.EndTimestamp + 1}, log.UserId, log.CreatedAt) {
					continue
				}
				row, valid := organizationInvoiceDiscountEvidence(log)
				if !valid {
					continue
				}
				if len(charges) >= organizationInvoiceExportDetailLimit {
					return errOrganizationInvoiceDiscountCapacity
				}
				if err := mergeOrganizationInvoiceDiscountRow(charges, row); err != nil {
					return err
				}
			}
			return nil
		})
	if errors.Is(err, errOrganizationInvoiceDiscountCapacity) {
		projection.Reason = "capacity"
		return projection, sectionErr
	}
	if err != nil {
		return nil, errors.Join(sectionErr, err)
	}
	// Reduce the projection to account/model cells proven to belong to the
	// published expense. A source mismatch never overstates a verified subtotal.
	type cell struct {
		userID int
		model  string
	}
	confirmed := make(map[cell]int64)
	evidence := make(map[cell]int64)
	for _, model := range invoice.ModelRows {
		for _, account := range model.AccountAmounts {
			confirmed[cell{account.UserId, model.ModelName}] = account.GrossQuota
		}
	}
	for _, row := range charges {
		key := cell{row.UserID, row.Model}
		quota := evidence[key]
		if err := addOrganizationInvoiceQuota(&quota, row.Charged); err != nil {
			return nil, err
		}
		evidence[key] = quota
	}
	var verified int64
	for _, row := range charges {
		key := cell{row.UserID, row.Model}
		if quota, exists := confirmed[key]; !exists || evidence[key] > quota {
			continue
		}
		verified += row.Records
		projection.Rows = append(projection.Rows, row)
	}
	switch {
	case verified == projection.RawRows && invoice.ExpenseCoverage.Status == "complete" && invoice.ExpenseCoverage.TaskRows == 0:
		projection.Status = "complete"
	case verified > 0:
		projection.Status = "partial"
	}
	if projection.Status != "complete" {
		projection.Reason = "incomplete_evidence"
	}
	sortOrganizationInvoiceDiscounts(projection.Rows)
	return projection, sectionErr
}

var errOrganizationInvoiceDiscountCapacity = errors.New("organization invoice discount grouping exceeds its capacity")

func organizationInvoiceDiscountEvidence(log organizationInvoiceExpenseLog) (OrganizationInvoiceDiscountRow, bool) {
	var facts struct {
		organizationInvoiceTaskLogMetadata
		Base    *int64          `json:"base_quota"`
		Ratio   decimal.Decimal `json:"personal_ratio"`
		Source  string          `json:"pricing_source"`
		Version int             `json:"pricing_version"`
	}
	if common.UnmarshalJsonStr(log.Other, &facts) != nil || facts.IsTask || facts.TaskId != "" || facts.BillingStage == "reservation" ||
		facts.Base == nil || *facts.Base < 0 || *facts.Base > int64(common.MaxQuota) ||
		facts.Version != RealtimePricingVersion || !facts.Ratio.IsPositive() {
		return OrganizationInvoiceDiscountRow{}, false
	}
	switch facts.Source {
	case "organization", "user", "system":
	default:
		return OrganizationInvoiceDiscountRow{}, false
	}
	scaled := facts.Ratio.Shift(6)
	if !scaled.IsInteger() || !scaled.BigInt().IsInt64() {
		return OrganizationInvoiceDiscountRow{}, false
	}
	ratio := scaled.IntPart()
	charged, clamp, err := RealtimeCustomerQuota(int(*facts.Base), ratio, facts.Version)
	if err != nil || clamp != nil || int64(charged) != log.Quota {
		return OrganizationInvoiceDiscountRow{}, false
	}
	row := OrganizationInvoiceDiscountRow{UserID: log.UserId, Model: log.ModelName, Source: facts.Source, Ratio: ratio, Records: 1, Base: *facts.Base, Charged: log.Quota}
	if money := VerifiedBillingLogMoneySnapshot(LogTypeConsume, row.Charged, log.Other); money != nil {
		scale, _ := decimal.NewFromString(money.QuotaPerUnit)
		rate, _ := decimal.NewFromString(money.ExchangeRate)
		row.HistoricalRecords = 1
		row.HistoricalCharged = decimal.NewFromInt(row.Charged).Mul(rate).DivRound(scale, 24)
		row.HistoricalBase = decimal.NewFromInt(row.Base).Mul(rate).DivRound(scale, 24)
	}
	return row, true
}

func mergeOrganizationInvoiceDiscountRow(rows map[organizationInvoiceDiscountKey]OrganizationInvoiceDiscountRow, row OrganizationInvoiceDiscountRow) error {
	key := organizationInvoiceDiscountKey{row.UserID, row.Model, row.Source, row.Ratio}
	combined := rows[key]
	combined.UserID, combined.Model, combined.Source, combined.Ratio = row.UserID, row.Model, row.Source, row.Ratio
	for _, amount := range []struct {
		target *int64
		delta  int64
	}{
		{&combined.Records, row.Records}, {&combined.HistoricalRecords, row.HistoricalRecords},
		{&combined.Base, row.Base}, {&combined.Charged, row.Charged},
	} {
		if err := addOrganizationInvoiceQuota(amount.target, amount.delta); err != nil {
			return err
		}
	}
	combined.HistoricalBase = combined.HistoricalBase.Add(row.HistoricalBase)
	combined.HistoricalCharged = combined.HistoricalCharged.Add(row.HistoricalCharged)
	rows[key] = combined
	return nil
}

func sortOrganizationInvoiceDiscounts(rows []OrganizationInvoiceDiscountRow) {
	sort.Slice(rows, func(i, j int) bool {
		a, b := rows[i], rows[j]
		if a.UserID != b.UserID {
			return a.UserID < b.UserID
		}
		if a.Model != b.Model {
			return a.Model < b.Model
		}
		if a.Source != b.Source {
			return a.Source < b.Source
		}
		return a.Ratio < b.Ratio
	})
}

func combineOrganizationInvoiceDiscounts(invoices []*OrganizationInvoice) (*OrganizationInvoiceDiscounts, error) {
	result := &OrganizationInvoiceDiscounts{Status: "complete", Rows: []OrganizationInvoiceDiscountRow{}, FundingBridgeAvailable: true, RefundsAvailable: true}
	rows := make(map[organizationInvoiceDiscountKey]OrganizationInvoiceDiscountRow)
	for _, invoice := range invoices {
		d := invoice.Discounts
		if d == nil {
			result.Reason = "incomplete_evidence"
			result.RawRows += invoice.ExpenseCoverage.TotalRows
			result.Status = "unavailable"
			result.FundingBridgeAvailable = false
			result.RefundsAvailable = false
			continue
		}
		result.RawRows += d.RawRows
		if d.Status != "complete" && d.Reason != "" {
			if result.Reason == "" {
				result.Reason = d.Reason
			} else if result.Reason != d.Reason {
				result.Reason = "incomplete_evidence"
			}
		}
		if result.Status == "complete" && d.Status != "complete" {
			result.Status = d.Status
		}
		result.FundingBridgeAvailable = result.FundingBridgeAvailable && d.FundingBridgeAvailable
		result.FundingBridge = append(result.FundingBridge, d.FundingBridge...)
		result.Refunds = append(result.Refunds, d.Refunds...)
		result.RefundsAvailable = result.RefundsAvailable && d.RefundsAvailable
		for _, row := range d.Rows {
			if err := mergeOrganizationInvoiceDiscountRow(rows, row); err != nil {
				return nil, err
			}
		}
	}
	for _, row := range rows {
		result.Rows = append(result.Rows, row)
	}
	if result.Status == "unavailable" && len(rows) > 0 {
		result.Status = "partial"
	}
	sort.Slice(result.FundingBridge, func(i, j int) bool {
		a, b := result.FundingBridge[i], result.FundingBridge[j]
		if a.Date != b.Date {
			return a.Date < b.Date
		}
		if a.UserID != b.UserID {
			return a.UserID < b.UserID
		}
		if a.Kind != b.Kind {
			return a.Kind < b.Kind
		}
		return a.Reference < b.Reference
	})
	sortOrganizationInvoiceDiscounts(result.Rows)
	return result, nil
}
