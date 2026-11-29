package service

import (
	"context"
	"time"

	"github.com/QuantumNous/new-api/model"
)

// Wallet carry dependencies keep advancing in the background. A requested
// expense snapshot is usable even when an older wallet month needs repair.
func readReadyOrganizationInvoicePeriods(org int, period model.OrganizationInvoicePeriod, periods []model.OrganizationInvoicePeriod, now int64, scheduled bool) (*model.OrganizationInvoice, bool, error) {
	invoices := make([]*model.OrganizationInvoice, 0, len(periods))
	var previewBuild *model.OrganizationInvoiceBuildInfo
	for _, p := range periods {
		summary, err := model.LookupOrganizationInvoiceSummary(org, p, true)
		if err != nil {
			return nil, false, err
		}
		if summary == nil {
			return nil, false, nil
		}
		preview := scheduled && p.StartTimestamp == model.BillingCalendarDay(time.Unix(now, 0)).Unix() && len(summary.Payload) > 0
		if !preview && (summary.Status != model.OrganizationInvoiceSummaryStatusReady || (!summary.Finalized && now > summary.PeriodEnd)) {
			return nil, false, nil
		}
		var invoice *model.OrganizationInvoice
		if preview && summary.Status != model.OrganizationInvoiceSummaryStatusReady {
			if previewBuild == nil && summary.Status == model.OrganizationInvoiceSummaryStatusBuilding {
				previewBuild = &model.OrganizationInvoiceBuildInfo{
					Status:   model.OrganizationInvoiceGenerationStatusGenerating,
					Period:   p,
					Stage:    summary.Stage,
					Progress: model.OrganizationInvoiceBuildProgress(*summary),
				}
			}
			summary.Status = model.OrganizationInvoiceSummaryStatusReady
			invoice, _ = model.DecodeOrganizationInvoiceSummary(*summary)
		} else {
			invoice, err = readOrganizationInvoicePublication(*summary)
		}
		if err != nil {
			return nil, false, err
		}
		if invoice == nil {
			return nil, false, nil
		}
		invoices = append(invoices, invoice)
	}
	invoice, err := model.CombineOrganizationInvoiceSummaries(period, invoices)
	if err != nil {
		return nil, false, err
	}
	invoice.Build = previewBuild
	ctx, cancel := context.WithTimeout(context.Background(), organizationInvoiceSummaryReadTimeout)
	defer cancel()
	if err := model.RefreshOrganizationInvoiceCurrentBalances(ctx, invoice); err != nil {
		invoice.WalletWarning = "current balance unavailable: " + err.Error()
		for i := range invoice.Accounts {
			invoice.Accounts[i].Financials.CurrentBalanceAmountUSD = ""
		}
	}
	return invoice, true, nil
}

// Normal queries repair invalid cache publications under a revision guard.
// A nil result with no error tells the caller to register normal build work.
func readOrganizationInvoicePublication(summary model.OrganizationInvoicePeriodSummary) (*model.OrganizationInvoice, error) {
	invoice, err := model.DecodeOrganizationInvoiceSummary(summary)
	if err != nil {
		return nil, model.InvalidateUnreadableOrganizationInvoiceSummary(summary)
	}
	return invoice, nil
}
