package service

import (
	"context"
	"errors"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
)

const organizationInvoiceSummaryReadTimeout = 5 * time.Second

type OrganizationInvoiceProgress struct {
	Generating bool                                `json:"generating"`
	Version    string                              `json:"version"`
	Build      *model.OrganizationInvoiceBuildInfo `json:"build,omitempty"`
}

func GetOrganizationInvoiceProgress(ctx context.Context, org int, period model.OrganizationInvoicePeriod) (*OrganizationInvoiceProgress, error) {
	days, err := model.OrganizationInvoiceDays(period)
	if err != nil {
		return nil, err
	}
	rows, token, err := model.ReadOrganizationInvoiceDays(ctx, org, period, days, model.InvoiceStatusOnly)
	if err != nil {
		return nil, err
	}
	return organizationInvoiceProgress(rows, token), nil
}

func organizationInvoiceProgress(rows []model.OrganizationInvoicePeriodSummary, token string) *OrganizationInvoiceProgress {
	result := &OrganizationInvoiceProgress{Version: token}
	if model.OrganizationInvoiceBuildPaused() {
		return result
	}
	for _, row := range rows {
		if row.Status != model.OrganizationInvoiceSummaryStatusBuilding {
			continue
		}
		date := time.Unix(row.PeriodStart, 0).In(common.BeijingBillingLocation)
		result.Generating = true
		result.Build = &model.OrganizationInvoiceBuildInfo{Status: model.OrganizationInvoiceGenerationStatusGenerating, Period: invoiceCalendarPeriod(date, date), Stage: row.Stage, Progress: model.OrganizationInvoiceBuildProgress(row)}
		break
	}
	return result
}

// The calendar and explicit POST own registration. GET and export only read
// published days, even when the requested dates have never been built.
func GetOrganizationInvoice(org int, period model.OrganizationInvoicePeriod, refresh bool) (*model.OrganizationInvoice, error) {
	return ReadOrganizationInvoice(context.Background(), org, period, refresh, model.InvoiceFull)
}

func ReadOrganizationInvoice(ctx context.Context, org int, period model.OrganizationInvoicePeriod, refresh bool, view model.OrganizationInvoiceView) (*model.OrganizationInvoice, error) {
	if refresh {
		return nil, errors.New("invoice refresh requires a version-checked POST to /invoice/recalculate; query without refresh to read cached results")
	}
	if period.StartTimestamp > common.GetTimestamp() {
		return nil, errors.New("organization invoice period cannot start in the future")
	}
	ctx, cancel := context.WithTimeout(ctx, organizationInvoiceSummaryReadTimeout)
	defer cancel()
	var organization model.Organization
	if err := model.DB.WithContext(ctx).Select("id", "name", "created_at").First(&organization, org).Error; err != nil {
		return nil, err
	}
	days, err := model.OrganizationInvoiceDays(period)
	if err != nil {
		return nil, err
	}
	rows, token, err := model.ReadOrganizationInvoiceDays(ctx, org, period, days, view)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 && period.EndTimestamp < organization.CreatedAt {
		first, err := model.OrganizationInvoiceFirstBillingAt(ctx, organization)
		if err != nil {
			return nil, err
		}
		if period.EndTimestamp < first {
			return &model.OrganizationInvoice{GenerationStatus: model.OrganizationInvoiceGenerationStatusOutOfScope, Period: period, Currency: "USD", Accounts: []model.OrganizationInvoiceAccount{}, CategoryRows: []model.OrganizationInvoiceCategoryRow{}, ModelRows: []model.OrganizationInvoiceModelRow{}}, nil
		}
	}
	return readOrganizationInvoiceDays(organization, period, days, rows, token, view)
}
