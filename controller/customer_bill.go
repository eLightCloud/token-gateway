package controller

import (
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
)

var errCustomerBillUnderReview = errors.New("The customer bill cannot be issued until reconciliation is complete.")

func PlatformCustomerBill(c *gin.Context) {
	filter, ok := platformCustomerBillFilter(c)
	if !ok {
		return
	}
	if c.Query("transaction_page") != "" {
		platformCustomerBillTransactions(c, filter)
		return
	}
	walletPage, errWallet := strconv.Atoi(c.DefaultQuery("wallet_page", "1"))
	expensePage, errExpense := strconv.Atoi(c.DefaultQuery("expense_page", "1"))
	expenseReference := strings.TrimSpace(c.Query("expense_reference"))
	if errWallet != nil || errExpense != nil || walletPage < 1 || walletPage > 2000 || expensePage < 1 || expensePage > 2000 || len(expenseReference) > 256 {
		common.ApiErrorMsg(c, "Invalid billing statement filters")
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 15*time.Second)
	defer cancel()
	bill, err := model.ReadCustomerBill(ctx, filter, walletPage, expensePage, expenseReference)
	if err != nil {
		billingStatementError(c, err)
		return
	}
	bill.Issued, err = model.LatestCustomerBillIssue(ctx, filter)
	if err != nil {
		billingStatementError(c, err)
		return
	}
	common.ApiSuccess(c, bill)
}

func ExportPlatformCustomerBill(c *gin.Context) {
	filter, ok := platformCustomerBillFilter(c)
	if !ok {
		return
	}
	zone := common.BeijingBillingLocation
	filename := fmt.Sprintf("customer-bill-%d-%s-%s.csv", filter.Customer, time.Unix(filter.From, 0).In(zone).Format("20060102"), time.Unix(filter.Until-1, 0).In(zone).Format("20060102"))
	sendCompleteBillingFile(c, filename, func(ctx context.Context, writer io.Writer) error {
		version := c.Query("version")
		if version == "" || c.Query("as_of") == "" {
			return errBillingExportVersionChanged
		}
		original, err := model.ReadCustomerBillIssue(ctx, filter, version)
		if err != nil {
			return err
		}
		if original == nil {
			return errBillingExportVersionChanged
		}
		_, err = writer.Write(original)
		return err
	})
}

func platformCustomerBillFilter(c *gin.Context) (model.BillingStatementFilter, bool) {
	f, ok := billingStatementFilter(c, model.BillingStatementPlatform)
	if !ok {
		return f, false
	}
	if f.Customer <= 0 || f.Agent != 0 || f.Channel != 0 || f.Request != "" || f.Model != "" || f.Ownership != "" {
		common.ApiErrorMsg(c, "Invalid billing statement filters")
		return f, false
	}
	return f, true
}

func writePlatformCustomerBillCSV(writer *csv.Writer, bill *model.CustomerBill, zone *time.Location) error {
	stamp := func(ts int64) string { return time.Unix(ts, 0).In(zone).Format(time.DateTime) }
	escape := common.BillingCSVText
	closingHeader := "期末余额"
	boundary := time.Unix(bill.Until, 0).In(zone)
	if boundary.Hour() != 0 || boundary.Minute() != 0 || boundary.Second() != 0 {
		closingHeader = "截止日余额"
	}
	discount, pricingNote := "", ""
	if bill.Discount != "" {
		discount, pricingNote = service.BillingDisplayDiscountTotalCSV(bill.DiscountCoverage, func(int64) string { return bill.Discount })
	}
	if err := common.WriteBillingReportMetadata(writer, "报表", "客户正式账单", "数据版次", bill.Version,
		"账期结束（含）", stamp(bill.Until-1), "数据截至（北京时间）", stamp(bill.AsOf), "核对状态", "已核对"); err != nil {
		return err
	}
	lines := [][]string{
		{"客户", "客户编号", "账期开始（北京时间）", "实际覆盖截至（北京时间）", "金额单位"},
		{escape(bill.Name), strconv.Itoa(bill.Customer), stamp(bill.From), stamp(bill.Until - 1), bill.Currency},
		{},
		{"期初余额", "本期入账", "本期扣款", closingHeader, "消费金额", "优惠金额", "退款金额", "净消费金额", "计价说明"},
		{bill.Opening, bill.Inflow, bill.Outflow, bill.Closing, bill.Consumption, discount, bill.Refund, bill.Net, pricingNote},
		{},
		{"钱包流水"},
		{"入账时间（北京时间）", "交易类型", "钱包变动金额（入账为正）", "变更后余额", "关联编号", "原请求编号", "退款单号", "模型", "操作人", "调整方式", "调整前余额"},
	}
	for _, row := range bill.Wallet {
		operator, mode, before := "", "", ""
		if a := row.Adjustment; a != nil {
			operator, before = escape(a.Operator), a.Before
			mode = customerBillAdjustmentMode(a.Mode)
		}
		lines = append(lines, []string{stamp(row.At), customerBillKind(row.Kind), row.Amount, row.Balance, escape(row.Reference), escape(row.Request), escape(row.Refund), escape(row.Model), operator, mode, before})
	}
	lines = append(lines, []string{}, []string{"消费明细"}, append([]string{"时间（北京时间）", "交易类型", "金额", "模型", "关联编号", "原请求编号", "退款单号", "优惠金额", "计价说明"}, service.BillingDisplayUsageCSVHeaders...))
	for _, row := range bill.Expenses {
		lines = append(lines, append([]string{stamp(row.At), customerBillKind(row.Kind), row.Amount, escape(row.Model), escape(row.Reference), escape(row.Request), escape(row.Refund), row.Discount, ""}, service.BillingDisplayUsageCSVValues(row.Usage)...))
	}
	return writer.WriteAll(lines)
}

func customerBillKind(kind string) string {
	switch kind {
	case "settle":
		return "消费"
	case "refund":
		return "消费退款"
	default:
		return billingStatementKind(kind)
	}
}
