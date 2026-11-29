package model

// Record the difference in the wallet equation using the confirmed period
// balances and verified movements. A gap does not establish its funding source.
func (bill *CustomerBill) recordWalletBalanceGap(opening, closing, inflow, outflow int64, usd func(int64) string) {
	expected, err := addOrganizationInvoiceSignedQuota(opening, inflow-outflow)
	if err != nil {
		bill.UnderReview = true
		return
	}
	if expected == closing {
		return
	}
	bill.UnderReview = true
	gap, err := addOrganizationInvoiceSignedQuota(closing, -expected)
	if err == nil {
		bill.WalletBalanceGap = usd(gap)
	}
}
