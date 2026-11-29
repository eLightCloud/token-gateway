package service

import (
	"context"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
)

const VerificationScopePlatformWalletRefund = "billing.wallet_refund.approve"

func bindPlatformWalletRefundVerification(context []byte, fieldCount int) (model.PlatformWalletRefundInput, error) {
	var input model.PlatformWalletRefundInput
	if fieldCount != 5 || common.Unmarshal(context, &input) != nil || input.Normalize() != nil || input.RequestVersion < 1 {
		return input, ErrVerificationContextInvalid
	}
	return input, nil
}

func ApprovePlatformWalletRefund(ctx context.Context, actor int, input model.PlatformWalletRefundInput) (*model.PlatformWalletRefund, bool, error) {
	approval, journal, err := model.ApprovePlatformWalletRefund(actor, input)
	if err != nil || journal == nil {
		return approval, false, err
	}
	// A failed log write has its own durable recovery. The approval and money
	// already committed and the customer's wallet statement can show it now.
	logPending := applyPersistedTaskSettlementJournal(ctx, journal) != nil
	return approval, logPending, nil
}
