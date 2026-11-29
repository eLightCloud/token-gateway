package model

import (
	"fmt"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"gorm.io/gorm"
)

// The opening grant and invitee reward belong to the account creation transaction
// on both password and OAuth registration paths.
func createUserWithWalletGrant(tx *gorm.DB, user *User, inviterID int) error {
	opening := user.Quota
	if err := tx.Create(user).Error; err != nil {
		return err
	}
	if opening > 0 {
		if err := recordWalletMovementTx(tx, WalletMovement{
			OperationID: fmt.Sprintf("signup-grant:%d", user.Id), UserID: user.Id,
			Kind: "signup_grant", Delta: opening,
		}); err != nil {
			return err
		}
	}
	if inviterID == 0 || !operation_setting.IsPaymentComplianceConfirmed() || common.QuotaForInvitee <= 0 {
		return nil
	}
	reward := int64(common.QuotaForInvitee)
	if err := adjustUserWalletInTx(tx, user.Id, reward); err != nil {
		return err
	}
	return recordWalletMovementTx(tx, WalletMovement{
		OperationID: fmt.Sprintf("invitee-grant:%d", user.Id), UserID: user.Id,
		Kind: "invitee_grant", Delta: reward,
	})
}
