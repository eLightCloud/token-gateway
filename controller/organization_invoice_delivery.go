package controller

import (
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
	"github.com/shopspring/decimal"
)

var errBillingExportVersionChanged = errors.New("The report has changed. Refresh the results before exporting.")

func exportOrganizationInvoiceReview(c *gin.Context, org int, invoice *model.OrganizationInvoice) {
	details := prepareOrganizationInvoiceDelivery(invoice)
	version := c.Query("version")
	if invoice.Export == nil || version == "" || version != invoice.Export.Version {
		common.ApiErrorMsg(c, errBillingExportVersionChanged.Error())
		return
	}
	suffix := ""
	if invoice.Partial() {
		suffix = "-partial"
	}
	filename := fmt.Sprintf("organization-%d-invoice-review-%s-%s%s.csv", org, invoice.Period.StartDate, invoice.Period.EndDate, suffix)
	sendCompleteBillingCSV(c, filename, func(ctx context.Context, writer *csv.Writer) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		// The accepted publication was already decoded into this invoice.
		format := c.Query("format")
		if format == "legacy" {
			return writeOrganizationInvoiceCSV(writer, details, invoice, common.BillingCSVText)
		}
		if common.UsesCurrentBillingReportFormat(format) {
			format = invoice.Export.Format
		}
		return writeOrganizationInvoiceDeliveryFile(writer, details, invoice, nil, format)
	})
}

func prepareOrganizationInvoiceDelivery(invoice *model.OrganizationInvoice) *model.OrganizationInvoiceExportContext {
	if invoice.GenerationStatus != model.OrganizationInvoiceGenerationStatusReady || invoice.RecalculationToken == "" {
		return nil
	}
	details := invoice.ExportContext()
	model.SetOrganizationInvoiceDelivery(invoice, details)
	return details
}

func writeOrganizationInvoiceDeliveryFile(writer *csv.Writer, details *model.OrganizationInvoiceExportContext, invoice *model.OrganizationInvoice, archive *model.OrganizationInvoiceArchive, format string) error {
	scale, err := decimal.NewFromString(invoice.Export.QuotaPerUSD)
	if err != nil || !scale.IsPositive() {
		return fmt.Errorf("invalid organization invoice USD basis")
	}
	if format == common.BillingReportFormat {
		if err := common.WriteBillingReportMetadata(writer, "报表", "组织费用账单"); err != nil {
			return err
		}
	}
	if err := writeOrganizationInvoiceCSV(writer, details, invoice, common.BillingCSVText); err != nil {
		return err
	}
	amount := func(quota int64) string { return decimal.NewFromInt(quota).DivRound(scale, 10).StringFixed(6) }
	return writeOrganizationInvoiceDeliveryControls(writer, invoice, amount, archive, format)
}

