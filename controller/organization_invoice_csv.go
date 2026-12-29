package controller

import (
	"encoding/csv"
	"fmt"
	"github.com/QuantumNous/new-api/common"
	"strconv"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/model"
	"github.com/shopspring/decimal"
)

func invoiceCSVAmount(value string) (string, error) {
	amount, err := decimal.NewFromString(value)
	if err != nil {
		return "", fmt.Errorf("invalid organization invoice amount %q: %w", value, err)
	}
	return amount.StringFixed(6), nil
}

type organizationInvoiceCSVAmountFormatter struct {
	err error
}

func (f *organizationInvoiceCSVAmountFormatter) optionalAmount(value string) string {
	if value == "" {
		return "—"
	}
	return f.amount(value)
}

func (f *organizationInvoiceCSVAmountFormatter) amount(value string) string {
	if f.err != nil {
		return ""
	}
	formatted, err := invoiceCSVAmount(value)
	if err != nil {
		f.err = err
		return ""
	}
	return formatted
}

func writeOrganizationInvoiceCSV(
	writer *csv.Writer,
	exportContext *model.OrganizationInvoiceExportContext,
	invoice *model.OrganizationInvoice,
	protect ...func(string) string,
) error {
	escape := func(s string) string { return s }
	if len(protect) > 0 {
		escape = protect[0]
	}
	amountFormatter := organizationInvoiceCSVAmountFormatter{}
	totalLabel := "消费合计"
	if invoice.Partial() {
		totalLabel = "已覆盖消费小计"
		_ = writer.Write([]string{"账单状态", "部分账单（未完整，非正式账单）"})
		for _, dates := range invoice.Coverage.CoveredIntervals {
			_ = writer.Write([]string{"已覆盖", dates[0], dates[1]})
		}
		for _, dates := range invoice.Coverage.MissingIntervals {
			_ = writer.Write([]string{"未覆盖", dates[0], dates[1]})
		}
		_ = writer.Write([]string{"数据截至（北京时间）", time.Unix(invoice.Coverage.AsOf, 0).In(common.BeijingBillingLocation).Format(time.DateTime)})
		_ = writer.Write([]string{totalLabel + "（USD）", amountFormatter.amount(invoice.GrossTotalAmountUSD)})
	}
	if invoice.PendingSettlementCount > 0 {
		_ = writer.Write([]string{"已确认费用但尚未扣款（笔）", strconv.FormatInt(invoice.PendingSettlementCount, 10)})
	}
	_ = writer.Write([]string{"组织名称", escape(exportContext.OrganizationName)})
	_ = writer.Write([]string{"账期", invoice.Period.StartDate + " ~ " + invoice.Period.EndDate})
	_ = writer.Write([]string{"币种", invoice.Currency})
	if err := writeOrganizationInvoiceCSVHeaderNotes(writer, invoice); err != nil {
		return err
	}
	_ = writer.Write([]string{})

	categoryDisplayNameHeader := []string{"真实姓名"}
	categoryHeader := []string{"模型类别"}
	for _, account := range invoice.Accounts {
		categoryDisplayNameHeader = append(
			categoryDisplayNameHeader,
			escape(strings.TrimSpace(exportContext.AccountDisplayNames[account.UserId])),
		)
		categoryHeader = append(categoryHeader, escape(model.OrganizationBillingUsername(account.Username, account.UserId)))
	}
	categoryDisplayNameHeader = append(categoryDisplayNameHeader, "")
	categoryHeader = append(categoryHeader, totalLabel)
	_ = writer.Write([]string{"# 模型分类消费汇总"})
	_ = writer.Write(categoryDisplayNameHeader)
	_ = writer.Write(categoryHeader)
	for _, row := range invoice.CategoryRows {
		record := []string{escape(row.CategoryName)}
		for _, amount := range row.AccountAmounts {
			record = append(record, amountFormatter.amount(amount.GrossAmountUSD))
		}
		record = append(record, amountFormatter.amount(row.GrossAmountUSD))
		_ = writer.Write(record)
	}
	summaryLabel := "合计"
	if invoice.Partial() {
		summaryLabel = totalLabel
	}
	categoryTotal := []string{summaryLabel}
	for _, account := range invoice.Accounts {
		categoryTotal = append(categoryTotal, amountFormatter.amount(account.GrossAmountUSD))
	}
	categoryTotal = append(categoryTotal, amountFormatter.amount(invoice.GrossTotalAmountUSD))
	_ = writer.Write(categoryTotal)
	previousBalanceAmounts := []string{"用户上期余额"}
	periodRechargeAmounts := []string{"用户当期流入金额"}
	consumptionAmounts := []string{"用户当期消费金额"}
	closingBalances := []string{"用户期末余额"}
	for _, account := range invoice.Accounts {
		previousBalanceAmounts = append(
			previousBalanceAmounts,
			amountFormatter.optionalAmount(account.Financials.OpeningBalanceAmountUSD),
		)
		periodRechargeAmounts = append(
			periodRechargeAmounts,
			amountFormatter.optionalAmount(account.Financials.TotalInflowAmountUSD),
		)
		consumptionAmounts = append(
			consumptionAmounts,
			amountFormatter.amount(account.GrossAmountUSD),
		)
		closingBalances = append(
			closingBalances,
			amountFormatter.optionalAmount(account.Financials.ClosingBalanceAmountUSD),
		)
	}
	previousBalanceAmounts = append(previousBalanceAmounts, "")
	periodRechargeAmounts = append(periodRechargeAmounts, "")
	consumptionAmounts = append(consumptionAmounts, "")
	closingBalances = append(closingBalances, "")
	_ = writer.Write(previousBalanceAmounts)
	_ = writer.Write(periodRechargeAmounts)
	_ = writer.Write(consumptionAmounts)
	_ = writer.Write(closingBalances)
	if err := writeOrganizationInvoiceCSVRefunds(writer, invoice, &amountFormatter); err != nil {
		return err
	}
	_ = writer.Write([]string{})

	modelDisplayNameHeader := []string{"真实姓名"}
	modelHeader := []string{"模型"}
	for _, account := range invoice.Accounts {
		modelDisplayNameHeader = append(
			modelDisplayNameHeader,
			escape(strings.TrimSpace(exportContext.AccountDisplayNames[account.UserId])),
		)
		modelHeader = append(modelHeader, escape(model.OrganizationBillingUsername(account.Username, account.UserId)))
	}
	modelDisplayNameHeader = append(modelDisplayNameHeader, "", "")
	modelHeader = append(modelHeader, summaryLabel, "占比")
	_ = writer.Write([]string{"# AI 模型消费汇总"})
	_ = writer.Write(modelDisplayNameHeader)
	_ = writer.Write(modelHeader)
	for _, row := range invoice.ModelRows {
		record := []string{escape(row.ModelName)}
		for _, amount := range row.AccountAmounts {
			record = append(record, amountFormatter.amount(amount.GrossAmountUSD))
		}
		record = append(
			record,
			amountFormatter.amount(row.GrossAmountUSD),
			row.SharePercent+"%",
		)
		_ = writer.Write(record)
	}
	modelTotal := []string{summaryLabel}
	for _, account := range invoice.Accounts {
		modelTotal = append(modelTotal, amountFormatter.amount(account.GrossAmountUSD))
	}
	modelTotal = append(
		modelTotal,
		amountFormatter.amount(invoice.GrossTotalAmountUSD),
		"100.0%",
	)
	_ = writer.Write(modelTotal)
	if err := writeOrganizationInvoiceReconciliationCSV(writer, invoice, escape); err != nil {
		return err
	}
	return amountFormatter.err
}
