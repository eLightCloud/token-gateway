package model

import (
	"slices"

	"gorm.io/gorm"
)

func readWalletMovementStatement(main *gorm.DB, f BillingStatementFilter, appendRow func(BillingStatementRow) error, expectedLogs map[string]int64) (map[string]bool, error) {
	var movements []WalletMovement
	if err := main.Where("user_id = ? AND occurred_at >= ? AND occurred_at < ?", f.Viewer, f.From, f.Until).
		Limit(billingStatementLimit + 1).Find(&movements).Error; err != nil {
		return nil, err
	}
	if len(movements) > billingStatementLimit {
		return nil, ErrBillingReadLimit
	}
	verified := make(map[string]bool, len(movements))
	var claims map[string]CustomerBillIssuedCharge
	if f.customerBill {
		var requests []string
		for _, movement := range movements {
			if movement.RequestID != "" && movement.OperationID == "settle:"+movement.RequestID {
				requests = append(requests, movement.RequestID)
			}
		}
		var err error
		claims, err = readCustomerBillIssuedCharges(main, f.Viewer, requests)
		if err != nil {
			return nil, err
		}
	}
	for _, movement := range movements {
		verified[movement.OperationID] = true
		if expectedLogs != nil && movement.PersonalOperation == "" && movement.RequestID != "" && movement.OperationID == "settle:"+movement.RequestID {
			expectedLogs[movement.OperationID] = movement.OccurredAt
		}
		if movement.PersonalOperation != "" {
			verified[movement.PersonalOperation] = true
		}
		op := movement.OperationID
		if movement.PersonalOperation != "" {
			op = movement.PersonalOperation
		}
		row := BillingStatementRow{
			At: movement.OccurredAt, Operation: op, Request: walletMovementRequestID(movement.OperationID, movement.RequestID), Model: movement.Model,
			Kind: movement.Kind, Account: "wallet", Quota: &movement.Delta, walletBalanceAfter: movement.BalanceAfter,
		}
		if claim, ok := claims[movement.RequestID]; ok && claim.Historical && movement.OperationID == "settle:"+movement.RequestID {
			if movement.Delta != -claim.Quota {
				row.Kind, row.Quota, row.walletBalanceAfter = "review", nil, nil
			} else {
				row.At = claim.At
				if row.At != movement.OccurredAt {
					row.walletBalanceAfter = nil
				}
				if row.At < f.From || row.At >= f.Until {
					continue
				}
			}
		}
		if row.Quota != nil && *row.Quota == 0 {
			continue
		}
		if err := appendRow(row); err != nil {
			return nil, err
		}
	}
	return verified, nil
}

func verifyWalletLogMovements(main *gorm.DB, userID int, logs []Log, verified map[string]bool, settlementTimes map[string]int64) error {
	var keys []string
	for _, log := range logs {
		if op := log.BillingOperationId; op != nil && *op != "" && !verified[*op] {
			keys = append(keys, PersonalOperationID("wallet", *op))
		}
	}
	for batch := range slices.Chunk(keys, 250) {
		var movements []WalletMovement
		if err := main.Select("operation_id", "personal_operation", "request_id", "occurred_at").
			Where("id IN ? AND user_id = ?", batch, userID).Find(&movements).Error; err != nil {
			return err
		}
		for _, movement := range movements {
			verified[movement.OperationID] = true
			if settlementTimes != nil && movement.PersonalOperation == "" && movement.RequestID != "" &&
				movement.OperationID == "settle:"+movement.RequestID {
				settlementTimes[movement.OperationID] = movement.OccurredAt
			}
		}
	}
	return nil
}
