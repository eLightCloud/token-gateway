package model

import (
	"context"
	"errors"
	"math"

	"github.com/QuantumNous/new-api/common"
	"github.com/shopspring/decimal"
)

type CustomerBillDirectoryAmounts struct {
	Opening               string `json:"opening,omitempty"`
	Consumption           string `json:"consumption"`
	Closing               string `json:"closing,omitempty"`
	ReconciliationPending bool   `json:"reconciliation_pending,omitempty"`
}

// LoadAmounts reads the same confirmed amounts as the detail reports, only for
// subjects on the requested directory page.
func (directory *CustomerBillDirectory) LoadAmounts(ctx context.Context, from, until, asOf int64) error {
	period := BillingStatementFilter{View: BillingStatementPlatform, From: from, Until: until, AsOf: asOf}
	if ValidateBillingStatementFilter(period) != nil || asOf > common.GetTimestamp() {
		return ErrResellerInvalid
	}
	usd, err := customerBillUSDFormatter()
	if err != nil {
		return err
	}
	for i := range directory.Items {
		item := &directory.Items[i]
		filter := period
		var amounts CustomerBillDirectoryAmounts
		var err error
		if item.Kind == "agent" {
			filter.Agent = item.ID
			var statement *BillingStatement
			statement, err = readPlatformAgentStatement(ctx, filter, 0, false)
			if err == nil {
				amounts.Consumption = usd(statement.Totals.Confirmed)
			}
		} else {
			filter.Customer = item.ID
			var bill *CustomerBill
			bill, err = readCustomerBill(ctx, filter, false)
			if err == nil {
				amounts = CustomerBillDirectoryAmounts{Opening: bill.Opening, Consumption: bill.Consumption, Closing: bill.Closing,
					ReconciliationPending: bill.ReconciliationPending}
			}
		}
		if IsBillingStatementForbidden(err) || errors.Is(err, ErrBillingReadLimit) {
			continue
		}
		if err != nil {
			return err
		}
		item.Amounts = &amounts
	}
	return nil
}

func customerBillUSDFormatter() (func(int64) string, error) {
	value := common.QuotaPerUnit
	if value <= 0 || math.IsNaN(value) || math.IsInf(value, 0) {
		return nil, errors.New("invalid USD quota conversion")
	}
	unit := decimal.NewFromFloat(value)
	return func(quota int64) string { return decimal.NewFromInt(quota).DivRound(unit, 8).String() }, nil
}
