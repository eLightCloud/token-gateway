package service

import (
	"errors"

	"github.com/QuantumNous/new-api/model"
)

func readOrganizationInvoiceDays(org model.Organization, period model.OrganizationInvoicePeriod, days []model.OrganizationInvoicePeriod, rows []model.OrganizationInvoicePeriodSummary, token string, view model.OrganizationInvoiceView) (*model.OrganizationInvoice, error) {
	coverage := &model.OrganizationInvoiceCoverage{Status: "none", CoveredIntervals: [][2]string{}, MissingIntervals: [][2]string{}}
	progress := organizationInvoiceProgress(rows, token)
	var failed *model.OrganizationInvoice
	var previous, unfinished bool
	var published []*model.OrganizationInvoice
	next := 0
	for _, date := range days {
		if next == len(rows) || rows[next].PeriodStart != date.StartTimestamp {
			coverage.RecordDay(date.StartDate, false)
			continue
		}
		row := rows[next]
		next++
		if row.Status == model.OrganizationInvoiceSummaryStatusFailed && failed == nil {
			failed = failedOrganizationInvoice(period, date, row)
		}
		day, err := model.PublishedOrganizationInvoiceDay(row, view)
		rows[next-1].Payload = nil
		rows[next-1].WalletPayload = nil
		if err != nil && failed == nil {
			row.FailureKind = model.OrganizationInvoiceFailureKindData
			failed = failedOrganizationInvoice(period, date, row)
		}
		if day == nil {
			coverage.RecordDay(date.StartDate, false)
			continue
		}
		coverage.RecordDay(date.StartDate, true)
		coverage.AsOf = day.SourceAsOf
		unfinished = unfinished || day.SourceAsOf < date.EndTimestamp || !row.Finalized || day.ExpenseCoverage.Status != "complete"
		previous = previous || row.Status != model.OrganizationInvoiceSummaryStatusReady
		published = append(published, day)
	}
	if next != len(rows) {
		return nil, errors.New("invalid invoice day boundary")
	}
	var result *model.OrganizationInvoice
	if len(published) > 0 {
		var err error
		result, err = model.CombineOrganizationInvoiceSummaries(period, published)
		if err != nil {
			return nil, err
		}
		coverage.Status = "complete"
		if unfinished || len(coverage.MissingIntervals) > 0 {
			coverage.Status = "partial"
		}
		result.PreviousPublication = previous
		if len(coverage.MissingIntervals) > 0 {
			result.CoveragePeriod = model.OrganizationInvoicePeriod{}
			for i := range result.Accounts {
				f := &result.Accounts[i].Financials
				f.OpeningBalanceAmountUSD, f.ClosingBalanceAmountUSD = "", ""
				f.ReconciliationDifferenceAmountUSD = nil
				if f.ReconciliationStatus != "unavailable" {
					f.ReconciliationStatus = "incomplete"
				}
			}
		}
		if failed != nil {
			result.FailureReason = failed.FailureReason
		}
		result.SetExportOrganization(org.Name)
	} else if failed != nil && !progress.Generating {
		result = failed
	} else {
		status := model.OrganizationInvoiceGenerationStatusUnavailable
		if progress.Generating {
			status = model.OrganizationInvoiceGenerationStatusGenerating
		}
		result = &model.OrganizationInvoice{Period: period, CalculationVersion: model.OrganizationInvoiceSummaryCalculationVersion, GenerationStatus: status, Currency: "USD", Accounts: []model.OrganizationInvoiceAccount{}, CategoryRows: []model.OrganizationInvoiceCategoryRow{}, ModelRows: []model.OrganizationInvoiceModelRow{}}
	}
	result.RecalculationToken = token
	result.ProgressVersion = progress.Version
	result.Coverage = coverage
	if progress.Build != nil {
		result.Build = progress.Build
	}
	return result, nil
}
