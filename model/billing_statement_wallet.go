package model

import (
	"fmt"
	"maps"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/types"
	"gorm.io/gorm"
)

func readPersonalWalletStatement(main, logs *gorm.DB, f BillingStatementFilter, result *BillingStatement) error {
	var user User
	userQuery := main.Select("id", "quota")
	if f.View == BillingStatementPlatform {
		userQuery = userQuery.Unscoped()
	}
	if err := userQuery.First(&user, f.Viewer).Error; err != nil {
		return err
	}
	result.Balance = &user.Quota
	result.BalanceObservedAt = f.AsOf
	count := 0
	appendRow := func(row BillingStatementRow) error {
		if count >= billingStatementLimit {
			return ErrBillingReadLimit
		}
		count++
		result.addRow(row)
		result.Totals.Records++
		if row.Quota == nil {
			result.Totals.Review++
			return nil
		}
		if row.Account == "wallet" {
			quota := *row.Quota
			if quota > 0 {
				result.Totals.WalletIn += quota
			} else {
				result.Totals.WalletOut -= quota
			}
		}
		return nil
	}
	var expectedLogs map[string]int64
	if f.customerBill {
		expectedLogs = make(map[string]int64)
	}
	verified, err := readWalletMovementStatement(main, f, appendRow, expectedLogs)
	if err != nil {
		return err
	}
	var receipts []ResellerBillingReceipt
	if err := main.Where("wallet_user_id = ? AND occurred_at >= ? AND occurred_at < ? AND wallet_delta IS NOT NULL", f.Viewer, f.From, f.Until).
		Limit(billingStatementLimit + 1).Find(&receipts).Error; err != nil {
		return err
	}
	if len(receipts) > billingStatementLimit {
		return ErrBillingReadLimit
	}
	var claims map[string]CustomerBillIssuedCharge
	if f.customerBill {
		// The original settlement receipt and historical operation share the
		// log's canonical settlement operation ID.
		requests := make([]string, 0, len(receipts))
		for _, receipt := range receipts {
			if request, ok := strings.CutPrefix(receipt.WalletLogOperation, "settle:"); ok {
				requests = append(requests, request)
			} else if receipt.WalletLogOperation == "" {
				var fact types.PersonalBillingFact
				if err := common.UnmarshalJsonStr(receipt.Fact, &fact); err != nil {
					return err
				}
				if fact.Kind == "settle" && fact.RequestID != "" &&
					receipt.OperationID == PersonalOperationID(fact.RequestID, "settle:"+fact.RequestID) {
					requests = append(requests, fact.RequestID)
				}
			}
		}
		var err error
		claims, err = readCustomerBillIssuedCharges(main, f.Viewer, requests)
		if err != nil {
			return err
		}
	}
	seenClaims := make(map[string]bool)
	for _, receipt := range receipts {
		if verified[receipt.OperationID] {
			continue
		}
		var fact types.PersonalBillingFact
		if err := common.UnmarshalJsonStr(receipt.Fact, &fact); err != nil {
			return err
		}
		if fact.UserID != f.Viewer || fact.OperationID != receipt.OperationID {
			return ErrResellerConflict
		}
		verified[receipt.OperationID] = true
		if receipt.WalletLogOperation != "" {
			verified[receipt.WalletLogOperation] = true
		}
		at := receipt.OccurredAt
		operation := "settle:" + fact.RequestID
		canonicalSettle := f.customerBill && fact.Kind == "settle" && fact.RequestID != "" &&
			(receipt.WalletLogOperation == operation || receipt.OperationID == PersonalOperationID(fact.RequestID, operation))
		if canonicalSettle {
			verified[operation] = true
		}
		if claim, ok := claims[fact.RequestID]; ok && claim.Historical && canonicalSettle {
			if fact.CustomerTarget != claim.Quota || *receipt.WalletDelta != -claim.Quota {
				// Preserve the issued charge and expose the conflicting receipt
				// only as a gap in the live wallet proof.
				if err := appendRow(BillingStatementRow{At: at, Request: fact.RequestID, Kind: "review", Account: "wallet"}); err != nil {
					return err
				}
				continue
			}
			if seenClaims[fact.RequestID] {
				continue
			}
			seenClaims[fact.RequestID] = true
			at = claim.At
			if at < f.From || at >= f.Until {
				continue
			}
		}
		if *receipt.WalletDelta == 0 || fact.PlatformRefundAt != 0 {
			continue
		}
		kind := "usage"
		if *receipt.WalletDelta > 0 {
			kind = "movement_return"
		} else if fact.Kind == "reserve" || fact.Kind == "pending" {
			kind = "wallet_reserve"
		}
		if err := appendRow(BillingStatementRow{At: at, Operation: receipt.OperationID, Request: fact.RequestID,
			Model: fact.Model, Kind: kind, Account: "wallet", Quota: receipt.WalletDelta}); err != nil {
			return err
		}
	}
	read := excludeLegacyBillingDiagnostics(logs.Model(&Log{})).Where("user_id = ? AND created_at >= ? AND created_at < ? AND type IN ?", f.Viewer, f.From, f.Until, []int{LogTypeConsume, LogTypeRefund})
	var logRows []Log
	if err := read.Select(tokenBillDiscountColumns + ",billing_source,use_time,prompt_tokens,completion_tokens").Limit(billingStatementLimit + 1).Find(&logRows).Error; err != nil {
		return err
	}
	if len(logRows) > billingStatementLimit {
		return ErrBillingReadLimit
	}
	var settlementTimes map[string]int64
	if f.customerBillLogs != nil {
		settlementTimes = maps.Clone(expectedLogs)
	}
	if len(expectedLogs) > 0 {
		for _, row := range logRows {
			if row.Type == LogTypeConsume && row.BillingOperationId != nil {
				delete(expectedLogs, *row.BillingOperationId)
			}
		}
		var err error
		logRows, err = appendCustomerBillPriorSettlementLogs(logs, f, logRows, expectedLogs)
		if err != nil {
			return err
		}
		for _, at := range expectedLogs {
			result.customerBillUnloggedSettlements = append(result.customerBillUnloggedSettlements, at)
		}
	}
	if err := verifyWalletLogMovements(main, f.Viewer, logRows, verified, settlementTimes); err != nil {
		return err
	}
	if f.customerBillLogs != nil {
		f.customerBillLogs.rows, f.customerBillLogs.settlementTimes = logRows, settlementTimes
	}
	if err := readLegacyWalletReceiptMovements(main, logs, f, logRows, verified, appendRow); err != nil {
		return err
	}
	historicalDebits, err := customerBillHistoricalWalletDebits(main, logs, f, logRows, verified)
	if err != nil {
		return err
	}
	seen := make(map[string]bool)
	for _, log := range logRows {
		if log.Quota == 0 {
			continue
		}
		if log.BillingOperationId != nil && *log.BillingOperationId != "" {
			if strings.HasPrefix(*log.BillingOperationId, platformWalletRefundLogPrefix) || seen[*log.BillingOperationId] || verified[*log.BillingOperationId] {
				continue
			}
			seen[*log.BillingOperationId] = true
		}
		// A final charge in a log does not establish when or how much money moved.
		row := BillingStatementRow{At: log.CreatedAt, Request: log.RequestId, Model: log.ModelName, Kind: "review", Account: "unknown"}
		source := billingWalletSource(log)
		if source == "wallet" || source == "subscription" {
			row.Account = source
		}
		if log.BillingOperationId != nil {
			if debit, ok := historicalDebits[*log.BillingOperationId]; ok {
				row.historicalWalletDebit = &debit
				row.Operation = *log.BillingOperationId
			}
		}
		if err := appendRow(row); err != nil {
			return err
		}
	}
	// The committed approval is authoritative even while log delivery retries.
	var approvals []PlatformWalletRefund
	if err := main.Where("customer_id = ? AND effective_at >= ? AND effective_at < ?", f.Viewer, f.From, f.Until).
		Limit(billingStatementLimit + 1).Find(&approvals).Error; err != nil {
		return err
	}
	for _, refund := range approvals {
		if err := appendRow(BillingStatementRow{At: refund.EffectiveAt, Request: refund.RequestID, RefundNumber: refund.Number,
			Model: refund.Model, Kind: "refund", Account: "wallet", Quota: &refund.RefundQuota}); err != nil {
			return err
		}
	}
	var topups []TopUp
	subscription := main.Model(&SubscriptionOrder{}).Select("1").Where("subscription_orders.trade_no = top_ups.trade_no")
	if err := main.Model(&TopUp{}).Where("user_id = ? AND complete_time >= ? AND complete_time < ? AND status = ?", f.Viewer, f.From, f.Until, "success").
		Where("NOT EXISTS (?)", subscription).Limit(billingStatementLimit + 1).Find(&topups).Error; err != nil {
		return err
	}
	for _, top := range topups {
		row := BillingStatementRow{At: top.CompleteTime, Request: top.TradeNo, Kind: "topup", Account: "wallet"}
		if quota, structured, valid := organizationInvoiceTopUpCreditedQuota(top); structured && valid {
			row.Quota = &quota
		}
		if err := appendRow(row); err != nil {
			return err
		}
	}
	var redemptions []Redemption
	if err := main.Unscoped().Select("id,redeemed_time,quota").Where("used_user_id = ? AND status = ? AND redeemed_time >= ? AND redeemed_time < ?",
		f.Viewer, common.RedemptionCodeStatusUsed, f.From, f.Until).Limit(billingStatementLimit + 1).Find(&redemptions).Error; err != nil {
		return err
	}
	for _, redemption := range redemptions {
		row := BillingStatementRow{At: redemption.RedeemedTime, Request: fmt.Sprint(redemption.Id), Kind: "redemption", Account: "wallet"}
		if redemption.Quota > 0 && redemption.Quota <= common.MaxWalletQuota {
			row.Quota = &redemption.Quota
		}
		if err := appendRow(row); err != nil {
			return err
		}
	}
	var checkins []Checkin
	if err := main.Select("id,created_at,quota_awarded").Where("user_id = ? AND created_at >= ? AND created_at < ?",
		f.Viewer, f.From, f.Until).Limit(billingStatementLimit + 1).Find(&checkins).Error; err != nil {
		return err
	}
	for _, checkin := range checkins {
		row := BillingStatementRow{At: checkin.CreatedAt, Request: fmt.Sprint(checkin.Id), Kind: "checkin", Account: "wallet"}
		if quota := int64(checkin.QuotaAwarded); quota >= 0 && quota <= common.MaxWalletQuota {
			row.Quota = &quota
		}
		if err := appendRow(row); err != nil {
			return err
		}
	}

	var adjustments []ResellerQuotaAdjustment
	if err := main.Where("user_id = ? AND account_kind = ? AND occurred_at >= ? AND occurred_at < ?", f.Viewer, "customer", f.From, f.Until).
		Limit(billingStatementLimit + 1).Find(&adjustments).Error; err != nil {
		return err
	}
	for _, a := range adjustments {
		quota := a.After - a.Before
		row := BillingStatementRow{At: a.OccurredAt, Request: a.OperationID, Kind: "adjustment", Account: "wallet", Quota: &quota}
		if f.View == BillingStatementPlatform {
			row.walletAdjustment = &customerBillAdjustment{before: a.Before, after: a.After, mode: a.Mode, operator: a.OperatorID, key: fmt.Sprintf("reseller-adjustment-%d", a.ID)}
		}
		if err := appendRow(row); err != nil {
			return err
		}
	}
	var admin []UserQuotaAdjustment
	if err := main.Where("user_id = ? AND created_at >= ? AND created_at < ?", f.Viewer, f.From, f.Until).
		Limit(billingStatementLimit + 1).Find(&admin).Error; err != nil {
		return err
	}
	for _, a := range admin {
		row := BillingStatementRow{At: a.CreatedAt, Request: fmt.Sprint(a.Id), Kind: "adjustment", Account: "wallet", Quota: &a.DeltaQuota}
		if f.View == BillingStatementPlatform {
			row.walletAdjustment = &customerBillAdjustment{before: a.BalanceBefore, after: a.BalanceAfter, mode: a.Mode, operator: a.OperatorUserId, key: fmt.Sprintf("admin-adjustment-%d", a.Id)}
		}
		if err := appendRow(row); err != nil {
			return err
		}
	}
	var orders []SubscriptionOrder
	if err := main.Where("user_id = ? AND complete_time >= ? AND complete_time < ? AND status = ? AND payment_provider = ?", f.Viewer, f.From, f.Until, "success", PaymentProviderBalance).
		Limit(billingStatementLimit + 1).Find(&orders).Error; err != nil {
		return err
	}
	for _, order := range orders {
		row := BillingStatementRow{At: order.CompleteTime, Request: order.TradeNo, Kind: "subscription_purchase", Account: "wallet"}
		if order.ChargedQuota > 0 {
			quota := -order.ChargedQuota
			row.Quota = &quota
		}
		if err := appendRow(row); err != nil {
			return err
		}
	}
	return nil
}
