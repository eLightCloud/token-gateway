package service

import (
	"strconv"
	"strings"

	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/shopspring/decimal"
)

const BillingDisplayCSVFormat = "billing-v2"

// NewBillingDisplayAmountFormatter uses the unit shown by the bill, including quota mode.
func NewBillingDisplayAmountFormatter() (BillingExportAmountFormatter, error) {
	display := operation_setting.GetQuotaDisplayType()
	if display == operation_setting.QuotaDisplayTypeTokens {
		return BillingExportAmountFormatter{
			Currency: "计费额度", rate: decimal.NewFromInt(1), quotaPerUnit: decimal.NewFromInt(1),
		}, nil
	}
	amounts, err := NewBillingExportAmountFormatter(8)
	if display == operation_setting.QuotaDisplayTypeCustom && err == nil {
		amounts.Currency = strings.TrimSuffix(strings.TrimPrefix(amounts.Currency, "CUSTOM("), ")")
	}
	return amounts, err
}

func BillingDisplayDiscountCSV(price *model.BillingStatementPricing, kind, status string, amount func(int64) string) (discount, note string) {
	if price != nil {
		return amount(price.Discount), ""
	}
	if status == "" {
		status = model.BillingDiscountRowStatus(kind, nil)
	}
	if status == "missing" {
		return "", "历史优惠无法核对"
	}
	return "", ""
}

func BillingDisplayDiscountTotalCSV(coverage model.BillingDiscountCoverage, amount func(int64) string) (discount, note string) {
	switch coverage.Status() {
	case "complete", "not_applicable":
		return amount(coverage.Discount), ""
	case "partial":
		return amount(coverage.Discount), "优惠金额仅含可核对的消费"
	default:
		return "", "历史优惠无法核对"
	}
}

// The default CSV adds the quantities also shown by the statement UI. The
// original four columns remain the contract of the legacy export.
var BillingDisplayUsageCSVHeaders = append(BillingUsageCSVHeaders, "用量单位数", "数量", "已用 Token")

func BillingDisplayUsageCSVValues(usage map[string]float64) []string {
	values := BillingUsageCSVValues(usage)
	for _, key := range []string{"units", "count", "tokens"} {
		text := ""
		if value, ok := usage[key]; ok {
			text = strconv.FormatFloat(value, 'f', -1, 64)
		}
		values = append(values, text)
	}
	return values
}
