package model

import (
	"errors"
	"slices"
)

// PricingDetails reconciles published pricing groups with confirmed consumption.
// An empty source identifies the remainder for one account and model. Only its
// charge is known, so it must stay out of the verified discount totals.
func (invoice *OrganizationInvoice) PricingDetails() ([]OrganizationInvoiceDiscountRow, error) {
	type cell struct {
		userID int
		model  string
	}
	var rows []OrganizationInvoiceDiscountRow
	if invoice.Discounts != nil {
		// The publication already groups by account, model, source and ratio.
		rows = slices.Clone(invoice.Discounts.Rows)
	}
	verified := make(map[cell]int64)
	for _, row := range rows {
		key := cell{row.UserID, row.Model}
		quota := verified[key]
		if err := addOrganizationInvoiceQuota(&quota, row.Charged); err != nil {
			return nil, err
		}
		verified[key] = quota
	}

	var total int64
	for _, item := range invoice.ModelRows {
		for _, account := range item.AccountAmounts {
			if err := addOrganizationInvoiceQuota(&total, account.GrossQuota); err != nil {
				return nil, err
			}
			key := cell{account.UserId, item.ModelName}
			if verified[key] > account.GrossQuota {
				return nil, errors.New("organization invoice pricing exceeds confirmed consumption")
			}
			if remaining := account.GrossQuota - verified[key]; remaining > 0 {
				rows = append(rows, OrganizationInvoiceDiscountRow{
					UserID: account.UserId, Model: item.ModelName, Charged: remaining,
				})
			}
			delete(verified, key)
		}
	}
	if len(verified) != 0 || total != invoice.GrossTotalQuota {
		return nil, errors.New("organization invoice pricing does not reconcile with confirmed consumption")
	}
	sortOrganizationInvoiceDiscounts(rows)
	return rows, nil
}
