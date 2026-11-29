package controller

import (
	"context"
	"encoding/csv"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
)

func BillingStatementHandler(view string, file bool) gin.HandlerFunc {
	return billingStatementHandler(view, file, false)
}

func PlatformAgentBillingStatementHandler(file bool) gin.HandlerFunc {
	return billingStatementHandler(model.BillingStatementProcurement, file, true)
}

func billingStatementHandler(view string, file, platformAgent bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		filterView := view
		if platformAgent {
			filterView = model.BillingStatementPlatform
		}
		filter, ok := billingStatementFilter(c, filterView)
		if !ok {
			return
		}
		read := func(ctx context.Context, page int) (*model.BillingStatement, error) {
			return model.ReadBillingStatement(ctx, filter, page, true)
		}
		if platformAgent {
			if filter.Agent <= 0 || filter.Customer != 0 || filter.Channel != 0 || filter.Ownership != "" {
				common.ApiErrorMsg(c, "Invalid billing statement filters")
				return
			}
			filter.View, filter.USDOnly = view, true
			read = func(ctx context.Context, page int) (*model.BillingStatement, error) {
				return model.ReadPlatformAgentStatement(ctx, filter, page)
			}
		}
		page := 1
		if value := c.Query("page"); value != "" {
			var err error
			page, err = strconv.Atoi(value)
			if err != nil || page < 1 || page > 2000 {
				common.ApiErrorMsg(c, "Invalid billing statement filters")
				return
			}
		}
		if !file {
			ctx, cancel := context.WithTimeout(c.Request.Context(), 15*time.Second)
			defer cancel()
			statement, err := read(ctx, page)
			if err != nil {
				billingStatementError(c, err)
				return
			}
			common.ApiSuccess(c, statement)
			return
		}
		format := c.Query("format")
		current := common.UsesCurrentBillingReportFormat(format)
		kind := c.DefaultQuery("file", "details")
		if kind != "details" && (kind != "summary" || view == model.BillingStatementWallet && !current && format != service.BillingDisplayCSVFormat) {
			common.ApiErrorMsg(c, "Invalid billing statement filters")
			return
		}
		zone := common.BeijingBillingLocation
		filename := fmt.Sprintf("%s-%s-%s-%s.csv", view, kind, time.Unix(filter.From, 0).In(zone).Format("20060102"), time.Unix(filter.Until-1, 0).In(zone).Format("20060102"))
		if platformAgent {
			filename = fmt.Sprintf("agent-%d-%s", filter.Agent, filename)
		}
		sendCompleteBillingCSV(c, filename, func(ctx context.Context, writer *csv.Writer) error {
			version := c.Query("version")
			if version == "" {
				return errBillingExportVersionChanged
			}
			readPage := 0
			if kind == "summary" {
				readPage = 1
			}
			statement, err := read(ctx, readPage)
			if err != nil {
				return err
			}
			if statement.Version != version {
				return errBillingExportVersionChanged
			}
			if current {
				if err := common.WriteBillingReportMetadata(writer, "报表", view, "账期开始（北京时间）", common.BillingReportTime(filter.From),
					"账期结束（含）", common.BillingReportTime(filter.Until-1), "数据截至（北京时间）", common.BillingReportTime(statement.AsOf), "数据版次", statement.Version,
					"客户 ID", resellerBillingIdentifier(filter.Customer), "代理 ID", resellerBillingIdentifier(filter.Agent), "渠道 ID", resellerBillingIdentifier(filter.Channel),
					"模型", common.BillingCSVText(filter.Model), "请求编号", common.BillingCSVText(filter.Request), "账务归属", filter.Ownership); err != nil {
					return err
				}
			}
			if platformAgent || current || format == service.BillingDisplayCSVFormat {
				return writeBillingDisplayStatementCSV(writer, filter, statement, kind, zone, current)
			}
			return writeBillingStatementFile(writer, filter, statement, kind, zone, c.Query("format") == service.BillingDiscountCSVFormat)
		})
	}
}

