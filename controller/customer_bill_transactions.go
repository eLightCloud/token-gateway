package controller

import (
	"cmp"
	"context"
	"encoding/csv"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
)

func customerBillTransactionFilter(c *gin.Context) (model.CustomerBillTransactionFilter, bool) {
	filter := model.CustomerBillTransactionFilter{
		Kind: c.DefaultQuery("transaction_kind", "all"), Reference: strings.TrimSpace(c.Query("transaction_reference")),
	}
	if (filter.Kind != "all" && filter.Kind != "wallet" && filter.Kind != "expenses") || len(filter.Reference) > 256 {
		common.ApiErrorMsg(c, "Invalid billing statement filters")
		return filter, false
	}
	return filter, true
}

func platformCustomerBillTransactions(c *gin.Context, scope model.BillingStatementFilter) {
	filter, ok := customerBillTransactionFilter(c)
	if !ok {
		return
	}
	page, err := strconv.Atoi(c.Query("transaction_page"))
	if err != nil || page < 1 {
		common.ApiErrorMsg(c, "Invalid billing statement filters")
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 15*time.Second)
	defer cancel()
	bill, err := model.ReadCustomerBill(ctx, scope, 0, 0, "")
	if err != nil {
		billingStatementError(c, err)
		return
	}
	bill.Issued, err = model.LatestCustomerBillIssue(ctx, scope)
	if err != nil {
		billingStatementError(c, err)
		return
	}
	rows, more := model.CustomerBillTransactionPage(bill.Transactions(filter), page)
	version, err := bill.TransactionsVersion()
	if err != nil {
		billingStatementError(c, err)
		return
	}
	bill.Wallet, bill.Expenses = nil, nil
	common.ApiSuccess(c, struct {
		*model.CustomerBill
		Transactions        []model.CustomerBillTransaction `json:"transactions"`
		More                bool                            `json:"transactions_more"`
		TransactionsVersion string                          `json:"transactions_version"`
	}{bill, rows, more, version})
}

func ExportPlatformCustomerBillTransactions(c *gin.Context) {
	scope, ok := platformCustomerBillFilter(c)
	if !ok {
		return
	}
	filter, ok := customerBillTransactionFilter(c)
	if !ok {
		return
	}
	version := c.Query("version")
	zone := common.BeijingBillingLocation
	filename := fmt.Sprintf("customer-bill-transactions-%d-%s-%s.csv", scope.Customer,
		time.Unix(scope.From, 0).In(zone).Format("20060102"), time.Unix(scope.Until-1, 0).In(zone).Format("20060102"))
	sendCompleteBillingCSV(c, filename, func(ctx context.Context, writer *csv.Writer) error {
		if version == "" || c.Query("as_of") == "" {
			return errBillingExportVersionChanged
		}
		bill, err := model.ReadCustomerBill(ctx, scope, 0, 0, "")
		if err != nil {
			return err
		}
		currentVersion, err := bill.TransactionsVersion()
		if err != nil {
			return err
		}
		if currentVersion != version {
			return errBillingExportVersionChanged
		}
		status := "已核对"
		if bill.UnderReview {
			status = "待核对"
		}
		if err := common.WriteBillingReportMetadata(writer, "报表", "客户交易明细", "客户编号", strconv.Itoa(bill.Customer),
			"账期开始（北京时间）", common.BillingReportTime(bill.From), "实际覆盖截至（北京时间）", common.BillingReportTime(bill.Until-1),
			"数据截至（北京时间）", common.BillingReportTime(bill.AsOf), "数据版次", currentVersion, "核对状态", status,
			"交易类型筛选", filter.Kind, "关联编号筛选", common.BillingCSVText(filter.Reference)); err != nil {
			return err
		}
		return writeCustomerBillTransactionsCSV(ctx, writer, bill, bill.Transactions(filter), zone)
	})
}

func writeCustomerBillTransactionsCSV(ctx context.Context, writer *csv.Writer, bill *model.CustomerBill, rows []model.CustomerBillTransaction, zone *time.Location) error {
	if err := writer.Write(append([]string{
		"客户编号", "客户", "金额单位", "时间（北京时间）", "交易类型", "模型",
		"钱包变动金额（入账为正）", "金额", "变更后余额", "核对状态", "优惠金额",
		"原请求编号", "钱包操作编号", "结算操作编号", "退款单号", "操作人", "调整方式", "调整前余额", "计价说明", "逐笔钱包流水",
	}, service.BillingDisplayUsageCSVHeaders...)); err != nil {
		return err
	}
	escape := common.BillingCSVText
	for _, tx := range rows {
		if err := ctx.Err(); err != nil {
			return err
		}
		primary := tx.Primary()
		var wallet, expense model.CustomerBillRow
		if tx.Wallet != nil {
			wallet = *tx.Wallet
		}
		if tx.Expense != nil {
			expense = *tx.Expense
		}
		operator, mode, before := "", "", ""
		if adjustment := wallet.Adjustment; adjustment != nil {
			operator, mode, before = escape(adjustment.Operator), customerBillAdjustmentMode(adjustment.Mode), adjustment.Before
		}
		kind := customerBillKind(primary.Kind)
		if tx.Outcome == "failed" {
			kind, expense.Amount = "失败", "0"
		} else if expense.Kind == "settle" {
			kind = "已结算"
		}
		amount, balance, walletReference, movements := customerBillCSVWallet(tx, wallet, zone)
		modelName := cmp.Or(primary.Model, wallet.Model)
		if modelName == "" && len(tx.Movements) > 0 {
			modelName = tx.Movements[0].Model
		}
		if err := writer.Write(append([]string{
			strconv.Itoa(bill.Customer), escape(bill.Name), bill.Currency,
			time.Unix(tx.At(), 0).In(zone).Format(time.DateTime), kind,
			escape(modelName),
			amount, expense.Amount, balance, customerBillCSVReconciliation(tx.Status), expense.Discount,
			escape(cmp.Or(primary.Request, wallet.Request)), escape(walletReference), escape(expense.Reference),
			escape(cmp.Or(primary.Refund, wallet.Refund)), operator, mode, before, "", escape(movements),
		}, service.BillingDisplayUsageCSVValues(expense.Usage)...)); err != nil {
			return err
		}
	}
	return nil
}
