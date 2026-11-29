package model

import (
	"context"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/types"
)

// ReadCustomerBillWalletExpenseLog links wallet activity to a usage record.
// A reservation or a returned difference is a movement, not the total charge.
func ReadCustomerBillWalletExpenseLog(ctx context.Context, customer int, request, operation, kind string) (*Log, error) {
	if request == "" || operation == "" {
		return nil, nil
	}
	relayOperation := "settle:" + request
	main := DB.WithContext(ctx)
	switch kind {
	case "usage", "movement_return":
		// A delta can carry the canonical log operation, the personal
		// settlement receipt, or the legacy wallet operation.
		if operation == relayOperation || strings.HasPrefix(operation, "task-recalculate:") {
			return ReadCustomerBillExpenseLog(ctx, customer, request, operation, false)
		}
		if operation == "legacy-settle:"+request {
			break
		}
		var state ResellerRequest
		if err := main.Select("original_operation_id").
			Where("id = ? AND customer_user_id = ?", request, customer).Limit(1).Find(&state).Error; err != nil {
			return nil, err
		}
		if state.OriginalOperationID == operation {
			return ReadCustomerBillExpenseLog(ctx, customer, request, operation, false)
		}
		return nil, nil
	case "wallet_reserve":
		if operation != "preconsume:"+request && !strings.HasPrefix(operation, "wallet-reserve:"+request+":") {
			var receipt ResellerBillingReceipt
			if err := main.Select("operation_id", "fact", "wallet_user_id", "wallet_delta").
				Where("operation_id = ?", operation).Limit(1).Find(&receipt).Error; err != nil {
				return nil, err
			}
			var fact types.PersonalBillingFact
			if receipt.OperationID != operation || common.UnmarshalJsonStr(receipt.Fact, &fact) != nil ||
				fact.OperationID != operation || fact.UserID != customer || fact.RequestID != request ||
				(fact.Kind != "reserve" && fact.Kind != "pending") {
				return nil, nil
			}
			if receipt.WalletDelta == nil {
				if operation != PersonalOperationID(request, "preconsume") || fact.CustomerTarget <= 0 {
					return nil, nil
				}
			} else if receipt.WalletUserID == nil || *receipt.WalletUserID != customer || *receipt.WalletDelta >= 0 {
				return nil, nil
			}
			var state ResellerRequest
			if err := main.Select("original_operation_id").
				Where("id = ? AND customer_user_id = ?", request, customer).Limit(1).Find(&state).Error; err != nil {
				return nil, err
			}
			return ReadCustomerBillExpenseLog(ctx, customer, request, state.OriginalOperationID, false)
		}
	default:
		return nil, nil
	}
	var movement WalletMovement
	if err := main.Select("operation_id", "request_id", "kind").
		Where("id = ? AND user_id = ?", PersonalOperationID("wallet", operation), customer).Limit(1).Find(&movement).Error; err != nil {
		return nil, err
	}
	if movement.OperationID != operation || movement.RequestID != request || movement.Kind != kind {
		return nil, nil
	}
	return ReadCustomerBillExpenseLog(ctx, customer, request, relayOperation, false)
}
