package model

import (
	"errors"
	"sort"
	"time"
)

func CombineOrganizationInvoiceSummaries(
	period OrganizationInvoicePeriod,
	invoices []*OrganizationInvoice,
) (*OrganizationInvoice, error) {
	if len(invoices) == 0 {
		return nil, errors.New("organization invoice has no ready daily summaries")
	}
	type accountAccumulator struct {
		account   OrganizationInvoiceAccount
		financial OrganizationInvoiceAccountFinancials
		lastEnd   int64
		gap       bool
	}
	type categoryAccumulator struct {
		row           OrganizationInvoiceCategoryRow
		models        map[string]struct{}
		accountQuotas map[int]int64
	}

	accounts := make(map[int]*accountAccumulator)
	categories := make(map[string]*categoryAccumulator)
	models := make(map[string]*organizationInvoiceModelAccumulator)
	result := &OrganizationInvoice{
		GenerationStatus:   OrganizationInvoiceGenerationStatusReady,
		CalculationVersion: OrganizationInvoiceSummaryCalculationVersion,
		Period:             period,
		Currency:           "USD",
		OverviewOnly:       invoices[0] != nil && invoices[0].OverviewOnly,
	}
	scale, err := result.quotaScaleForDisplay()
	if err != nil {
		return nil, err
	}
	result.presentationQuotaPerUSD = scale.String()
	var publishedOrg int
	publications := make([]OrganizationInvoicePeriodSummary, 0, len(invoices))
	var priorEnd int64
	for _, invoice := range invoices {
		if invoice == nil || invoice.GenerationStatus != OrganizationInvoiceGenerationStatusReady {
			return nil, errors.New("organization invoice daily summary is not ready")
		}
		if invoice.OverviewOnly != result.OverviewOnly {
			return nil, errors.New("cannot combine overview and full organization invoices")
		}
		if priorEnd > 0 && invoice.Period.StartTimestamp <= priorEnd {
			return nil, errors.New("overlapping invoice publications")
		}
		priorEnd = invoice.Period.EndTimestamp
		ref := invoice.publicationReference
		if ref.ID > 0 {
			if publishedOrg != 0 && publishedOrg != ref.OrganizationID {
				return nil, errors.New("invoice organizations do not match")
			}
			publishedOrg = ref.OrganizationID
			publications = append(publications, OrganizationInvoicePeriodSummary{Id: ref.ID, Revision: ref.Revision, WalletDependencyPending: ref.WalletDependencyPending, Status: OrganizationInvoiceSummaryStatusReady})
		}
		if err := mergeOrganizationInvoiceExpenseCoverage(&result.ExpenseCoverage, invoice.ExpenseCoverage); err != nil {
			return nil, err
		}
		if invoice.EvidenceAsOf > result.EvidenceAsOf {
			result.EvidenceAsOf = invoice.EvidenceAsOf
		}
		if invoice.WalletWarning != "" {
			result.WalletWarning = invoice.WalletWarning
		}
		if invoice.CoveragePeriod.EndTimestamp > result.CoveragePeriod.EndTimestamp {
			result.CoveragePeriod.EndTimestamp = invoice.CoveragePeriod.EndTimestamp
		}
		if invoice.SourceAsOf > result.SourceAsOf {
			result.SourceAsOf = invoice.SourceAsOf
		}
		if invoice.Revision > result.Revision {
			result.Revision = invoice.Revision
		}
		if err := addOrganizationInvoiceQuota(&result.GrossTotalQuota, invoice.GrossTotalQuota); err != nil {
			return nil, err
		}

		for _, account := range invoice.Accounts {
			item, exists := accounts[account.UserId]
			if !exists {
				copy := account
				copy.GrossQuota = 0
				copy.Financials = OrganizationInvoiceAccountFinancials{}
				item = &accountAccumulator{account: copy}
				accounts[account.UserId] = item
			}
			if err := addOrganizationInvoiceQuota(&item.account.GrossQuota, account.GrossQuota); err != nil {
				return nil, err
			}
			wallet := account.Financials
			if wallet.ReconciliationStatus != "unavailable" && (wallet.Flow == nil || wallet.walletBalances == nil) {
				result.WalletWarning = "wallet quota evidence unavailable; recalculate the period"
			}
			if item.lastEnd != 0 && item.lastEnd+1 != invoice.Period.StartTimestamp {
				item.gap = true
			}
			item.lastEnd = invoice.Period.EndTimestamp
			item.account.exportName = account.exportName
			if err := addOrganizationInvoiceFinancials(&item.financial, wallet); err != nil {
				return nil, err
			}
		}

		for _, row := range invoice.CategoryRows {
			if row.CategoryKey == "" || len(row.Models) == 0 {
				return nil, errors.New("organization invoice category summary is invalid")
			}
			item, exists := categories[row.CategoryKey]
			if !exists {
				item = &categoryAccumulator{
					row:    row,
					models: make(map[string]struct{}),
				}
				if !result.OverviewOnly {
					item.accountQuotas = make(map[int]int64)
				}
				item.row.GrossQuota = 0
				categories[row.CategoryKey] = item
			}
			for _, modelName := range row.Models {
				item.models[modelName] = struct{}{}
			}
			if err := addOrganizationInvoiceQuota(&item.row.GrossQuota, row.GrossQuota); err != nil {
				return nil, err
			}
			if err := mergeOrganizationInvoiceAccountAmounts(item.accountQuotas, row.AccountAmounts); err != nil {
				return nil, err
			}
		}

		for _, row := range invoice.ModelRows {
			item, exists := models[row.ModelName]
			if !exists {
				item = &organizationInvoiceModelAccumulator{
					modelName:   row.ModelName,
					categoryKey: row.CategoryKey,
				}
				if !result.OverviewOnly {
					item.accountQuotas = make(map[int]int64)
				}
				models[row.ModelName] = item
			}
			if err := addOrganizationInvoiceQuota(&item.grossQuota, row.GrossQuota); err != nil {
				return nil, err
			}
			if err := mergeOrganizationInvoiceAccountAmounts(item.accountQuotas, row.AccountAmounts); err != nil {
				return nil, err
			}
		}
	}

	result.Accounts = make([]OrganizationInvoiceAccount, 0, len(accounts))
	for _, item := range accounts {
		if err := item.financial.applyWalletUSD(item.account.UserId, scale); err != nil {
			return nil, err
		}
		if item.gap && item.financial.ReconciliationStatus != "unavailable" {
			item.financial.OpeningBalanceAmountUSD = ""
			item.financial.ClosingBalanceAmountUSD = ""
			item.financial.ReconciliationStatus = "incomplete"
		}
		item.account.Financials = item.financial
		result.Accounts = append(result.Accounts, item.account)
	}
	sort.Slice(result.Accounts, func(i, j int) bool {
		if result.Accounts[i].GrossQuota != result.Accounts[j].GrossQuota {
			return result.Accounts[i].GrossQuota > result.Accounts[j].GrossQuota
		}
		if result.Accounts[i].Username != result.Accounts[j].Username {
			return result.Accounts[i].Username < result.Accounts[j].Username
		}
		return result.Accounts[i].UserId < result.Accounts[j].UserId
	})

	result.CategoryRows = make([]OrganizationInvoiceCategoryRow, 0, len(categories))
	for _, item := range categories {
		item.row.Models = make([]string, 0, len(item.models))
		for modelName := range item.models {
			item.row.Models = append(item.row.Models, modelName)
		}
		sort.Strings(item.row.Models)
		item.row.AccountAmounts = buildOrganizationInvoiceAccountAmounts(item.accountQuotas, result.Accounts)
		result.CategoryRows = append(result.CategoryRows, item.row)
	}
	sort.Slice(result.CategoryRows, func(i, j int) bool {
		left := organizationInvoiceCategoryForModel(result.CategoryRows[i].Models[0])
		right := organizationInvoiceCategoryForModel(result.CategoryRows[j].Models[0])
		if left.sortOrder != right.sortOrder {
			return left.sortOrder < right.sortOrder
		}
		return result.CategoryRows[i].CategoryKey < result.CategoryRows[j].CategoryKey
	})

	result.ModelRows = buildOrganizationInvoiceModelRows(models, result.Accounts, result.GrossTotalQuota)
	if result.CoveragePeriod.EndTimestamp == 0 {
		result.CoveragePeriod = period
	} else {
		result.CoveragePeriod.StartTimestamp = period.StartTimestamp
		result.CoveragePeriod.StartDate = period.StartDate
		result.CoveragePeriod.Timezone = period.Timezone
		result.CoveragePeriod.EndDate = time.Unix(result.CoveragePeriod.EndTimestamp, 0).In(organizationInvoiceLocation).Format("2006-01-02")
	}
	if result.OverviewOnly {
		result.OverviewDiscount, err = combineOrganizationInvoiceOverviewDiscounts(invoices)
	} else {
		result.Discounts, err = combineOrganizationInvoiceDiscounts(invoices)
	}
	if err != nil {
		return nil, err
	}
	result.PendingSettlementCount = result.ExpenseCoverage.PendingSettlementCount
	result.applyConsumptionUSD(scale)
	if len(publications) == len(invoices) {
		periods, err := OrganizationInvoiceDays(period)
		if err != nil {
			return nil, err
		}
		result.publicationToken = organizationInvoiceRecalculationToken(publishedOrg, periods, publications)
	}
	return result, nil
}

