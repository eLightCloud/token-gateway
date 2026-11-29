package model

import (
	"slices"
	"time"

	"github.com/QuantumNous/new-api/common"
	"gorm.io/gorm"
)

func customerBillHistoricalWalletBefore(asOf int64) int64 {
	now := time.Unix(asOf, 0).In(organizationInvoiceLocation)
	return time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location()).Unix()
}

// These logs are candidates only. The wallet projection must reconcile their
// sum with independent balance evidence before treating them as movements.
func customerBillHistoricalWalletDebits(main, logs *gorm.DB, f BillingStatementFilter, rows []Log, verified map[string]bool) (map[string]customerBillHistoricalDebit, error) {
	if f.historicalWalletBefore == 0 {
		return nil, nil
	}
	type candidate struct {
		customerBillHistoricalDebit
		receipt string
	}
	var candidates []candidate
	var operations []string
	candidateLogs := make(map[string]Log)
	for _, row := range rows {
		if row.CreatedAt >= f.historicalWalletBefore || !originalBillingConsumeLog(row) ||
			verified[*row.BillingOperationId] || row.Quota > common.MaxQuota || billingWalletSource(row) != "wallet" ||
			row.UseTime < 0 || int64(row.UseTime) >= row.CreatedAt-customerBillHistoricalWalletBefore(row.CreatedAt) {
			continue
		}
		var metadata organizationInvoiceTaskLogMetadata
		if common.UnmarshalJsonStr(row.Other, &metadata) != nil || metadata.IsTask || metadata.TaskId != "" || metadata.BillingStage != "" {
			continue
		}
		operation := *row.BillingOperationId
		if _, exists := candidateLogs[operation]; exists {
			continue
		}
		candidateLogs[operation] = row
		candidates = append(candidates, candidate{
			customerBillHistoricalDebit{LogID: int64(row.Id), At: row.CreatedAt, Request: row.RequestId, Operation: operation, Delta: -int64(row.Quota)},
			PersonalOperationID(row.RequestId, operation),
		})
		operations = append(operations, operation)
	}
	if len(candidates) == 0 {
		return nil, nil
	}
	identity, err := GetResellerIdentity(main, f.Viewer)
	if err != nil || identity != nil {
		return nil, err
	}
	duplicates, err := duplicateBillingLogOperations(logs.Model(&Log{}), operations)
	if err != nil {
		return nil, err
	}
	conflicting, err := customerBillConflictingLogDeliveries(logs, candidateLogs, duplicates)
	if err != nil {
		return nil, err
	}

	debits := make(map[string]customerBillHistoricalDebit, len(candidates))
	for batch := range slices.Chunk(candidates, 250) {
		requests := make([]string, 0, len(batch))
		logOperations := make([]string, 0, len(batch))
		receiptIDs := make([]string, 0, 2*len(batch))
		for _, candidate := range batch {
			requests = append(requests, candidate.Request)
			logOperations = append(logOperations, candidate.Operation)
			receiptIDs = append(receiptIDs, candidate.Operation, candidate.receipt)
		}
		// Bound the lookups by primary key, without the report's date filter:
		// a request can reserve or settle on the other side of the cutoff.
		var existingRequests []string
		if err := main.Model(&ResellerRequest{}).Where("id IN ?", requests).Pluck("id", &existingRequests).Error; err != nil {
			return nil, err
		}
		var existingReceipts []string
		if err := main.Model(&ResellerBillingReceipt{}).Where("operation_id IN ?", receiptIDs).Pluck("operation_id", &existingReceipts).Error; err != nil {
			return nil, err
		}
		var journals []TaskSettlementJournal
		if err := main.Select("request_id", "operation", "billing_source", "applied", "entity_type", "personal_fact",
			"user_id", "expected_quota", "final_quota", "delta").Where("request_id IN ?", logOperations).Find(&journals).Error; err != nil {
			return nil, err
		}
		blocked := make(map[string]bool, len(existingRequests)+len(existingReceipts)+len(journals))
		for _, key := range existingRequests {
			blocked[key] = true
		}
		for _, key := range existingReceipts {
			blocked[key] = true
		}
		for _, journal := range journals {
			log := candidateLogs[journal.RequestId]
			if !journal.Applied || journal.UserId != f.Viewer || journal.Operation != TaskSettlementOperationSettle ||
				journal.BillingSource != "wallet" || journal.EntityType != "" || journal.PersonalFact != "" ||
				journal.ExpectedQuota != 0 || journal.Delta != log.Quota || journal.FinalQuota != log.Quota {
				blocked[journal.RequestId] = true
			}
		}
		for _, candidate := range batch {
			if !conflicting[candidate.Operation] && !blocked[candidate.Request] &&
				!blocked[candidate.Operation] && !blocked[candidate.receipt] {
				debit := candidate.customerBillHistoricalDebit
				debit.LogID = int64(candidateLogs[candidate.Operation].Id)
				debits[candidate.Operation] = debit
			}
		}
	}
	return debits, nil
}

func customerBillConflictingLogDeliveries(logs *gorm.DB, candidates map[string]Log, duplicates map[string]bool) (map[string]bool, error) {
	if len(duplicates) == 0 {
		return nil, nil
	}
	keys := make([]string, 0, len(duplicates))
	for key := range duplicates {
		keys = append(keys, key)
	}
	conflicting := make(map[string]bool)
	for batch := range slices.Chunk(keys, 250) {
		var deliveries []Log
		if err := logs.Model(&Log{}).
			Select("id,user_id,billing_operation_id,request_id,created_at,type,quota,use_time,billing_source,model_name,other").
			Where("billing_operation_id IN ?", batch).Limit(billingStatementLimit + 1).Find(&deliveries).Error; err != nil {
			return nil, err
		}
		if len(deliveries) > billingStatementLimit {
			return nil, ErrBillingReadLimit
		}
		for _, row := range deliveries {
			key := *row.BillingOperationId
			source := candidates[key]
			if row.UserId != source.UserId || row.RequestId != source.RequestId || row.CreatedAt != source.CreatedAt ||
				row.Type != source.Type || row.Quota != source.Quota || row.UseTime != source.UseTime ||
				row.BillingSource != source.BillingSource || row.ModelName != source.ModelName || row.Other != source.Other {
				conflicting[key] = true
				continue
			}
			if row.Id < source.Id {
				source.Id = row.Id
				candidates[key] = source
			}
		}
	}
	return conflicting, nil
}

func reconcileHistoricalWalletSpan(seconds []customerBillWalletSecond, balances []customerBillWalletBalance, left, right *int64, start, end customerBillBalanceSource, rightIsAdjustment bool) {
	first, last := -1, -1
	for i, second := range seconds {
		if second.historical {
			if first < 0 {
				first = i
			}
			last = i
		}
	}
	if first < 0 {
		reconcileCustomerBillWalletSpan(seconds, balances, left, right)
		return
	}
	if left != nil && right != nil {
		reconcileCustomerBillWalletSpan(seconds, balances, left, right)
		if balances[len(seconds)].known {
			proof := &customerBillDebitProof{Start: start, End: end}
			for i := first; i <= last; i++ {
				if seconds[i].historical {
					seconds[i].historicalProof = proof
				}
			}
			return
		}
	}
	// An unproved debit remains a gap. Preserve balances that can be
	// proved outside the gaps without using the unproved amounts.
	reconcileCustomerBillWalletSpan(seconds[:first], balances[:first+1], left, nil)
	if rightIsAdjustment {
		reconcileCustomerBillWalletSpan(seconds[last+1:], balances[last+1:], nil, right)
	}
}
