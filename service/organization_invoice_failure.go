package service

import "github.com/QuantumNous/new-api/model"

// A stopped build is a queryable generation. Return its public reason and
// version for explicit recalculation, never the worker's raw database error.
func failedOrganizationInvoice(period, failedPeriod model.OrganizationInvoicePeriod, summary model.OrganizationInvoicePeriodSummary) *model.OrganizationInvoice {
	reason := summary.FailureKind
	if summary.StatsRetryRevision == summary.Revision && summary.StatsRetryBlocked {
		reason = summary.StatsRetryReason
	}
	return &model.OrganizationInvoice{
		GenerationStatus:   model.OrganizationInvoiceGenerationStatusFailed,
		FailureReason:      reason,
		Revision:           summary.Revision,
		CalculationVersion: summary.CalculationVersion,
		Period:             period,
		Currency:           "USD",
		Accounts:           []model.OrganizationInvoiceAccount{},
		CategoryRows:       []model.OrganizationInvoiceCategoryRow{},
		ModelRows:          []model.OrganizationInvoiceModelRow{},
		Build: &model.OrganizationInvoiceBuildInfo{
			Status: model.OrganizationInvoiceGenerationStatusFailed, Period: failedPeriod, Stage: summary.Stage,
		},
	}
}