func mergeOrganizationInvoiceAccountAmounts(quotas map[int]int64, amounts []OrganizationInvoiceAccountAmount) error {
	if quotas == nil {
		return nil
	}
	for _, amount := range amounts {
		quota := quotas[amount.UserId]
		if err := addOrganizationInvoiceQuota(&quota, amount.GrossQuota); err != nil {
			return err
		}
		quotas[amount.UserId] = quota
	}
	return nil
}

func combineOrganizationInvoiceOverviewDiscounts(invoices []*OrganizationInvoice) (*BillingDiscountCoverage, error) {
	var total BillingDiscountCoverage
	deltas := make(map[string]int64)
	incomplete := false
	for _, invoice := range invoices {
		day := invoice.OverviewDiscount
		if day == nil {
			day = &BillingDiscountCoverage{Eligible: invoice.ExpenseCoverage.TotalRows}
			if invoice.Discounts != nil {
				day.Eligible = invoice.Discounts.RawRows
			}
			incomplete = true
		}
		if day.UnknownScope || (invoice.Discounts != nil && invoice.Discounts.Status != "complete") {
			incomplete = true
		}
		for _, field := range []struct {
			target *int64
			value  int64
		}{
			{&total.Base, day.Base}, {&total.Charged, day.Charged},
			{&total.Eligible, day.Eligible}, {&total.Verified, day.Verified},
		} {
			if err := addOrganizationInvoiceQuota(field.target, field.value); err != nil {
				return nil, err
			}
		}
		for key, delta := range invoice.discountDeltas {
			net, err := addOrganizationInvoiceSignedQuota(deltas[key], delta)
			if err != nil {
				return nil, err
			}
			deltas[key] = net
		}
	}
	// Classify after combining the same pricing group across all days,
	// exactly as for the full report. The checked totals bound both sums.
	for _, delta := range deltas {
		total.Discount += max(0, delta)
		total.Markup += max(0, -delta)
	}
	// CustomerCoverage determines scope once for the entire requested period.
	total.UnknownScope = incomplete && total.Eligible <= total.Verified
	return &total, nil
}