func billingStatementError(c *gin.Context, err error) {
	if model.IsBillingStatementForbidden(err) {
		c.JSON(http.StatusForbidden, gin.H{"success": false, "message": "No permission for this billing statement"})
		return
	}
	if err == model.ErrBillingReadLimit {
		common.ApiErrorMsg(c, "Export contains too many records. Shorten the date range or narrow the filters.")
		return
	}
	common.SysError("read billing statement: " + err.Error())
	common.ApiErrorMsg(c, "Unable to load billing statement")
}

func billingStatementFilter(c *gin.Context, view string) (model.BillingStatementFilter, bool) {
	now := common.GetTimestamp()
	values := []string{c.Query("from"), c.Query("until"), c.DefaultQuery("as_of", strconv.FormatInt(now, 10)),
		c.DefaultQuery("customer_id", "0"), c.DefaultQuery("agent_id", "0"), c.DefaultQuery("channel_id", "0")}
	nums := make([]int64, len(values))
	for i, value := range values {
		parsed, err := strconv.ParseInt(value, 10, 64)
		if err != nil {
			common.ApiErrorMsg(c, "Invalid billing statement filters")
			return model.BillingStatementFilter{}, false
		}
		nums[i] = parsed
	}
	f := model.BillingStatementFilter{View: view, Viewer: c.GetInt("id"), From: nums[0], Until: min(nums[1], nums[2]+1), AsOf: nums[2],
		Customer: int(nums[3]), Agent: int(nums[4]), Channel: int(nums[5]), Ownership: c.Query("ownership"), Request: c.Query("request_id"), Model: c.Query("model")}
	switch view {
	case model.BillingStatementSelf, model.BillingStatementWallet:
		// Ignore client-supplied subject and internal dimensions.
		f.Customer, f.Agent, f.Channel, f.Ownership = f.Viewer, 0, 0, ""
	case model.BillingStatementAgent, model.BillingStatementProcurement:
		f.Agent, f.Ownership = 0, ""
	}
	if nums[2] <= 0 || f.AsOf > now || model.ValidateBillingStatementFilter(f) != nil {
		common.ApiErrorMsg(c, "Invalid billing statement filters")
		return model.BillingStatementFilter{}, false
	}
	return f, true
}

