package controller

import (
	"context"
	"encoding/csv"
	"strconv"
	"time"

	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/shopspring/decimal"
)

func writeOrganizationDisplayBillingCSV(ctx context.Context, w *csv.Writer, logs []*model.Log, zone *time.Location, amounts service.BillingExportAmountFormatter) error {
	prices := model.BillingLogCustomerDiscounts(ctx, logs)
	_ = w.Write([]string{"时间（北京时间）", "账号", "模型", "输入 Token", "输出 Token", "优惠金额", "日志记录金额", "金额单位", "计价说明",
		"历史人民币金额", "历史换算说明", "原始计费额度"})
	for i, log := range logs {
		discount, note := service.BillingDisplayDiscountCSV(prices[i], "", model.BillingLogDiscountStatus(*log, prices[i]), amounts.Amount)
		_, _, historical := historicalOrganizationBillRow(log, amounts)
		historicalNote := ""
		if historical == "" {
			historicalNote = "缺历史换算依据"
		}
		_ = w.Write([]string{time.Unix(log.CreatedAt, 0).In(zone).Format(time.DateTime), service.BillingCSVText(model.OrganizationBillingUsername(log.Username, log.UserId)),
			service.BillingCSVText(log.ModelName), strconv.Itoa(log.PromptTokens), strconv.Itoa(log.CompletionTokens), discount, amounts.Amount(int64(log.Quota)),
			amounts.Currency, note, historical, historicalNote, strconv.Itoa(log.Quota)})
	}
	return w.Error()
}

func writeBillingDisplayDailyCSV(w *csv.Writer, report *model.BillingDailyPilotReport, from, until int64) error {
	amounts, err := service.NewBillingDisplayAmountFormatter()
	if err != nil {
		return err
	}
	amount, num := amounts.Amount, strconv.FormatInt
	zone := model.BillingDailyPilotZone
	date := func(ts int64) string { return time.Unix(ts, 0).In(zone).Format(time.DateOnly) }
	cutoff := ""
	if report.AsOf > 0 {
		cutoff = time.Unix(report.AsOf, 0).In(zone).Format(time.DateTime)
	}
	_ = w.Write([]string{"日期（北京时间）", "客户 ID", "代理 ID", "模型", "渠道 ID", "消费金额", "优惠金额", "退款金额", "净消费金额", "账务笔数",
		"金额单位", "计价说明", "统计范围", "账期开始", "账期结束", "数据截至（北京时间）", "数据版本"})
	write := func(day string, row model.BillingDailyPilotCell) {
		coverage := model.BillingDiscountCoverage{Discount: row.Discount, Eligible: row.EligiblePricing, Verified: row.VerifiedPricing}
		discount, note := service.BillingDisplayDiscountTotalCSV(coverage, amount)
		customer, agent, channel := "", "", ""
		if row.DayStart != 0 {
			customer, agent, channel = strconv.Itoa(row.CustomerID), strconv.Itoa(row.AgentID), strconv.Itoa(row.ChannelID)
		}
		_ = w.Write([]string{day, customer, agent, service.BillingCSVText(row.Model), channel, amount(row.Confirmed),
			discount, amount(row.Refund), amount(row.Confirmed - row.Refund), num(row.Records, 10), amounts.Currency, note,
			"已核实代理客户账务事件", date(from), date(until - 1), cutoff, report.Version})
	}
	write("合计", report.Total)
	for _, row := range report.Items {
		write(date(row.DayStart), row)
	}
	return w.Error()
}

