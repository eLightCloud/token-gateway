package controller

import (
	"encoding/csv"
	"slices"
	"strconv"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
)

func writeBillingDisplayStatementCSV(w *csv.Writer, f model.BillingStatementFilter, bill *model.BillingStatement, file string, zone *time.Location, current bool) error {
	formatter := service.NewBillingDisplayAmountFormatter
	if f.USDOnly {
		formatter = func() (service.BillingExportAmountFormatter, error) {
			return service.NewUSDBillingExportAmountFormatter(8)
		}
	}
	amounts, err := formatter()
	if err != nil {
		return err
	}
	amount := amounts.Amount
	stamp := func(ts int64) string {
		if ts <= 0 {
			return ""
		}
		return time.Unix(ts, 0).In(zone).Format(time.DateTime)
	}
	optional := func(value *int64) string {
		if value == nil {
			return ""
		}
		return amount(*value)
	}
	metadata := []string{stamp(f.From), stamp(f.Until - 1), stamp(bill.AsOf), amounts.Currency, bill.Version}
	metaHeaders := []string{"账期开始（北京时间）", "账期结束（北京时间）", "数据截至（北京时间）", "金额单位", "数据版本"}
	procurement := f.View == model.BillingStatementProcurement
	self := f.View == model.BillingStatementSelf || f.View == model.BillingStatementWallet

	if file == "summary" && f.View == model.BillingStatementWallet {
		headers := []string{"期初余额", "已核实入账", "已核实出账", "期末余额", "当前余额", "待核对笔数", "余额说明"}
		if current {
			headers[1], headers[2] = "已核实钱包流入", "已核实钱包流出"
		}
		if err := w.Write(append(headers, metaHeaders...)); err != nil {
			return err
		}
		row := []string{"", amount(bill.Totals.WalletIn), amount(bill.Totals.WalletOut), "", optional(bill.Balance), strconv.FormatInt(bill.Totals.Review, 10), "缺期初及期末余额凭据"}
		return w.Write(append(row, metadata...))
	}

	if file == "summary" {
		header := []string{"账单范围", "消费金额", "优惠金额", "退款金额", "净消费金额", "账务笔数", "待结算笔数", "待核对笔数", "已记录净消费金额", "计价说明"}
		if procurement {
			header[1], header[2], header[3], header[4], header[9] = "客户消费金额", "客户优惠金额", "客户退款金额", "客户净消费金额", "客户计价说明"
			header = append(header, "结算金额", "结算退回金额", "净结算金额", "代理结算优惠金额", "计费差额", "代理计价说明", "待入账笔数", "已入账结算余额", "占用额度", "余额观测时间（北京时间）")
		}
		if err := w.Write(append(append(header, service.BillingDisplayUsageCSVHeaders...), metaHeaders...)); err != nil {
			return err
		}
		write := func(label string, t model.BillingStatementTotal) error {
			discount, note := service.BillingDisplayDiscountTotalCSV(t.CustomerDiscount, amount)
			row := []string{label, amount(t.Confirmed), discount, amount(t.Refund), amount(t.Net), strconv.FormatInt(t.Records, 10),
				strconv.FormatInt(t.Pending, 10), strconv.FormatInt(t.Review, 10), amount(t.RecordedNetOnly), note}
			if procurement {
				var coverage model.BillingDiscountCoverage
				if t.ProcurementDiscount != nil {
					coverage = *t.ProcurementDiscount
				}
				discount, note := service.BillingDisplayDiscountTotalCSV(coverage, amount)
				row = append(row, amount(t.ProcurementSpend), amount(t.ProcurementReturn), amount(t.Procurement), discount, amount(t.Net-t.Procurement), note, strconv.FormatInt(t.PendingPosting, 10))
			}
			var usage map[string]float64
			if label == "合计" {
				usage = bill.Usage
				if procurement {
					row = append(row, optional(bill.Balance), optional(bill.Reserved), stamp(bill.BalanceObservedAt))
				}
			} else if procurement {
				row = append(row, "", "", "")
			}
			return w.Write(append(append(row, service.BillingDisplayUsageCSVValues(usage)...), metadata...))
		}
		if err := write("合计", bill.Totals); err != nil {
			return err
		}
		if !self {
			for _, group := range bill.Customers {
				if err := write(strconv.Itoa(group.Customer), group); err != nil {
					return err
				}
			}
		}
		return w.Error()
	}

	if f.View == model.BillingStatementWallet {
		header := []string{"时间（北京时间）", "关联编号", "模型", "交易类型", "资金账户", "变动金额（出账为负）", "退款单号"}
		if current {
			header[5] = "钱包变动金额（入账为正）"
		}
		_ = w.Write(append(header, metaHeaders...))
		for _, row := range bill.Items {
			record := []string{stamp(row.At), common.BillingCSVText(row.Request), common.BillingCSVText(row.Model),
				billingDisplayTransactionType(row.Kind, billingStatementRowKind(row)), walletAccountLabel(row.Account), optional(row.Quota), common.BillingCSVText(row.RefundNumber)}
			_ = w.Write(append(record, metadata...))
		}
		return w.Error()
	}

	header := []string{"时间（北京时间）", "模型"}
	header = append(header, service.BillingDisplayUsageCSVHeaders...)
	discountName, amountName, pricingNote := "优惠金额", "金额", "计价说明"
	if procurement {
		discountName, amountName, pricingNote = "客户优惠金额", "客户金额", "客户计价说明"
	}
	header = append(header, discountName, amountName, "交易类型", "原请求编号", "退款单号", pricingNote)
	if !f.USDOnly {
		header = append(header, "历史人民币金额", "历史换算说明")
	}
	if !self {
		header = append(header, "客户 ID", "代理 ID", "渠道 ID", "账务归属", "操作编号")
	}
	trace := f.View == model.BillingStatementPlatform && f.Request != ""
	if trace {
		header = append(header, "钱包变动金额")
	}
	if procurement {
		header = append(header, "结算金额", "代理结算优惠金额", "计费差额", "代理计价说明", "占用变化", "实际入账时间（北京时间）")
	}
	_ = w.Write(append(header, metaHeaders...))
	for _, row := range bill.Items {
		discount, note := service.BillingDisplayDiscountCSV(row.Pricing, row.Kind, row.PricingStatus, amount)
		historicalNote := ""
		if row.HistoricalCNY == "" && (row.Kind == "settle" && row.PricingStatus != "not_applicable" || row.Kind == "refund" && row.Quota != nil) {
			historicalNote = "缺历史换算依据"
		}
		record := append([]string{stamp(row.At), common.BillingCSVText(row.Model)}, service.BillingDisplayUsageCSVValues(row.Usage)...)
		record = append(record, discount, optional(row.Quota), billingDisplayTransactionType(row.Kind, billingStatementRowKind(row)), common.BillingCSVText(row.Request),
			common.BillingCSVText(row.RefundNumber), note)
		if !f.USDOnly {
			record = append(record, row.HistoricalCNY, historicalNote)
		}
		if !self {
			record = append(record, resellerBillingIdentifier(row.Customer), resellerBillingIdentifier(row.Agent), resellerBillingIdentifier(row.Channel), billingStatementOwnership(row.Ownership), common.BillingCSVText(row.Operation))
		}
		if trace {
			record = append(record, optional(row.WalletDelta))
		}
		if procurement {
			discount, note := service.BillingDisplayDiscountCSV(row.ProcurementPricing, row.Kind, row.PricingStatus, amount)
			settlement, difference := "", ""
			if row.Procurement != nil && !slices.Contains([]string{"reserve", "wallet_reserve", "release"}, row.Kind) {
				settlement = amount(*row.Procurement)
				if row.Quota != nil {
					difference = amount(*row.Quota - *row.Procurement)
				}
			}
			record = append(record, settlement, discount, difference, note, optional(row.Reservation), stamp(row.PostedAt))
		}
		_ = w.Write(append(record, metadata...))
	}
	return w.Error()
}

