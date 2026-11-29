package model

import (
	"context"
	"strconv"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/types"
	"gorm.io/gorm"
)

// ReadCustomerBillExpenseLog resolves a bill operation without recalculating the
// bill or relying on display IDs from the log table. Refunds point to the
// original charge, which can precede the selected billing period.
func ReadCustomerBillExpenseLog(ctx context.Context, customer int, request, operation string, refund bool) (*Log, error) {
	if request == "" || operation == "" {
		return nil, nil
	}
	main := DB.WithContext(ctx)
	logs := LOG_DB.WithContext(ctx).Where("user_id = ?", customer)
	relayOperation := "settle:" + request
	operations := []string{operation}
	var state ResellerRequest
	if refund || operation != relayOperation {
		if err := main.Select("id, customer_user_id, agent_user_id, original_operation_id, entity_id").
			Where("id = ? AND customer_user_id = ?", request, customer).Limit(1).Find(&state).Error; err != nil {
			return nil, err
		}
		if refund {
			if state.ID != request || state.OriginalOperationID == "" || state.OriginalOperationID == operation {
				return nil, nil
			}
			matches, err := customerBillRefundMatches(main, state, operation)
			if err != nil || !matches {
				return nil, err
			}
			operation = state.OriginalOperationID
			operations[0] = operation
		}
		if operation == state.OriginalOperationID && operation == PersonalOperationID(request, relayOperation) {
			operations = append(operations, relayOperation)
		}
	}
	if state.EntityID > 0 {
		legacyOperation := "task-recalculate:" + strconv.FormatInt(state.EntityID, 10)
		if operation == PersonalOperationID(request, legacyOperation) {
			operations = append(operations, "task-recalculate:"+operation, legacyOperation)
		}
	}
	for _, logOperation := range operations {
		query := logs.Session(&gorm.Session{}).Where("billing_operation_id = ?", logOperation)
		// A task's confirmed total can be lower than its reservation. The
		// settlement log then records the difference as a refund.
		if strings.HasPrefix(logOperation, "task-recalculate:") {
			query = query.Where("type IN ?", []int{LogTypeConsume, LogTypeRefund})
		} else {
			query = query.Where("type = ?", LogTypeConsume)
		}
		var rows []*Log
		if err := query.Limit(2).Find(&rows).Error; err != nil {
			return nil, err
		}
		if len(rows) > 1 {
			return nil, nil
		}
		if len(rows) == 1 {
			log := rows[0]
			if log.BillingOperationId == nil || *log.BillingOperationId != logOperation {
				return nil, nil
			}
			if log.RequestId != request {
				var task organizationInvoiceTaskLogMetadata
				if common.UnmarshalJsonStr(log.Other, &task) != nil || task.TaskId != request {
					return nil, nil
				}
			}
			return finishCustomerBillExpenseLog(main, log)
		}
	}
	if refund || state.OriginalOperationID != "" || operation == relayOperation {
		return nil, nil
	}
	log, err := readCustomerBillTaskExpenseLog(main, logs, customer, request, operation)
	if err != nil || log == nil {
		return nil, err
	}
	return finishCustomerBillExpenseLog(main, log)
}

// Direct customers project refunds from receipts. Agent customer bills use
// the ledger event, which also records the precise original operation.
func customerBillRefundMatches(main *gorm.DB, state ResellerRequest, operation string) (bool, error) {
	if state.AgentUserID > 0 {
		var event ResellerEvent
		err := main.Select("operation_id, request_id, original_operation_id").
			Where("operation_id = ? AND customer_user_id = ? AND agent_user_id = ? AND kind = ?",
				operation, state.CustomerUserID, state.AgentUserID, "refund").
			Limit(1).Find(&event).Error
		return event.OperationID == operation && event.RequestID == state.ID &&
			event.OriginalOperationID == state.OriginalOperationID, err
	}
	var receipt ResellerBillingReceipt
	if err := main.Select("operation_id, fact").Where("operation_id = ?", operation).
		Limit(1).Find(&receipt).Error; err != nil || receipt.OperationID != operation {
		return false, err
	}
	var fact types.PersonalBillingFact
	if err := common.UnmarshalJsonStr(receipt.Fact, &fact); err != nil {
		return false, err
	}
	return fact.OperationID == operation && fact.RequestID == state.ID && fact.Kind == "refund" &&
		fact.UserID == state.CustomerUserID && fact.AgentUserID == 0, nil
}

