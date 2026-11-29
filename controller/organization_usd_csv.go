package controller

import (
	"github.com/QuantumNous/new-api/common"
	"context"
	"encoding/csv"
	"strconv"
	"time"

	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/shopspring/decimal"
)

const organizationUSDLogCSVFormat = "billing-v3"

func writeOrganizationUSDLogCSV(ctx context.Context, writer *csv.Writer, logs []*model.Log, zone *time.Location, amounts service.BillingExportAmountFormatter) error {
	prices := model.BillingLogCustomerDiscounts(ctx, logs)
	if err := writer.Write([]string{"时间（北京时间）", "账号", "模型", "输入 Token", "输出 Token", "优惠金额", "日志记录金额", "金额单位", "原始计费额度"}); err != nil {
		return err
	}
	for i, log := range logs {
		discount := ""
		if price := prices[i]; price != nil && price.Discount > 0 {
			discount = amounts.Amount(price.Discount)
		}
		if err := writer.Write([]string{time.Unix(log.CreatedAt, 0).In(zone).Format(time.DateTime),
			common.BillingCSVText(model.OrganizationBillingUsername(log.Username, log.UserId)), common.BillingCSVText(log.ModelName),
			strconv.Itoa(log.PromptTokens), strconv.Itoa(log.CompletionTokens), discount, amounts.Amount(int64(log.Quota)),
			amounts.Currency, strconv.Itoa(log.Quota)}); err != nil {
			return err
		}
	}
	return nil
}

func writeOrganizationUSDDiscountCSV(writer *csv.Writer, data *model.OrganizationInvoiceDiscounts, accounts map[int]string, amount func(int64) string) {
	coverage := data.CustomerCoverage()
	total := []string{"优惠金额（账单 USD）", ""}
	if coverage.Discount > 0 {
		total[1] = amount(coverage.Discount)
		if coverage.Status() == "partial" {
			total = append(total, "计价说明", "优惠金额仅含可核对的消费")
		}
	}
	_ = writer.Write(total)
	_ = writer.Write([]string{""})
	_ = writer.Write([]string{"# 优惠明细"})
	_ = writer.Write([]string{"账号", "模型", "计价方式", "计价倍率", "基础费用（账单 USD）", "优惠金额（账单 USD）", "消费金额（账单 USD）"})
	labels := map[string]string{"organization": "组织约定价", "user": "个人约定价", "system": "基础计价"}
	for _, row := range data.Rows {
		discount := ""
		if row.Base > row.Charged {
			discount = amount(row.Base - row.Charged)
		}
		_ = writer.Write([]string{accounts[row.UserID], common.BillingCSVText(row.Model), labels[row.Source],
			decimal.NewFromInt(row.Ratio).Shift(-6).String(), amount(row.Base), discount, amount(row.Charged)})
	}
}
