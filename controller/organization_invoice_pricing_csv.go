package controller

import (
	"encoding/csv"
	"strconv"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/shopspring/decimal"
)

func writeOrganizationDiscountDisplayCSV(writer *csv.Writer, data *model.OrganizationInvoiceDiscounts, accounts map[int]string, amount func(int64) string, current, includeHistory bool) {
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
	for _, row := range data.Rows {
		record := []string{accounts[row.UserID], common.BillingCSVText(row.Model), labels[row.Source],
			decimal.NewFromInt(row.Ratio).Shift(-6).String(), amount(row.Base), amount(max(0, row.Base-row.Charged)), amount(row.Charged)}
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
		_ = writer.Write(record)
	}
}
