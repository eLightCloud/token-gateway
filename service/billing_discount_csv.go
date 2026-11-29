package service

import (
	"strconv"

	"github.com/QuantumNous/new-api/model"
)

const BillingDiscountCSVFormat = "discount-v1"
const BillingHistoricalConversionColumn = "历史换算状态"

func BillingHistoricalConversionStatus(hasSnapshot, applicable bool) string {
	switch {
	case hasSnapshot:
		return "已核实"
	case applicable:
		return "缺历史换算依据"
	default:
		return "不适用"
	}
}

func BillingDiscountCSVHeaders(procurement bool) []string {
	if procurement {
		return []string{"采购倍率", "采购折前费用（额度）", "采购优惠（额度）", "采购加价（额度）", "采购优惠状态"}
	}
	return []string{"计价来源", "生效倍率", "折前费用（额度）", "客户优惠（额度）", "客户加价（额度）", "客户优惠状态"}
}

func BillingDiscountCSVValues(kind, status string, price *model.BillingStatementPricing, procurement bool) []string {
	if status == "" {
		status = model.BillingDiscountRowStatus(kind, price)
	}
	state := map[string]string{"verified": "已核实", "missing": "缺历史计价凭据", "pending": "待结算", "not_applicable": "不适用"}[status]
	values := []string{"", "", "", "", state}
	source := ""
	if price != nil {
		values[0] = price.Ratio
		values[1] = strconv.FormatInt(price.Base, 10)
		values[2] = strconv.FormatInt(price.Discount, 10)
		values[3] = strconv.FormatInt(price.Markup, 10)
		source = map[string]string{"organization": "组织约定价", "user": "个人约定价", "system": "按基础费用计价", "agent": "代理约定价"}[price.Source]
	}
	if procurement {
		return values
	}
	return append([]string{source}, values...)
}

func BillingDiscountCoverageHeaders(procurement bool) []string {
	subject := "客户"
	if procurement {
		subject = "采购"
	}
	return []string{subject + "优惠（额度）", subject + "加价（额度）", subject + "优惠状态", subject + "优惠适用笔数", subject + "优惠可核实笔数"}
}

func BillingDiscountCoverageCSV(coverage model.BillingDiscountCoverage) []string {
	status := map[string]string{"complete": "完整", "partial": "部分可核实", "unavailable": "不可用", "not_applicable": "不适用"}[coverage.Status()]
	values := []string{"", "", status, "", strconv.FormatInt(coverage.Verified, 10)}
	if coverage.Verified > 0 {
		values[0] = strconv.FormatInt(coverage.Discount, 10)
		values[1] = strconv.FormatInt(coverage.Markup, 10)
	}
	if !coverage.UnknownScope {
		values[3] = strconv.FormatInt(coverage.Eligible, 10)
	}
	return values
}

var BillingUsageCSVHeaders = []string{"输入 Token", "输出 Token", "图片张数", "时长（秒）"}

func BillingUsageCSVValues(usage map[string]float64) []string {
	values := make([]string, len(BillingUsageCSVHeaders))
	for i, keys := range [][]string{{"input_tokens"}, {"output_tokens"}, {"image_count_used", "image_count_returned", "image_count"}, {"seconds", "duration_seconds", "video_seconds", "duration"}} {
		for _, key := range keys {
			if value, ok := usage[key]; ok {
				values[i] = strconv.FormatFloat(value, 'f', -1, 64)
				break
			}
		}
	}
	return values
}
