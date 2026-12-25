package controller

import (
	"encoding/csv"
	"strconv"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/shopspring/decimal"
)

func writeOrganizationDiscountDisplayCSV(writer *csv.Writer, invoice *model.OrganizationInvoice, data *model.OrganizationInvoiceDiscounts, accounts map[int]string, amount func(int64) string, current, includeHistory bool) error {
	coverage := data.CustomerCoverage()
	discount, note := service.BillingDisplayDiscountTotalCSV(*coverage, amount)
	total := []string{"优惠金额（账单 USD）", discount}
	if includeHistory || (discount != "" && note != "") {
		total = append(total, "计价说明", note)
	}
	_ = writer.Write(total)
	if !includeHistory && coverage.Eligible > coverage.Verified {
		_ = writer.Write([]string{"优惠缺少凭据笔数", strconv.FormatInt(coverage.Eligible-coverage.Verified, 10)})
	}
	_ = writer.Write([]string{})
	section, source, ratio := "# 优惠明细", "计价方式", "计价倍率"
	if current {
		section, source, ratio = "# 计价详情", "计价来源", "约定倍率"
	}
	_ = writer.Write([]string{section})
	header := []string{"账号", "模型", source, ratio, "基础费用（账单 USD）", "优惠金额（账单 USD）", "消费金额（账单 USD）"}
	if includeHistory {
		header = append(header, "优惠金额（历史 CNY）", "消费金额（历史 CNY）", "历史换算说明")
	}
	_ = writer.Write(header)
	labels := map[string]string{"organization": "组织约定价", "user": "个人约定价", "system": "基础计价"}
	rows := data.Rows
	var rounding decimal.Decimal
	if current {
		var err error
		rows, err = invoice.PricingDetails()
		if err != nil {
			return err
		}
		labels["agent"] = "代理约定价"
		labels[""] = "计价待核对"
		rounding, err = decimal.NewFromString(amount(invoice.GrossTotalQuota))
		if err != nil {
			return err
		}
	}
	for _, row := range rows {
		charge := amount(row.Charged)
		record := []string{accounts[row.UserID], common.BillingCSVText(row.Model), labels[row.Source], "", "", "", charge}
		if row.Source != "" || !current {
			record[3] = decimal.NewFromInt(row.Ratio).Shift(-6).String()
			record[4] = amount(row.Base)
			record[5] = amount(max(0, row.Base-row.Charged))
		}
		if current {
			value, err := decimal.NewFromString(charge)
			if err != nil {
				return err
			}
			rounding = rounding.Sub(value)
		}
		if includeHistory {
			historicalDiscount, historicalCharge, historicalNote := "", "", "缺历史换算依据"
			if row.HistoricalRecords > 0 {
				historicalDiscount = decimal.Max(decimal.Zero, row.HistoricalBase.Sub(row.HistoricalCharged)).StringFixed(6)
				historicalCharge = row.HistoricalCharged.StringFixed(6)
				historicalNote = ""
				if row.HistoricalRecords < row.Records {
					historicalNote = "历史金额仅含可核对的消费"
				}
			}
			record = append(record, historicalDiscount, historicalCharge, historicalNote)
		}
		if err := writer.Write(record); err != nil {
			return err
		}
	}
	// The quotas already reconcile. Preserve each group's six-decimal amount
	// and show any conversion rounding separately from actual consumption.
	if !rounding.IsZero() {
		record := make([]string, len(header))
		record[2], record[6] = "舍入差额", rounding.StringFixed(6)
		return writer.Write(record)
	}
	return nil
}
