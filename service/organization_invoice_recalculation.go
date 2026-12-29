package service

import (
	"context"
	"errors"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
)

func RecalculateOrganizationInvoice(ctx context.Context, organizationId int, period model.OrganizationInvoicePeriod, token string) (*model.OrganizationInvoice, error) {
	if period.StartTimestamp > common.GetTimestamp() {
		return nil, errors.New("organization invoice period cannot start in the future")
	}
	days, err := model.OrganizationInvoiceDays(period)
	if err != nil {
		return nil, err
	}
	if err := model.RecalculateOrganizationInvoicePeriods(ctx, organizationId, days, token); err != nil {
		return nil, err
	}
	EnqueueOrganizationInvoiceBuild()
	return ReadOrganizationInvoice(ctx, organizationId, period, false, model.InvoiceOverview)
}