// Sum recorded integer movements and convert once, retaining the first
// opening and final closing. A missing observation is never a zero balance.
func addOrganizationInvoiceFinancials(target *OrganizationInvoiceAccountFinancials, value OrganizationInvoiceAccountFinancials) error {
	if value.Flow == nil || value.walletBalances == nil || value.ReconciliationStatus == "unavailable" || target.ReconciliationStatus == "unavailable" {
		*target = OrganizationInvoiceAccountFinancials{ReconciliationStatus: "unavailable", CalculationVersion: OrganizationInvoiceSummaryCalculationVersion}
		return nil
	}
	if target.Flow == nil {
		*target = value
		flow, balances := *value.Flow, *value.walletBalances
		target.Flow = &flow
		target.walletBalances = &balances
		return nil
	}
	if err := addOrganizationInvoiceWalletFlow(target.Flow, *value.Flow); err != nil {
		return err
	}
	target.SourceFactsComplete = target.SourceFactsComplete && value.SourceFactsComplete
	if target.ReconciliationStatus != "incomplete" {
		target.ReconciliationStatus = value.ReconciliationStatus
	}
	target.ClosingBalanceAmountUSD = value.ClosingBalanceAmountUSD
	target.walletBalances.Closing = value.walletBalances.Closing
	target.walletBalances.Difference = value.walletBalances.Difference
	target.ReconciliationDifferenceAmountUSD = value.ReconciliationDifferenceAmountUSD
	var err error
	target.NetDeltaQuota, err = addOrganizationInvoiceSignedQuota(target.NetDeltaQuota, value.NetDeltaQuota)
	return err
}
