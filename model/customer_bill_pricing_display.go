package model

// CustomerBillPricingDisplay carries verified settlement evidence for the
// transaction list. Base is in the same USD units as the expense amount.
type CustomerBillPricingDisplay struct {
	Base   string `json:"base"`
	Source string `json:"source,omitempty"`
	Ratio  string `json:"ratio"`
}
