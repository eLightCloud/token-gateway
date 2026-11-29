package model

import (
	"strings"

	"github.com/QuantumNous/new-api/common"
	"gorm.io/gorm"
)

func directStatementTaskQuery(tx *gorm.DB, table, entity, requestColumn string, f BillingStatementFilter, taskLinks [][]any) *gorm.DB {
	request := tx.Table("reseller_requests").Select("1").
		Where("entity_type = ? AND entity_id = "+table+".id", entity)
	identity := tx.Table("reseller_identities").Select("1").Where("user_id = " + table + ".user_id")
	user := tx.Table("users").Select("1").
		Where("users.id = " + table + ".user_id AND (reseller_kind = '' OR reseller_kind IS NULL)")
	q := tx.Table(table).Where("invoice_expense_applied = ? AND invoice_expense_quota IS NOT NULL AND invoice_expense_source <> ''", true).
		Where("invoice_expense_confirmed_at >= ? AND invoice_expense_confirmed_at < ?", f.From, f.Until).
		Where("EXISTS (?) AND NOT EXISTS (?) AND NOT EXISTS (?)", user, request, identity).
		Limit(billingStatementLimit + 1)
	if f.Customer > 0 {
		q = q.Where(table+".user_id = ?", f.Customer)
	}
	if f.Channel > 0 {
		q = q.Where(table+".channel_id = ?", f.Channel)
	}
	if f.Request != "" {
		id := table + "." + requestColumn
		if len(taskLinks) == 0 {
			return q.Where(id+" = ?", f.Request)
		}
		q = q.Where("("+id+" = ? OR ("+table+".user_id, "+id+") IN ?)", f.Request, taskLinks)
	}
	return q
}

// Consume logs can link a relay request to a task submitted before the
// selected period. Only the persisted task establishes the amount and day.
func directStatementTaskLinks(logs *gorm.DB, f BillingStatementFilter) (map[billingStatementRequest]bool, [][]any, error) {
	if f.Request == "" {
		return nil, nil, nil
	}
	const linkLimit = 400 // Two bind parameters per link in the main database.
	query := logs.Model(&Log{}).Where("type = ? AND (request_id = ? OR upstream_request_id = ?)", LogTypeConsume, f.Request, f.Request).
		Where("other LIKE ?", `%"task_id"%`)
	if f.Customer > 0 {
		query = query.Where("user_id = ?", f.Customer)
	}
	var rows []Log
	if err := query.Select("user_id,request_id,upstream_request_id,other").Limit(linkLimit + 1).Find(&rows).Error; err != nil {
		return nil, nil, err
	}
	if len(rows) > linkLimit {
		return nil, nil, ErrBillingReadLimit
	}
	matched := make(map[billingStatementRequest]bool)
	var links [][]any
	for _, row := range rows {
		if row.RequestId != f.Request && row.UpstreamRequestId != f.Request {
			continue
		}
		var meta organizationInvoiceTaskLogMetadata
		if common.UnmarshalJsonStr(row.Other, &meta) != nil || meta.TaskId == "" {
			continue
		}
		key := billingStatementRequest{row.UserId, meta.TaskId}
		if !matched[key] {
			matched[key] = true
			links = append(links, []any{row.UserId, meta.TaskId})
		}
	}
	return matched, links, nil
}

func readDirectTaskStatement(tx, logs *gorm.DB, f BillingStatementFilter, result *BillingStatement, groups map[int]*BillingStatementTotal, known map[billingStatementRequest]bool, detail bool) error {
	matched, links, err := directStatementTaskLinks(logs, f)
	if err != nil {
		return err
	}
	add := func(e TaskInvoiceExpense, user, channel int, taskID, model string) {
		key := billingStatementRequest{user, taskID}
		if e.InvoiceExpenseQuota == nil || *e.InvoiceExpenseQuota < 0 || taskID == "" ||
			(f.Request != "" && f.Request != taskID && !matched[key]) || (f.Model != "" && f.Model != model) {
			return
		}
		if known[key] {
			return
		}
		known[key] = true
		if f.Ownership == "review" {
			return
		}
		g := statementGroup(groups, user)
		g.Records++
		row := BillingStatementRow{At: e.InvoiceExpenseConfirmedAt, Operation: e.InvoiceExpenseSource, Request: taskID, Customer: user, Channel: channel,
			Model: model, Kind: "settle", Ownership: "direct", Quota: e.InvoiceExpenseQuota}
		if strings.HasPrefix(e.InvoiceExpenseSource, "task-refund:") || strings.HasPrefix(e.InvoiceExpenseSource, "midjourney-refund:") || strings.HasPrefix(e.InvoiceExpenseSource, "legacy-midjourney-refund:") {
			// The task keeps its latest net. A later refund can replace the
			// first amount, so it cannot be split into consumption and refund.
			row.Kind = "net"
			g.RecordedNetOnly += *e.InvoiceExpenseQuota
			g.Review++
		} else {
			g.Confirmed += *e.InvoiceExpenseQuota
		}
		if !f.customerBill {
			g.CustomerDiscount.Observe(nil, *e.InvoiceExpenseQuota)
		}
		if f.View == BillingStatementSelf {
			row.Channel = 0
			row.Operation = ""
		}
		if detail {
			result.addRow(row)
		}
	}
	var tasks []Task
	if err := directStatementTaskQuery(tx, "tasks", TaskSettlementEntityTask, "task_id", f, links).
		Select("user_id,channel_id,task_id,properties,invoice_expense_quota,invoice_expense_confirmed_at,invoice_expense_source").Find(&tasks).Error; err != nil {
		return err
	}
	if len(tasks) > billingStatementLimit {
		return ErrBillingReadLimit
	}
	for _, task := range tasks {
		add(task.TaskInvoiceExpense, task.UserId, task.ChannelId, task.TaskID, task.Properties.OriginModelName)
	}
	var midjourney []Midjourney
	if err := directStatementTaskQuery(tx, "midjourneys", TaskSettlementEntityMidjourney, "mj_id", f, links).
		Select("user_id,channel_id,mj_id,action,invoice_expense_quota,invoice_expense_confirmed_at,invoice_expense_source").Find(&midjourney).Error; err != nil {
		return err
	}
	if len(midjourney)+len(tasks) > billingStatementLimit {
		return ErrBillingReadLimit
	}
	for _, task := range midjourney {
		add(task.TaskInvoiceExpense, task.UserId, task.ChannelId, task.MjId, "mj_"+strings.ToLower(task.Action))
	}
	return nil
}