func writeOrganizationInvoiceDeliveryControls(writer *csv.Writer, invoice *model.OrganizationInvoice, amount func(int64) string, archive *model.OrganizationInvoiceArchive, format string) error {
	unified := format == model.OrganizationInvoiceDiscountExportFormat
	current := format == common.BillingReportFormat
	display := current || format == model.OrganizationInvoiceHistoricalDisplayExportFormat
	legacyUSD := format == model.OrganizationInvoiceUSDDisplayExportFormat
	usdOnly := legacyUSD || (current && archive != nil)
	zone := common.BeijingBillingLocation
	formatTime := func(ts int64) string {
		if ts <= 0 {
			return ""
		}
		return time.Unix(ts, 0).In(zone).Format(time.DateTime)
	}
	count := strconv.FormatInt
	_ = writer.Write([]string{""})
	_ = writer.Write([]string{"# 费用概览"})
	if invoice.Partial() {
		_ = writer.Write([]string{"文件状态", "部分账单（未完整，非正式账单）", "时区", "北京时间", "生成时间", formatTime(common.GetTimestamp())})
	} else if archive == nil {
		_ = writer.Write([]string{"文件状态", "费用核对稿", "时区", "北京时间", "生成时间", formatTime(common.GetTimestamp())})
	} else {
		_ = writer.Write([]string{"文件状态", "正式账单", "时区", "北京时间", "出具时间", formatTime(archive.IssuedAt)})
		_ = writer.Write([]string{"交付编号", archive.Number, "替代交付编号", archive.Supersedes})
	}
	if invoice.CoveragePeriod.StartTimestamp > 0 {
		_ = writer.Write([]string{"实际覆盖起点", formatTime(invoice.CoveragePeriod.StartTimestamp), "实际覆盖终点（含）", formatTime(invoice.CoveragePeriod.EndTimestamp), "数据截至", formatTime(invoice.SourceAsOf)})
	}
	_ = writer.Write([]string{"余额观测时间", formatTime(invoice.Export.BalanceObservedAt), "文件版本", format, "账单版次", invoice.Export.Version})
	basis := []string{"账单 USD", "1 USD 对应额度", invoice.Export.QuotaPerUSD}
	if !usdOnly {
		basis = append(basis, "历史金额", "按原交易额度及汇率换算为 CNY")
	}
	_ = writer.Write(basis)
	expenseLabel := "本期已确认费用（账单 USD，沿用主表口径）"
	if display || usdOnly {
		expenseLabel = "消费金额（账单 USD）"
	}
	if invoice.Partial() {
		expenseLabel = "已覆盖消费小计（USD）"
	}
	_ = writer.Write([]string{expenseLabel, amount(invoice.GrossTotalQuota)})
	d := invoice.Discounts
	if d == nil {
		d = &model.OrganizationInvoiceDiscounts{Status: "unavailable", Reason: "incomplete_evidence", RawRows: invoice.ExpenseCoverage.TotalRows}
	}
	accounts := make(map[int]string, len(invoice.Accounts))
	for _, account := range invoice.Accounts {
		accounts[account.UserId] = common.BillingCSVText(model.OrganizationBillingUsername(account.Username, account.UserId))
	}
	if legacyUSD {
		writeOrganizationUSDDiscountCSV(writer, d, accounts, amount)
	} else if display {
		if err := writeOrganizationDiscountDisplayCSV(writer, invoice, d, accounts, amount, current, !usdOnly); err != nil {
			return err
		}
	} else {
		var rows, historicalRows int64
		var base, charged, savings, markup, roundedSavings, roundedMarkup decimal.Decimal
		for _, row := range d.Rows {
			saving, extra := max(0, row.Base-row.Charged), max(0, row.Charged-row.Base)
			rows += row.Records
			historicalRows += row.HistoricalRecords
			base = base.Add(decimal.NewFromInt(row.Base))
			charged = charged.Add(decimal.NewFromInt(row.Charged))
			savings = savings.Add(decimal.NewFromInt(saving))
			markup = markup.Add(decimal.NewFromInt(extra))
			usdSaving, _ := decimal.NewFromString(amount(saving))
			usdMarkup, _ := decimal.NewFromString(amount(extra))
			roundedSavings = roundedSavings.Add(usdSaving)
			roundedMarkup = roundedMarkup.Add(usdMarkup)
		}
		state := map[string]string{"complete": "完整", "partial": "部分可核实", "unavailable": "不可用"}[d.Status]
		if unified {
			coverage := d.CustomerCoverage()
			values := service.BillingDiscountCoverageCSV(*coverage)
			discount, surcharge := "", ""
			if rows > 0 {
				scale, _ := decimal.NewFromString(invoice.Export.QuotaPerUSD)
				discount, surcharge = savings.DivRound(scale, 6).StringFixed(6), markup.DivRound(scale, 6).StringFixed(6)
			}
			_ = writer.Write([]string{"客户优惠（账单 USD）", discount, "客户加价（账单 USD）", surcharge, "客户优惠状态", values[2], "客户优惠适用笔数", values[3], "客户优惠可核实笔数", values[4], "有历史换算依据笔数", count(historicalRows, 10)})
		} else {
			_ = writer.Write([]string{"优惠覆盖", state, "可核实笔数", count(rows, 10), "未覆盖的原始消费记录", count(max(0, d.RawRows-rows), 10), "有历史换算依据笔数", count(historicalRows, 10)})
		}
		reason := map[string]string{"source_read_failed": "证据读取失败", "source_unavailable": "当前日志源不提供该证据", "capacity": "证据超出可核对范围", "incomplete_evidence": "仅保留可核实证据"}[d.Reason]
		if reason != "" {
			_ = writer.Write([]string{"优惠覆盖说明", reason})
		}
		if rows > 0 || d.Status == "complete" {
			scale, _ := decimal.NewFromString(invoice.Export.QuotaPerUSD)
			usdSavings, usdMarkup := savings.DivRound(scale, 6), markup.DivRound(scale, 6)
			usdBase, usdCharge := base.DivRound(scale, 6), charged.DivRound(scale, 6)
			if unified {
				_ = writer.Write([]string{"同范围可核实折前费用（账单 USD）", usdBase.StringFixed(6), "可核实折后费用", usdCharge.StringFixed(6)})
			} else {
				_ = writer.Write([]string{"同范围可核实折前费用（账单 USD）", usdBase.StringFixed(6), "可核实优惠", usdSavings.StringFixed(6), "可核实加价", usdMarkup.StringFixed(6), "可核实折后费用", usdCharge.StringFixed(6)})
			}
			_ = writer.Write([]string{"明细逐行显示与汇总舍入差额（账单 USD）", "优惠", roundedSavings.Sub(usdSavings).StringFixed(6), "加价", roundedMarkup.Sub(usdMarkup).StringFixed(6), "控制式", usdCharge.Sub(usdBase.Sub(usdSavings).Add(usdMarkup)).StringFixed(6)})
		}
		_ = writer.Write([]string{""})
		_ = writer.Write([]string{"# 优惠明细"})
		header := []string{"账号", "模型", "实际计价", "实际倍率", "可核实笔数", "折前费用（账单 USD）", "优惠（账单 USD）", "加价（账单 USD）", "折后费用（账单 USD）", "有历史换算依据笔数", "折前费用（历史 CNY）", "优惠（历史 CNY）", "加价（历史 CNY）", "折后费用（历史 CNY）"}
		if unified {
			header[2], header[3], header[4] = "计价来源", "生效倍率", "客户优惠可核实笔数"
			header[6], header[7] = "客户优惠（账单 USD）", "客户加价（账单 USD）"
			header[11], header[12] = "客户优惠（历史 CNY）", "客户加价（历史 CNY）"
			header = append(header, "客户优惠状态")
		}
		_ = writer.Write(header)
		for _, row := range d.Rows {
			label := map[string]string{"organization": "组织约定价", "user": "个人约定价", "system": "按基础费用计价"}[row.Source]
			ratio := decimal.NewFromInt(row.Ratio).Shift(-6).String()
			history := []string{"", "", "", ""}
			if row.HistoricalRecords > 0 {
				diff := row.HistoricalBase.Sub(row.HistoricalCharged)
				history = []string{row.HistoricalBase.StringFixed(6), decimal.Max(decimal.Zero, diff).StringFixed(6), decimal.Max(decimal.Zero, diff.Neg()).StringFixed(6), row.HistoricalCharged.StringFixed(6)}
			}
			record := []string{accounts[row.UserID], common.BillingCSVText(row.Model), label, ratio, count(row.Records, 10),
				amount(row.Base), amount(max(0, row.Base-row.Charged)), amount(max(0, row.Charged-row.Base)), amount(row.Charged), count(row.HistoricalRecords, 10)}
			record = append(record, history...)
			if unified {
				record = append(record, "已核实")
			}
			_ = writer.Write(record)
		}
		_ = writer.Write([]string{""})
	}
	_ = writer.Write([]string{"# 退款与资金返还明细"})
	if !d.RefundsAvailable {
		_ = writer.Write([]string{"状态", "退款证据不完整，待核对"})
	}
	refundHeader := []string{"账号", "资金发生时间（北京时间）", "原单 Request ID", "类别", "金额（账单 USD）"}
	if !usdOnly {
		refundHeader = append(refundHeader, "金额（历史 CNY）")
	}
	_ = writer.Write(refundHeader)
	for _, row := range d.Refunds {
		kind := "资金返还，类别待核对"
		if row.Kind == "settled" {
			kind = "已关联结算后退款"
		}
		record := []string{accounts[row.UserID], formatTime(row.Date), common.BillingCSVText(row.RequestID), kind, amount(row.Quota)}
		if !usdOnly {
			historical := ""
			if value, err := decimal.NewFromString(row.HistoricalCNY); err == nil {
				historical = value.StringFixed(6)
			}
			record = append(record, historical)
		}
		_ = writer.Write(record)
	}
	if invoice.Period.StartDate != invoice.Period.EndDate {
		_ = writer.Write([]string{""})
		_ = writer.Write([]string{"# 日月资金归属差额", "可核实的资金已计入期间合计，仅作归属说明"})
		if !d.FundingBridgeAvailable {
			_ = writer.Write([]string{"状态", "归属明细待核对"})
		}
		_ = writer.Write([]string{"账号", "资金发生日（北京时间）", "来源编号", "资金类型", "净流入（账单 USD）", "原因"})
		for _, row := range d.FundingBridge {
			kind := map[string]string{"topup": "充值", "adjustment": "额度调整", "checkin": "签到", "redemption": "兑换", "subscription": "余额购买订阅"}[row.Kind]
			_ = writer.Write([]string{accounts[row.UserID], row.Date, common.BillingCSVText(row.Reference), kind, amount(row.Quota), "发生日账单账户范围不含该账号"})
		}
	}
	return nil
}