func writeBillingStatementFile(w *csv.Writer, f model.BillingStatementFilter, data *model.BillingStatement, kind string, zone *time.Location, formats ...bool) error {
	unified := len(formats) > 0 && formats[0]
	num := func(n int64) string { return strconv.FormatInt(n, 10) }
	optional := func(n *int64) string {
		if n == nil {
			return ""
		}
		return num(*n)
	}
	stamp := func(n int64) string {
		if n == 0 {
			return ""
		}
		return time.Unix(n, 0).In(zone).Format(time.DateTime)
	}
	_ = w.Write([]string{"账期（北京时间）", stamp(f.From), stamp(f.Until - 1), "数据查询截至", stamp(data.AsOf), "金额单位", "计费额度"})
	if data.Version != "" {
		_ = w.Write([]string{"对账数据版本", data.Version})
	}
	if !data.LoggingEnabled && (f.View == model.BillingStatementPlatform || f.View == model.BillingStatementSelf || f.View == model.BillingStatementWallet) {
		_ = w.Write([]string{"记录覆盖", "消费日志已停用，历史覆盖可能不完整"})
	}
	if f.View == model.BillingStatementWallet {
		_ = w.Write([]string{"期初余额", "", "期初余额状态", "缺少可核验凭据", "期末余额", "", "期末余额状态", "缺少可核验凭据"})
		_ = w.Write([]string{"已核实钱包流入", num(data.Totals.WalletIn), "已核实钱包流出", num(data.Totals.WalletOut), "当前余额观测", optional(data.Balance), "余额观测时间", stamp(data.BalanceObservedAt), "待核对记录", num(data.Totals.Review)})
		_ = w.Write([]string{"发生时间（北京时间）", "关联编号", "模型", "类型", "资金账户", "变动（流出为负）", "退款单号"})
		for _, row := range data.Items {
			_ = w.Write([]string{stamp(row.At), common.BillingCSVText(row.Request), common.BillingCSVText(row.Model), billingStatementRowKind(row), walletAccountLabel(row.Account), optional(row.Quota), common.BillingCSVText(row.RefundNumber)})
		}
		return w.Error()
	}
	if f.View == model.BillingStatementProcurement {
		_ = w.Write([]string{"采购变动（支出为正）", num(data.Totals.Procurement), "当前已发布采购余额", optional(data.Balance), "当前占用", optional(data.Reserved), "发布版次", optional(data.ProjectionRevision), "余额观测时间", stamp(data.BalanceObservedAt), "待入账操作", num(data.Totals.PendingPosting)})
	}
	rowTotal := func(name string, t model.BillingStatementTotal) []string {
		row := []string{name, num(t.Confirmed), num(t.Refund), num(t.Net), num(t.Records), num(t.Review), num(t.Pending), num(t.RecordedNetOnly)}
		if f.View == model.BillingStatementProcurement {
			row = append(row, num(t.Procurement), num(t.Net-t.Procurement), num(t.PendingPosting))
		}
		if unified {
			row = append(row, service.BillingDiscountCoverageCSV(t.CustomerDiscount)...)
			if f.View == model.BillingStatementProcurement {
				var coverage model.BillingDiscountCoverage
				if t.ProcurementDiscount != nil {
					coverage = *t.ProcurementDiscount
				}
				row = append(row, num(t.ProcurementSpend), num(t.ProcurementReturn))
				row = append(row, service.BillingDiscountCoverageCSV(coverage)...)
			}
		}
		return row
	}
	header := []string{"客户", "已确认消费", "结算后退款", "净额", "账务及待核对记录", "待核对", "截至期末待结算", "仅有净额凭据（单列）"}
	if f.View == model.BillingStatementProcurement {
		header = append(header, "采购变动（支出为正）", "计费差额", "待入账操作")
	}
	if unified {
		header[3] = "消费净额"
		header = append(header, service.BillingDiscountCoverageHeaders(false)...)
		if f.View == model.BillingStatementProcurement {
			header[8] = "采购净额（额度）"
			header = append(header, "采购支出（额度）", "采购冲回（额度）")
			header = append(header, service.BillingDiscountCoverageHeaders(true)...)
		}
	}
	_ = w.Write(header)
	_ = w.Write(rowTotal("合计", data.Totals))
	if kind == "summary" {
		for _, t := range data.Customers {
			_ = w.Write(rowTotal(strconv.Itoa(t.Customer), t))
		}
		return w.Error()
	}
	_ = w.Write([]string{""})
	_ = w.Write([]string{"金额证据说明", "计价和历史金额为空表示不适用或缺少可核验凭据"})
	pricingColumns := []string{"计价来源", "生效倍率", "折前额度", "可核实优惠额度", "可核实加价额度", "原始历史金额（CNY）"}
	if unified {
		pricingColumns = append(service.BillingDiscountCSVHeaders(false), "原始历史金额（CNY）", service.BillingHistoricalConversionColumn)
		pricingColumns = append(pricingColumns, service.BillingUsageCSVHeaders...)
		if f.View == model.BillingStatementProcurement {
			pricingColumns = append(pricingColumns, "采购支出（额度）", "采购冲回（额度）", "计费差额（额度）")
			pricingColumns = append(pricingColumns, service.BillingDiscountCSVHeaders(true)...)
		}
	}
	pricingValues := func(row model.BillingStatementRow) []string {
		if unified {
			fields := service.BillingDiscountCSVValues(row.Kind, row.PricingStatus, row.Pricing, false)
			conversion := service.BillingHistoricalConversionStatus(row.HistoricalCNY != "", row.Kind == "settle" && row.PricingStatus != "not_applicable")
			fields = append(fields, row.HistoricalCNY, conversion)
			fields = append(fields, service.BillingUsageCSVValues(row.Usage)...)
			if f.View == model.BillingStatementProcurement {
				fields = append(fields, procurementMovementCSV(row.Quota, row.Procurement, row.Kind)...)
				fields = append(fields, service.BillingDiscountCSVValues(row.Kind, row.PricingStatus, row.ProcurementPricing, true)...)
			}
			return fields
		}
		if row.Pricing == nil {
			return []string{"", "", "", "", "", row.HistoricalCNY}
		}
		p := row.Pricing
		source := map[string]string{"organization": "组织约定价", "user": "个人约定价", "system": "基础费用", "agent": "代理约定价"}[p.Source]
		return []string{source, p.Ratio, num(p.Base), num(p.Discount), num(p.Markup), row.HistoricalCNY}
	}
	if f.View == model.BillingStatementSelf {
		fields := []string{"业务时间（北京时间）", "原单 Request ID", "退款单号", "模型", "状态", "额度（退款为负）"}
		if unified {
			fields[5] = "折后费用（额度，退款为负）"
		}
		_ = w.Write(append(fields, pricingColumns...))
		for _, r := range data.Items {
			_ = w.Write(append([]string{stamp(r.At), common.BillingCSVText(r.Request), common.BillingCSVText(r.RefundNumber), common.BillingCSVText(r.Model), billingStatementRowKind(r), optional(r.Quota)}, pricingValues(r)...))
		}
		return w.Error()
	}
	fields := []string{"业务时间（北京时间）", "原单 Request ID", "退款单号", "操作编号", "客户 ID", "代理 ID", "模型", "渠道 ID", "归属", "状态", "客户额度（退款为负）"}
	if unified {
		fields[10] = "折后费用（额度，退款为负）"
	}
	trace := f.View == model.BillingStatementPlatform && f.Request != ""
	if trace {
		fields = append(fields, "钱包变动（流出为负）")
	}
	if f.View == model.BillingStatementProcurement {
		fields = append(fields, "采购变动（支出为正）", "占用变化", "实际入账时间（北京时间）")
	}
	_ = w.Write(append(fields, pricingColumns...))
	for _, row := range data.Items {
		text := []string{stamp(row.At), common.BillingCSVText(row.Request), common.BillingCSVText(row.RefundNumber), common.BillingCSVText(row.Operation), strconv.Itoa(row.Customer), strconv.Itoa(row.Agent), common.BillingCSVText(row.Model), strconv.Itoa(row.Channel), billingStatementOwnership(row.Ownership), billingStatementRowKind(row), optional(row.Quota)}
		if trace {
			text = append(text, optional(row.WalletDelta))
		}
		if f.View == model.BillingStatementProcurement {
			text = append(text, optional(row.Procurement), optional(row.Reservation), stamp(row.PostedAt))
		}
		_ = w.Write(append(text, pricingValues(row)...))
	}
	return w.Error()
}

func billingStatementRowKind(row model.BillingStatementRow) string {
	if row.Kind == "refund" && row.RefundNumber != "" {
		return "平台财务冲销"
	}
	return billingStatementKind(row.Kind)
}

func billingStatementKind(kind string) string {
	return map[string]string{"release": "释放暂扣", "net": "已记录费用净额", "settle": "费用确认", "refund": "结算后退款", "reserve": "预留占用", "review": "待核对", "usage": "资金扣减", "wallet_reserve": "钱包暂扣", "movement_return": "资金返还", "topup": "充值", "redemption": "兑换码", "checkin": "签到奖励", "affiliate_transfer": "邀请额度转入", "invitee_grant": "受邀注册奖励", "signup_grant": "开户赠额", "adjustment": "调额", "subscription_purchase": "钱包购买订阅"}[kind]
}
func billingStatementOwnership(ownership string) string {
	return map[string]string{"direct": "已核实直属", "agent": "已核实代理归属", "review": "归属待核对"}[ownership]
}
func walletAccountLabel(account string) string {
	return map[string]string{"wallet": "钱包", "subscription": "订阅", "unknown": "待核对"}[account]
}
