package model

import (
	"slices"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/types"
	"gorm.io/gorm"
)

// Ledger ownership is looked up by request rather than by report period.
// October's log can be linked to an original settlement posted in November.
func customerBillOriginalReceipts(tx *gorm.DB, customer int, requests []string) (map[string]int64, error) {
	settled := make(map[string]int64)
	if len(requests) == 0 {
		return settled, nil
	}
	var states []ResellerRequest
	if err := tx.Select("id", "original_operation_id").Where("customer_user_id = ? AND agent_user_id = 0 AND id IN ?", customer, requests).
		Where("original_operation_id <> ''").Find(&states).Error; err != nil {
		return nil, err
	}
	if len(states) == 0 {
		return settled, nil
	}
	keys := make([]string, 0, len(states))
	for _, state := range states {
		keys = append(keys, state.OriginalOperationID)
	}
	var rows []ResellerBillingReceipt
	if err := tx.Select("operation_id", "fact").Where("operation_id IN ?", keys).Find(&rows).Error; err != nil {
		return nil, err
	}
	byKey := make(map[string]types.PersonalBillingFact, len(rows))
	for _, row := range rows {
		var fact types.PersonalBillingFact
		if err := common.UnmarshalJsonStr(row.Fact, &fact); err != nil {
			return nil, err
		}
		if fact.UserID == customer && fact.AgentUserID == 0 && fact.Kind == "settle" && fact.CustomerTarget >= 0 {
			byKey[row.OperationID] = fact
		}
	}
	for _, state := range states {
		if fact, exists := byKey[state.OriginalOperationID]; exists && fact.RequestID == state.ID {
			settled[state.ID] = fact.CustomerTarget
		}
	}
	return settled, nil
}

type customerBillLogRead struct {
	rows            []Log
	settlementTimes map[string]int64
}

// Prior settlement logs can precede the wallet proof window. Retrieve only
// exact operations for movements already in that proof, never a wider time scan.
func appendCustomerBillPriorSettlementLogs(logs *gorm.DB, f BillingStatementFilter, rows []Log, operations map[string]int64) ([]Log, error) {
	keys := make([]string, 0, len(operations))
	for operation := range operations {
		keys = append(keys, operation)
	}
	slices.Sort(keys)
	for batch := range slices.Chunk(keys, 250) {
		var earlier []Log
		remaining := billingStatementLimit - len(rows)
		err := excludeLegacyBillingDiagnostics(logs.Model(&Log{})).
			Select(tokenBillDiscountColumns+",billing_source,use_time,prompt_tokens,completion_tokens").
			Where("user_id = ? AND created_at < ? AND type = ? AND billing_operation_id IN ?", f.Viewer, f.From, LogTypeConsume, batch).
			Limit(remaining + 1).Find(&earlier).Error
		if err != nil {
			return nil, err
		}
		if len(earlier) > remaining {
			return nil, ErrBillingReadLimit
		}
		for _, log := range earlier {
			if originalBillingConsumeLog(log) && billingWalletSource(log) == "wallet" {
				rows = append(rows, log)
				delete(operations, *log.BillingOperationId)
			}
		}
	}
	return rows, nil
}