func writeOrganizationDiscountDisplayCSV(w *csv.Writer, data *model.OrganizationInvoiceDiscounts, accounts map[int]string, amount func(int64) string) {
	discount, note := service.BillingDisplayDiscountTotalCSV(*data.CustomerCoverage(), amount)
	_ = w.Write([]string{"优惠金额（账单 USD）", discount, "计价说明", note})
	_ = w.Write([]string{""})
	_ = w.Write([]string{"# 优惠明细"})
	_ = w.Write([]string{"账号", "模型", "计价方式", "计价倍率", "基础费用（账单 USD）", "优惠金额（账单 USD）", "消费金额（账单 USD）",
		"优惠金额（历史 CNY）", "消费金额（历史 CNY）", "历史换算说明"})
	for _, row := range data.Rows {
		label := map[string]string{"organization": "组织约定价", "user": "个人约定价", "system": "基础计价"}[row.Source]
		history := []string{"", "", "缺历史换算依据"}
		if row.HistoricalRecords > 0 {
			history = []string{decimal.Max(decimal.Zero, row.HistoricalBase.Sub(row.HistoricalCharged)).StringFixed(6), row.HistoricalCharged.StringFixed(6), ""}
			if row.HistoricalRecords < row.Records {
				history[2] = "历史金额仅含可核对的消费"
			}
		}
		_ = w.Write(append([]string{accounts[row.UserID], service.BillingCSVText(row.Model), label,
			decimal.NewFromInt(row.Ratio).Shift(-6).String(), amount(row.Base), amount(max(0, row.Base-row.Charged)), amount(row.Charged)}, history...))
	}
}

func writeOrganizationUsageDisplaySections(w *csv.Writer, data organizationBillingExportData, showChannels bool) {
	raw := strconv.FormatInt
	count := strconv.Itoa
	summary := data.Summary
	_ = w.Write([]string{"# 用量汇总"})
	_ = w.Write([]string{"指标", "数值"})
	_ = w.Write([]string{"计费额度", raw(summary.TotalQuota, 10)})
	_ = w.Write([]string{"请求数", count(summary.RequestCount)})
	_ = w.Write([]string{"输入 Token", count(summary.PromptTokens)})
	_ = w.Write([]string{"输出 Token", count(summary.CompletionTokens)})
	_ = w.Write([]string{"活跃成员数", count(summary.ActiveMemberCount)})
	_ = w.Write([]string{"", ""})

	metrics := []string{"计费额度", "请求数", "输入 Token", "输出 Token", "总 Token"}
	writeDimension := func(title string, names []string, dimensions []model.OrganizationBillingDimension, labels func(model.OrganizationBillingDimension) []string) {
		_ = w.Write([]string{title})
		_ = w.Write(append(append(names, metrics...), "计费额度占比（%）"))
		for _, row := range dimensions {
			share := ""
			if summary.TotalQuota > 0 {
				share = strconv.FormatFloat(float64(row.TotalQuota)*100/float64(summary.TotalQuota), 'f', 2, 64)
			}
			_ = w.Write(append(labels(row), raw(row.TotalQuota, 10), count(row.RequestCount), count(row.PromptTokens), count(row.CompletionTokens), count(row.PromptTokens+row.CompletionTokens), share))
		}
		_ = w.Write([]string{""})
	}
	writeDimension("# 成员用量", []string{"用户名", "显示名"}, data.Members, func(row model.OrganizationBillingDimension) []string {
		return []string{service.BillingCSVText(model.OrganizationBillingUsername(row.Username, row.UserId)),
			service.BillingCSVText(model.MaskOrganizationBillingName(row.DisplayName))}
	})
	writeDimension("# 模型用量", []string{"模型", "当前计价规则"}, data.Models, func(row model.OrganizationBillingDimension) []string {
		return []string{service.BillingCSVText(row.ModelName), service.BillingCSVText(organizationModelPricingLabel(row.Pricing))}
	})
	if showChannels {
		writeDimension("# 渠道用量", []string{"渠道"}, data.Channels, func(row model.OrganizationBillingDimension) []string {
			return []string{service.BillingCSVText(row.ChannelName)}
		})
	}

	_ = w.Write([]string{"# 用量趋势"})
	_ = w.Write(append([]string{"日期（北京时间）"}, metrics...))
	for _, row := range data.Trend {
		_ = w.Write([]string{row.Period, raw(row.TotalQuota, 10), count(row.RequestCount), count(row.PromptTokens), count(row.CompletionTokens), count(row.PromptTokens + row.CompletionTokens)})
	}
	_ = w.Write([]string{""})
}