func billingDisplayTransactionType(kind, fallback string) string {
	switch kind {
	case "settle", model.TokenBillTypeConsume:
		return "消费"
	case "reserve":
		return "待结算"
	case "refund":
		if fallback == "平台财务冲销" {
			return "平台批准的钱包退款"
		}
		return "退款"
	default:
		return fallback
	}
}

func resellerBillingDisplayHeader(procurement bool) []string {
	header := []string{"时间（北京时间）", "客户 ID", "模型"}
	header = append(header, service.BillingDisplayUsageCSVHeaders...)
	header = append(header, "交易类型", "客户金额", "客户优惠金额", "结算金额", "代理结算优惠金额", "计费差额",
		"金额单位", "请求编号", "实际入账时间（北京时间）", "数据截至（北京时间）", "客户计价说明", "代理计价说明", "渠道 ID", "入账状态", "原操作编号", "发布版次")
	if procurement {
		header = append(header, "占用变化")
	}
	return header
}

func resellerBillingDisplayRow(row model.ResellerBillingRow, until, revision int64, amounts service.BillingExportAmountFormatter, stamp func(int64) string, procurement bool) []string {
	kind := row.ActivityKind
	amount := amounts.Amount
	customer, settlement, difference := "", "", ""
	if kind != "reserve" && kind != "release" {
		customer, settlement = amount(row.CustomerDelta), amount(row.SpendDelta)
		if row.Margin != nil {
			difference = amount(*row.Margin)
		}
	}
	discount, note := service.BillingDisplayDiscountCSV(row.Pricing, kind, row.PricingStatus, amount)
	agentDiscount, agentNote := service.BillingDisplayDiscountCSV(row.ProcurementPricing, kind, row.PricingStatus, amount)
	record := []string{stamp(row.OccurredAt), strconv.Itoa(row.CustomerID), common.BillingCSVText(row.Model)}
	record = append(record, service.BillingDisplayUsageCSVValues(row.Usage)...)
	record = append(record, billingDisplayTransactionType(kind, billingStatementKind(kind)), customer, discount, settlement, agentDiscount,
		difference, amounts.Currency, common.BillingCSVText(row.RequestID), stamp(row.ProcessedAt), stamp(until-1), note, agentNote,
		strconv.Itoa(row.ChannelID), resellerBillingPostingLabel(row.ProcessedAt), common.BillingCSVText(row.OriginalOperationID), strconv.FormatInt(revision, 10))
	if procurement {
		record = append(record, amount(row.ReserveDelta))
	}
	return record
}