// Fixed-price tasks can be confirmed without a new log. The task's persisted
// expense proves which submission the bill refers to in this case.
func readCustomerBillTaskExpenseLog(main, logs *gorm.DB, customer int, taskID, operation string) (*Log, error) {
	var tasks []Task
	if err := main.Select("created_at, invoice_origin_at, invoice_expense_quota, invoice_expense_source").
		Where("user_id = ? AND task_id = ? AND invoice_expense_source = ? AND invoice_expense_applied = ? AND invoice_expense_quota IS NOT NULL", customer, taskID, operation, true).
		Limit(2).Find(&tasks).Error; err != nil {
		return nil, err
	}
	var midjourney []Midjourney
	if err := main.Select("submit_time, invoice_origin_at, invoice_expense_quota, invoice_expense_source").
		Where("user_id = ? AND mj_id = ? AND invoice_expense_source = ? AND invoice_expense_applied = ? AND invoice_expense_quota IS NOT NULL", customer, taskID, operation, true).
		Limit(2).Find(&midjourney).Error; err != nil {
		return nil, err
	}
	if len(tasks)+len(midjourney) != 1 {
		return nil, nil
	}

	var expense TaskInvoiceExpense
	var submittedAt int64
	if len(tasks) == 1 {
		expense, submittedAt = tasks[0].TaskInvoiceExpense, tasks[0].CreatedAt
	} else {
		expense, submittedAt = midjourney[0].TaskInvoiceExpense, midjourney[0].SubmitTime/1000
	}
	if expense.InvoiceExpenseSource != operation {
		return nil, nil
	}
	if expense.InvoiceOriginAt > 0 {
		submittedAt = expense.InvoiceOriginAt
	}
	encoded, err := common.Marshal(taskID)
	if err != nil {
		return nil, err
	}

	// LIKE is only a bounded candidate filter. The exact task ID and phase
	// are verified after decoding, including on a separate ClickHouse store.
	const candidateLimit = 32
	var candidates []*Log
	query := logs.Session(&gorm.Session{}).
		Where("type = ? AND created_at >= ? AND quota = ? AND other LIKE ?",
			LogTypeConsume, submittedAt, *expense.InvoiceExpenseQuota, "%"+string(encoded)+"%")
	if err := query.Limit(candidateLimit + 1).Find(&candidates).Error; err != nil {
		return nil, err
	}
	if len(candidates) > candidateLimit {
		return nil, nil
	}
	var final, submission []*Log
	for _, log := range candidates {
		var task organizationInvoiceTaskLogMetadata
		if common.UnmarshalJsonStr(log.Other, &task) != nil || task.TaskId != taskID {
			continue
		}
		switch {
		case task.BillingStage == "final" || task.ActualQuota != nil:
			final = append(final, log)
		case task.BillingStage == "" || task.BillingStage == "reservation":
			submission = append(submission, log)
		}
	}
	if len(final) == 1 {
		return final[0], nil
	}
	if len(final) == 0 && len(submission) == 1 {
		return submission[0], nil
	}
	return nil, nil
}

func finishCustomerBillExpenseLog(main *gorm.DB, log *Log) (*Log, error) {
	if log.ChannelId > 0 {
		var channel Channel
		if err := main.Select("name").Where("id = ?", log.ChannelId).Limit(1).Find(&channel).Error; err != nil {
			return nil, err
		}
		log.ChannelName = channel.Name
	}
	FormatRootLogs([]*Log{log})
	return log, nil
}
