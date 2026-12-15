package model

import (
	"context"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/types"
	"gorm.io/gorm"
)

// Preserve deleted customers and the current account labels without loading
// credentials or other user profile fields.
func monthlyBillUsers(tx *gorm.DB) (map[int]MonthlyBillUser, map[int]bool, error) {
	rows, err := tx.Table("users").
		Select("users.id, COALESCE(users.username, ''), COALESCE(users.display_name, ''), users.role, COALESCE(users.reseller_kind, ''), COALESCE(i.kind, ''), i.user_id IS NULL").
		Joins("LEFT JOIN reseller_identities AS i ON i.user_id = users.id").Rows()
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	users := make(map[int]MonthlyBillUser)
	ordinary := make(map[int]bool)
	for rows.Next() {
		var id, role int
		var kind, identity string
		var noIdentity bool
		var user MonthlyBillUser
		if err := rows.Scan(&id, &user.Username, &user.DisplayName, &role, &kind, &identity, &noIdentity); err != nil {
			return nil, nil, err
		}
		ordinary[id] = noIdentity && kind == ""
		switch {
		case kind == "agent" || identity == "agent":
			user.Kind = "代理"
		case role != common.RoleCommonUser:
			user.Kind = "管理账号"
		case kind == "agent_customer" || identity == "agent_customer":
			user.Kind = "代理客户"
		default:
			user.Kind = "直属客户"
		}
		users[id] = user
	}
	return users, ordinary, rows.Err()
}

// Keep historical logs visible even where a charge cannot be confirmed.
// Refunds remain separate and never confirm an additional consumption.
func streamMonthlyCustomerBill(ctx context.Context, main, logs *gorm.DB, from, until int64, begin func(MonthlyBillCatalog) error, emit func(MonthlyBillRow) error) error {
	cleared, err := channelBillCoverage(main, common.GetTimestamp(), false)
	if err != nil {
		return err
	}
	unit, err := channelBillUnit()
	if err != nil {
		return err
	}
	users, ordinary, err := monthlyBillUsers(main)
	if err != nil {
		return err
	}
	if err := begin(MonthlyBillCatalog{Users: users, Until: until, Limited: from < cleared || !common.LogConsumeEnabled}); err != nil {
		return err
	}
	filter := TokenBillFilters{Perspective: TokenBillPerspectiveCustomer, StartTimestamp: from, EndTimestamp: until}
	base, err := tokenBillQueryOn(main, logs, filter)
	if err != nil {
		return err
	}
	base = base.Select("id, created_at, type, COALESCE(user_id,0), COALESCE(model_name,''), COALESCE(request_id,''), COALESCE(prompt_tokens,0), COALESCE(completion_tokens,0), COALESCE(quota,0), COALESCE(billing_operation_id,''), COALESCE(billing_source,''), COALESCE(other,'')")
	// Shared connections must finish each result set before checking the
	// receipts. A separate store can stream directly, notably ClickHouse
	// where id can be zero and (created_at,request_id) can have ties.
	const batchSize = 800
	batch := make([]MonthlyBillRow, 0, batchSize)
	var afterAt, afterID int64
	for {
		query := base.Session(&gorm.Session{})
		if common.UsingLogDatabase(common.DatabaseTypeClickHouse) {
			query = query.Order("created_at, request_id")
		} else {
			query = applyOrganizationLogKeyset(query, afterAt, afterID, false).Order("created_at, id").Limit(batchSize)
		}
		rows, err := query.Rows()
		if err != nil {
			return err
		}
		for rows.Next() {
			if len(batch) == batchSize {
				if err := emitMonthlyCustomerBatch(ctx, main, from, until, batch, emit); err != nil {
					rows.Close()
					return err
				}
				batch = batch[:0]
			}
			var kind int
			var operation string
			var log Log
			row := MonthlyBillRow{QuotaPerUSD: unit, Status: "待核对"}
			if err := rows.Scan(&row.ID, &row.At, &kind, &row.UserID, &row.Model, &row.Request, &row.Prompt, &row.Completion, &row.Quota, &operation, &log.BillingSource, &log.Other); err != nil {
				rows.Close()
				return err
			}
			if kind == LogTypeRefund {
				row.Refund, row.Status = true, "退款日志"
			} else if ordinary[row.UserID] && row.Request != "" && operation == "settle:"+row.Request && row.Quota >= 0 {
				var meta organizationInvoiceTaskLogMetadata
				if strings.HasPrefix(strings.TrimSpace(log.Other), "{") && common.UnmarshalJsonStr(log.Other, &meta) == nil &&
					!meta.IsTask && meta.TaskId == "" && meta.BillingStage == "" {
					if source := billingWalletSource(log); source == "wallet" || source == "subscription" {
						row.Status = "结算日志"
					}
				}
			}
			batch = append(batch, row)
			afterAt, afterID = row.At, row.ID
		}
		if err := rows.Err(); err != nil {
			return err
		}
		if err := emitMonthlyCustomerBatch(ctx, main, from, until, batch, emit); err != nil {
			return err
		}
		if len(batch) < batchSize || common.UsingLogDatabase(common.DatabaseTypeClickHouse) {
			return ctx.Err()
		}
		batch = batch[:0]
	}
}

