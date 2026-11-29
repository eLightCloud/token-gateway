package model

import (
	"slices"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/types"
	"gorm.io/gorm"
)

// An original wallet reservation and settlement can supply their actual
// deltas when they are the only two operations of a completed request.
// Old receipt tables stored cumulative targets. Any additional operation or
// uncertain funding stays on the existing reconciliation path.
func readLegacyWalletReceiptMovements(main, logDB *gorm.DB, f BillingStatementFilter, logs []Log, verified map[string]bool, appendRow func(BillingStatementRow) error) error {
	if f.historicalWalletBefore == 0 {
		return nil
	}
	var candidates []Log
	for _, log := range logs {
		if log.CreatedAt < f.historicalWalletBefore && originalBillingConsumeLog(log) &&
			billingWalletSource(log) == "wallet" && !verified[*log.BillingOperationId] {
			candidates = append(candidates, log)
		}
	}
	for batch := range slices.Chunk(candidates, 250) {
		requests := make([]string, 0, len(batch))
		for _, log := range batch {
			requests = append(requests, log.RequestId)
		}
		var states []ResellerRequest
		if err := main.Where("id IN ? AND customer_user_id = ? AND state = ? AND version = ? AND entity_id = 0",
			requests, f.Viewer, "settled", 2).Find(&states).Error; err != nil {
			return err
		}
		if len(states) == 0 {
			continue
		}
		byRequest := make(map[string]ResellerRequest, len(states))
		keys := make([]string, 0, 2*len(states))
		requests = requests[:0]
		for _, state := range states {
			operation := PersonalOperationID(state.ID, "settle:"+state.ID)
			if state.OriginalOperationID != operation || state.CustomerQuota == nil {
				continue
			}
			byRequest[state.ID] = state
			requests = append(requests, state.ID)
			keys = append(keys, operation, PersonalOperationID(state.ID, "preconsume"))
		}
		if len(keys) == 0 {
			continue
		}
		logsByOperation := make(map[string]Log, len(batch))
		operations := make([]string, 0, len(batch))
		for _, log := range batch {
			if _, ok := byRequest[log.RequestId]; !ok {
				continue
			}
			op := *log.BillingOperationId
			logsByOperation[op] = log
			operations = append(operations, op)
		}
		duplicates, err := duplicateBillingLogOperations(logDB.Model(&Log{}), operations)
		if err != nil {
			return err
		}
		conflicting, err := customerBillConflictingLogDeliveries(logDB, logsByOperation, duplicates)
		if err != nil {
			return err
		}
		var claims map[string]CustomerBillIssuedCharge
		if f.customerBill {
			var err error
			claims, err = readCustomerBillIssuedCharges(main, f.Viewer, requests)
			if err != nil {
				return err
			}
		}
		var fundingIDs []string
		if err := main.Model(&ResellerFundingSnapshot{}).Where("request_id IN ? AND billing_source = ?", requests, "wallet").
			Pluck("request_id", &fundingIDs).Error; err != nil {
			return err
		}
		wallet := make(map[string]bool, len(fundingIDs))
		for _, id := range fundingIDs {
			wallet[id] = true
		}
		var receipts []ResellerBillingReceipt
		if err := main.Where("operation_id IN ? AND wallet_delta IS NULL", keys).Find(&receipts).Error; err != nil {
			return err
		}
		byOperation := make(map[string]ResellerBillingReceipt, len(receipts))
		for _, receipt := range receipts {
			byOperation[receipt.OperationID] = receipt
		}
		for _, log := range batch {
			state, ok := byRequest[log.RequestId]
			if !ok || !wallet[log.RequestId] || conflicting[*log.BillingOperationId] || verified[*log.BillingOperationId] || *state.CustomerQuota != int64(log.Quota) {
				continue
			}
			reserve, reserved := byOperation[PersonalOperationID(log.RequestId, "preconsume")]
			settle, settled := byOperation[state.OriginalOperationID]
			if !reserved || !settled || reserve.OccurredAt > settle.OccurredAt || settle.OccurredAt != log.CreatedAt ||
				reserve.OccurredAt < f.From {
				continue
			}
			var initial, final types.PersonalBillingFact
			if common.UnmarshalJsonStr(reserve.Fact, &initial) != nil || common.UnmarshalJsonStr(settle.Fact, &final) != nil ||
				initial.Kind != "reserve" || final.Kind != "settle" || initial.RequestID != log.RequestId || final.RequestID != log.RequestId ||
				initial.OperationID != reserve.OperationID || final.OperationID != settle.OperationID ||
				initial.UserID != f.Viewer || final.UserID != f.Viewer || initial.AgentUserID != state.AgentUserID ||
				final.AgentUserID != state.AgentUserID || initial.CustomerTarget < 0 || initial.CustomerTarget > int64(common.MaxQuota) ||
				final.CustomerTarget != int64(log.Quota) {
				continue
			}
			// An already issued historical net amount owns its original booking.
			// Leave a conflict visible whenever the recovered actual movements
			// would change that issued assignment.
			if claim, exists := claims[log.RequestId]; exists && claim.Historical {
				continue
			}
			for _, row := range []struct {
				receipt ResellerBillingReceipt
				kind    string
				delta   int64
			}{{reserve, "wallet_reserve", -initial.CustomerTarget}, {settle, "usage", initial.CustomerTarget - final.CustomerTarget}} {
				if row.delta == 0 {
					continue
				}
				kind := row.kind
				if row.delta > 0 {
					kind = "movement_return"
				}
				if err := appendRow(BillingStatementRow{At: row.receipt.OccurredAt, Operation: row.receipt.OperationID,
					Request: log.RequestId, Model: log.ModelName, Kind: kind, Account: "wallet", Quota: &row.delta}); err != nil {
					return err
				}
			}
			verified[*log.BillingOperationId] = true
		}
	}
	return nil
}
