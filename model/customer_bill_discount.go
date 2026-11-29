package model

import (
	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/types"
	"github.com/shopspring/decimal"
)

func customerBillAppliedDiscount(price *BillingStatementPricing) bool {
	if price == nil {
		return false
	}
	ratio, err := decimal.NewFromString(price.Ratio)
	return err == nil && ratio.IsPositive() && ratio.LessThan(decimal.NewFromInt(1))
}

// Customer bills count applied discounts and incomplete evidence of a possible
// discount. Ordinary model charges do not reduce discount coverage.
func observeCustomerBillDiscount(coverage *BillingDiscountCoverage, price *BillingStatementPricing, charged int64, claimed bool) {
	if customerBillAppliedDiscount(price) || (price == nil && claimed) {
		coverage.Observe(price, charged)
	}
}

func customerBillReceiptClaimsDiscount(fact types.PersonalBillingFact) bool {
	if fact.CustomerRatio != 0 {
		return fact.CustomerRatio > 0 && fact.CustomerRatio < ResellerRatioScale
	}
	return fact.PricingSource == "user" || fact.PricingSource == "organization"
}

func customerBillLogClaimsDiscount(log Log) bool {
	var metadata struct {
		Ratio  *decimal.Decimal `json:"personal_ratio"`
		Source string           `json:"pricing_source"`
	}
	if common.UnmarshalJsonStr(log.Other, &metadata) != nil {
		return false
	}
	if metadata.Ratio != nil {
		return metadata.Ratio.IsPositive() && metadata.Ratio.LessThan(decimal.NewFromInt(1))
	}
	return metadata.Source == "user" || metadata.Source == "organization"
}