// Resolve receipts by their indexed original operation, never a text search
// over every JSON fact. Matching an identity without a consistent settlement
// suppresses the weaker log-only fallback.
func emitMonthlyCustomerBatch(ctx context.Context, tx *gorm.DB, from, until int64, batch []MonthlyBillRow, emit func(MonthlyBillRow) error) error {
	requests := make([]string, 0, len(batch))
	for _, row := range batch {
		if !row.Refund && row.Request != "" {
			requests = append(requests, row.Request)
		}
	}
	type confirmation struct {
		status string
		quota  int64
	}
	known := make(map[billingStatementRequest]confirmation)
	if len(requests) > 0 {
		var receipts []struct {
			ID, OriginalOperationID, Fact string
			CustomerUserID                int
		}
		if err := tx.Table("reseller_requests AS r").
			Select("r.id, r.customer_user_id, r.original_operation_id, receipt.fact").
			Joins("LEFT JOIN reseller_billing_receipts AS receipt ON receipt.operation_id = r.original_operation_id AND receipt.occurred_at >= ? AND receipt.occurred_at < ?", from, until).
			Where("r.agent_user_id = ? AND r.id IN ?", 0, requests).Scan(&receipts).Error; err != nil {
			return err
		}
		for _, r := range receipts {
			key := billingStatementRequest{User: r.CustomerUserID, ID: r.ID}
			known[key] = confirmation{}
			var fact types.PersonalBillingFact
			if common.UnmarshalJsonStr(r.Fact, &fact) == nil && fact.Kind == "settle" && fact.AgentUserID == 0 &&
				fact.UserID == key.User && fact.RequestID == key.ID && fact.OperationID == r.OriginalOperationID && fact.CustomerTarget >= 0 {
				known[key] = confirmation{status: "结算凭据", quota: fact.CustomerTarget}
			}
		}
		var events []ResellerEvent
		if err := tx.Select("customer_user_id, request_id, kind, occurred_at, customer_target").
			Where("request_id IN ?", requests).Order("id").Find(&events).Error; err != nil {
			return err
		}
		for _, e := range events {
			key := billingStatementRequest{User: e.CustomerUserID, ID: e.RequestID}
			if e.Kind == "settle" && e.OccurredAt >= from && e.OccurredAt < until && e.CustomerTarget >= 0 {
				known[key] = confirmation{status: "代理结算", quota: e.CustomerTarget}
			} else if _, ok := known[key]; !ok {
				known[key] = confirmation{}
			}
		}
	}
	for _, row := range batch {
		if err := ctx.Err(); err != nil {
			return err
		}
		if evidence, ok := known[billingStatementRequest{User: row.UserID, ID: row.Request}]; ok && !row.Refund {
			row.Status = "待核对"
			if evidence.status != "" && evidence.quota == row.Quota {
				row.Status = evidence.status
			}
		}
		if err := emit(row); err != nil {
			return err
		}
	}
	return nil
}
