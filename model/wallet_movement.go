package model

import (
	"strings"

	"github.com/QuantumNous/new-api/common"
	"gorm.io/gorm"
)

// WalletMovement records a committed change in users.quota. A zero settlement
// links its consumption log to an earlier reservation without booking it twice.
type WalletMovement struct {
	ID                string `gorm:"size:64;primaryKey"`
	OperationID       string `gorm:"size:160;not null"`
	PersonalOperation string `gorm:"size:64"`
	UserID            int    `gorm:"not null;index:idx_wallet_movement_user_time,priority:1"`
	OccurredAt        int64  `gorm:"not null;index:idx_wallet_movement_user_time,priority:2"`
	RequestID         string `gorm:"size:128"`
	Model             string `gorm:"type:text"`
	Kind              string `gorm:"size:32;not null"`
	Delta             int64  `gorm:"type:bigint;not null"`
	BalanceAfter      *int64 `gorm:"type:bigint"`
}

func walletMovementReplayTx(tx *gorm.DB, movement WalletMovement) (bool, error) {
	if movement.OperationID == "" {
		return false, nil
	}
	var stored WalletMovement
	result := tx.Limit(1).Where("id = ?", PersonalOperationID("wallet", movement.OperationID)).Find(&stored)
	if result.Error != nil || result.RowsAffected == 0 {
		return false, result.Error
	}
	if stored.UserID != movement.UserID || stored.Delta != movement.Delta ||
		stored.Kind != movement.Kind || stored.OperationID != movement.OperationID ||
		stored.PersonalOperation != movement.PersonalOperation {
		return false, ErrTaskSettlementJournalConflict
	}
	return true, nil
}

// recordWalletMovementTx runs after the balance UPDATE in the same transaction.
// The unique operation key rolls back a concurrent duplicate with its balance change.
func recordWalletMovementTx(tx *gorm.DB, movement WalletMovement) error {
	if movement.OperationID == "" {
		return nil
	}
	if movement.Delta != 0 {
		var user User
		if err := tx.Unscoped().Select("quota").First(&user, movement.UserID).Error; err != nil {
			return err
		}
		movement.BalanceAfter = &user.Quota
	}
	movement.ID = PersonalOperationID("wallet", movement.OperationID)
	movement.OccurredAt = common.GetTimestamp()
	return tx.Create(&movement).Error
}

func walletMovementRequestID(operation, stored string) string {
	if stored != "" {
		return stored
	}
	if request, ok := strings.CutPrefix(operation, "settle:"); ok {
		return request
	}
	if request, ok := strings.CutPrefix(operation, "refund:"); ok {
		return request
	}
	return ""
}

func settlementWalletMovement(journal *TaskSettlementJournal) (WalletMovement, error) {
	if journal.BillingSource == "subscription" || strings.HasPrefix(journal.RequestId, platformWalletRefundLogPrefix) ||
		(journal.Delta == 0 && (journal.Operation != TaskSettlementOperationSettle || journal.FinalQuota == 0)) {
		return WalletMovement{}, nil
	}
	movement := WalletMovement{
		UserID: journal.UserId, OperationID: journal.RequestId,
		Kind: "usage", Delta: -int64(journal.Delta),
	}
	if journal.Operation == TaskSettlementOperationReserve {
		movement.Kind = "wallet_reserve"
	} else if movement.Delta > 0 {
		movement.Kind = "movement_return"
	}
	if journal.PersonalFact != "" {
		var fact struct {
			RequestID   string `json:"request_id"`
			Model       string `json:"model"`
			OperationID string `json:"operation_id"`
		}
		if err := common.UnmarshalJsonStr(journal.PersonalFact, &fact); err != nil {
			return WalletMovement{}, err
		}
		movement.RequestID, movement.Model, movement.PersonalOperation = fact.RequestID, fact.Model, fact.OperationID
	} else {
		movement.RequestID = walletMovementRequestID(journal.RequestId, "")
		var log RecordTaskBillingLogParams
		if journal.LogPayload != "" && common.UnmarshalJsonStr(journal.LogPayload, &log) == nil {
			movement.Model = log.ModelName
			if movement.RequestID == "" {
				movement.RequestID = log.RequestId
			}
		}
	}
	return movement, nil
}

// ApplyDirectWalletMovement records paths that carry their own operation
// identity and still have a separate legacy token quota update.
func ApplyDirectWalletMovement(operation, request, kind string, user int, delta int64) error {
	if delta == 0 {
		return nil
	}
	movement := WalletMovement{OperationID: operation, RequestID: request, UserID: user, Kind: kind, Delta: delta}
	err := DB.Transaction(func(tx *gorm.DB) error {
		if replay, err := walletMovementReplayTx(tx, movement); replay || err != nil {
			return err
		}
		if err := adjustUserWalletInTx(tx, user, delta); err != nil {
			return err
		}
		return recordWalletMovementTx(tx, movement)
	})
	if err == nil {
		invalidateBillingBalanceCaches(user, 0, "wallet", false)
	}
	return err
}
