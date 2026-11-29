package model

import (
	"errors"
	"fmt"

	"gorm.io/gorm"
)

// SettleLegacyMidjourneyWallet commits both debits and the task's refund
// marker together. The wallet receipt also guards replay after a restart.
func SettleLegacyMidjourneyWallet(task *Midjourney, request string, tokenID int) (bool, error) {
	movement := WalletMovement{
		OperationID: fmt.Sprintf("legacy-midjourney-settle:%d", task.Id),
		RequestID:   request, UserID: task.UserId, Kind: "usage", Delta: -int64(task.Quota),
	}
	var stored Midjourney
	var applied bool
	var debitErr error
	err := DB.Transaction(func(tx *gorm.DB) error {
		if err := lockForUpdate(tx).Select("id", "user_id", "quota", "token_id", "billing_channel_id").First(&stored, task.Id).Error; err != nil {
			return err
		}
		if stored.UserId != task.UserId || stored.Quota != task.Quota {
			return ErrTaskSettlementJournalConflict
		}
		if replay, err := walletMovementReplayTx(tx, movement); replay || err != nil {
			return err
		}
		debitErr = tx.Transaction(func(tx *gorm.DB) error {
			if task.Quota != 0 {
				if err := adjustUserWalletInTx(tx, task.UserId, movement.Delta); err != nil {
					return err
				}
				if err := applyTaskSettlementTokenTx(tx, &TaskSettlementJournal{
					TokenId: tokenID, Delta: task.Quota, ApplyToken: tokenID > 0,
				}); err != nil {
					return err
				}
			}
			if err := tx.Model(&stored).Update("token_id", tokenID).Error; err != nil {
				return err
			}
			return recordWalletMovementTx(tx, movement)
		})
		if debitErr != nil {
			// The task is already persisted upstream. Clear its uncharged
			// reservation under the same lock so polling cannot refund it.
			stored.Quota, stored.TokenId, stored.BillingChannelId = 0, 0, 0
			return tx.Model(&stored).Select("quota", "token_id", "billing_channel_id").Updates(&stored).Error
		}
		stored.TokenId = tokenID
		applied = true
		return nil
	})
	if err != nil {
		return false, errors.Join(debitErr, err)
	}
	task.Quota, task.TokenId, task.BillingChannelId = stored.Quota, stored.TokenId, stored.BillingChannelId
	if applied {
		invalidateBillingBalanceCaches(task.UserId, tokenID, "wallet", tokenID > 0)
	}
	return applied, debitErr
}