func resellerBillingPostingLabel(at int64) string {
	if at > 0 {
		return "已入账"
	}
	return "待入账"
}

func writeResellerActivityDisplaySummary(w *csv.Writer, page *model.ResellerBillingPage, amounts service.BillingExportAmountFormatter, stamp func(int64) string, procurement bool) error {
	total := page.DiscountSummary
	amount := amounts.Amount
	discount, note := service.BillingDisplayDiscountTotalCSV(total.CustomerDiscount, amount)
	header := []string{"消费金额", "优惠金额", "退款金额", "净消费金额", "计价说明", "金额单位", "数据截至（北京时间）", "发布版次"}
	row := []string{amount(total.Confirmed), discount, amount(total.Refund), amount(total.Net), note, amounts.Currency, stamp(page.Until - 1), strconv.FormatInt(page.ProjectionRevision, 10)}
	if total.CustomerDiscount.UnknownScope {
		row[0], row[2], row[3] = "", "", ""
	}
	if procurement {
		var coverage model.BillingDiscountCoverage
		if total.ProcurementDiscount != nil {
			coverage = *total.ProcurementDiscount
		}
		agentDiscount, agentNote := service.BillingDisplayDiscountTotalCSV(coverage, amount)
		header = append(header, "结算金额", "结算退回金额", "净结算金额", "代理结算优惠金额", "计费差额", "代理计价说明")
		posted, reversed, net, difference := "", "", "", ""
		if !total.CustomerDiscount.UnknownScope {
			posted, reversed, net, difference = amount(total.ProcurementSpend), amount(total.ProcurementReturn), amount(total.Procurement), amount(total.Net-total.Procurement)
		}
		row = append(row, posted, reversed, net, agentDiscount, difference, agentNote)
	}
	if err := w.Write(header); err != nil {
		return err
	}
	return w.Write(row)
}

func resellerBillingIdentifier(value int) string {
	if value <= 0 {
		return ""
	}
	return strconv.Itoa(value)
}
