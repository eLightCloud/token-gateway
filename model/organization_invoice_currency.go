package model

import (
	"errors"

	"github.com/QuantumNous/new-api/common"
	"github.com/shopspring/decimal"
)

type organizationInvoiceWalletBalances struct {
	Opening    int64  `json:"opening"`
	Closing    int64  `json:"closing"`
	Difference *int64 `json:"difference,omitempty"`
}

func (invoice *OrganizationInvoice) quotaScaleForDisplay() (decimal.Decimal, error) {
	if invoice.presentationQuotaPerUSD != "" {
		return decimal.NewFromString(invoice.presentationQuotaPerUSD)
	}
	common.OptionMapRWMutex.RLock()
	scale := common.QuotaPerUnit
	common.OptionMapRWMutex.RUnlock()
	if ValidateBillingMoneySetting(scale) != nil {
		return decimal.Zero, errors.New("organization invoice quota unit is invalid")
	}
	return decimal.NewFromFloat(scale), nil
}

func (invoice *OrganizationInvoice) applyConsumptionUSD(scale decimal.Decimal) {
	amount := func(quota int64) string { return decimal.NewFromInt(quota).DivRound(scale, 10).StringFixed(10) }
	invoice.GrossTotalAmountUSD = amount(invoice.GrossTotalQuota)
	for i := range invoice.Accounts {
		account := &invoice.Accounts[i]
		account.GrossAmountUSD = amount(account.GrossQuota)
	}
	for i := range invoice.CategoryRows {
		row := &invoice.CategoryRows[i]
		row.GrossAmountUSD = amount(row.GrossQuota)
		for j := range row.AccountAmounts {
			cell := &row.AccountAmounts[j]
			cell.GrossAmountUSD = amount(cell.GrossQuota)
		}
	}
	for i := range invoice.ModelRows {
		row := &invoice.ModelRows[i]
		row.GrossAmountUSD = amount(row.GrossQuota)
		for j := range row.AccountAmounts {
			cell := &row.AccountAmounts[j]
			cell.GrossAmountUSD = amount(cell.GrossQuota)
		}
	}
}

func (f *OrganizationInvoiceAccountFinancials) applyWalletUSD(userID int, scale decimal.Decimal) error {
	flow, balances := f.Flow, f.walletBalances
	if flow == nil || balances == nil {
		// Legacy publications contain only display strings. Keep the
		// consumption and archived files usable, and wait for an explicit
		// recalculation before delivering historical wallet amounts.
		*f = OrganizationInvoiceAccountFinancials{ReconciliationStatus: "unavailable", CalculationVersion: OrganizationInvoiceSummaryCalculationVersion}
		return nil
	}
	inflow, err := sumOrganizationInvoiceFinancialQuotas(userID, flow.Payment, flow.Increase, flow.OtherInflow)
	if err != nil {
		return err
	}
	deduction, err := sumOrganizationInvoiceFinancialQuotas(userID, flow.Consume, flow.Decrease, flow.OtherDeduction)
	if err != nil {
		return err
	}
	amount := func(quota int64) string { return decimal.NewFromInt(quota).DivRound(scale, 10).StringFixed(10) }
	if f.OpeningBalanceAmountUSD != "" {
		f.OpeningBalanceAmountUSD = amount(balances.Opening)
	}
	if f.ClosingBalanceAmountUSD != "" {
		f.ClosingBalanceAmountUSD = amount(balances.Closing)
	}
	f.WalletRefundAmountUSD = amount(flow.Refund)
	f.PaymentTopUpAmountUSD = amount(flow.Payment)
	f.AdminIncreaseAmountUSD = amount(flow.Increase)
	f.OtherIdentifiedInflowAmountUSD = amount(flow.OtherInflow)
	f.TotalInflowAmountUSD = amount(inflow)
	f.AIWalletDeductionAmountUSD = amount(flow.Consume)
	f.AdminDecreaseAmountUSD = amount(flow.Decrease)
	f.OtherDeductionAmountUSD = amount(flow.OtherDeduction)
	f.TotalDeductionAmountUSD = amount(deduction)
	if balances.Difference != nil {
		formatted := amount(*balances.Difference)
		f.ReconciliationDifferenceAmountUSD = &formatted
	}
	f.CurrentBalanceAmountUSD = ""
	return nil
}