func writePlatformBillDisplaySummary(w *csv.Writer, filters model.TokenBillFilters, total *model.TokenBillSummary, amounts service.BillingExportAmountFormatter, zone *time.Location) error {
	netHeader := "平台记录消费金额"
	if filters.Perspective == model.TokenBillPerspectiveCustomer {
		netHeader = "已记录净消费金额"
	}
	stamp := func(value int64) string { return time.Unix(value, 0).In(zone).Format(time.DateTime) }
	historical, historyNote := "", ""
	history := total.HistoricalAmounts
	if history.Recorded > 0 || total.RecordCount == 0 {
		historical = history.Net.String()
	}
	if history.Missing > 0 {
		historyNote = "缺历史换算依据的记录数：" + strconv.FormatInt(history.Missing, 10)
	}
	num := func(value int64) string { return strconv.FormatInt(value, 10) }
	headers := []string{netHeader, "金额单位", "已记录历史人民币金额", "历史换算说明", "记录数",
		"输入 Token", "输出 Token", "总 Token", "账期开始（北京时间）", "账期结束（北京时间）"}
	record := []string{amounts.Amount(total.NetQuota), amounts.Currency, historical, historyNote, num(total.RecordCount),
		num(total.PromptTokens), num(total.CompletionTokens), num(total.PromptTokens + total.CompletionTokens), stamp(filters.StartTimestamp), stamp(filters.EndTimestamp - 1)}
	if total.CustomerDiscount != nil {
		discount, note := service.BillingDisplayDiscountTotalCSV(*total.CustomerDiscount, amounts.Amount)
		headers = append(headers, "消费金额", "优惠金额", "退款金额", "计价说明")
		record = append(record, amounts.Amount(total.ConsumeQuota), discount, amounts.Amount(-total.RefundQuota), note)
	}
	if err := w.Write(headers); err != nil {
		return err
	}
	return w.Write(record)
}

func writePlatformBillDisplayGroups(ctx context.Context, w *csv.Writer, filters model.TokenBillFilters, dimension string, amounts service.BillingExportAmountFormatter) error {
	customer := filters.Perspective == model.TokenBillPerspectiveCustomer
	netHeader := "平台记录消费金额"
	if customer {
		netHeader = "已记录净消费金额"
	}
	headers := []string{"分组", "账号", "渠道", "模型", "API 地址", netHeader, "金额单位", "记录数", "输入 Token", "输出 Token", "总 Token"}
	if customer {
		headers = append(headers, "优惠金额", "计价说明")
	}
	if err := w.Write(headers); err != nil {
		return err
	}
	const size = 100
	for page := 1; ; page++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		grouped, err := service.GetTokenBillGroups(filters, dimension, page, size)
		if err != nil {
			return err
		}
		if grouped.Total > 100000 {
			return model.ErrBillingReadLimit
		}
		num := func(value int64) string { return strconv.FormatInt(value, 10) }
		for _, group := range grouped.Items {
			row := []string{service.BillingCSVText(group.Label), service.BillingCSVText(group.Username), service.BillingCSVText(group.ChannelName),
				service.BillingCSVText(group.ModelName), service.BillingCSVText(group.APIAddress), amounts.Amount(group.Quota), amounts.Currency,
				num(group.RecordCount), num(group.PromptTokens), num(group.CompletionTokens), num(group.PromptTokens + group.CompletionTokens)}
			if customer {
				discount, note := "", ""
				if group.CustomerDiscount != nil {
					discount, note = service.BillingDisplayDiscountTotalCSV(*group.CustomerDiscount, amounts.Amount)
				}
				row = append(row, discount, note)
			}
			if err := w.Write(row); err != nil {
				return err
			}
		}
		if len(grouped.Items) < size || int64(page*size) >= grouped.Total {
			return nil
		}
	}
}
