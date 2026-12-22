package model

import (
	"errors"
	"math"

	"github.com/QuantumNous/new-api/common"
	"gorm.io/gorm"
)

// SettleUserSubscriptionDelta applies a post-request settlement delta and
// returns the amount actually applied to AmountUsed. Unlike
// PostConsumeUserSubscriptionDelta, which refuses overruns during reservation,
// a positive delta that exceeds the remaining allowance fills the subscription
// to AmountTotal and logs the uncovered part so subsequent requests do not keep
// passing small pre-consumes on an unexhausted plan.
func SettleUserSubscriptionDelta(userSubscriptionId int, delta int64) (applied int64, err error) {
	if userSubscriptionId <= 0 {
		return 0, errors.New("invalid userSubscriptionId")
	}
	if delta == 0 {
		return 0, nil
	}
	err = DB.Transaction(func(tx *gorm.DB) error {
		result, err := settleSubscriptionTx(tx, userSubscriptionId, delta)
		if err == nil {
			applied = result.Delta
		}
		return err
	})
	if err != nil {
		return 0, err
	}
	return applied, nil
}

// The journal keeps the full token and usage delta. Only the subscription
// deduction is capped, inside the same transaction as the rest of the charge.
type SubscriptionSettlement struct {
	Delta int64
	Used  int64
	Total int64
}

func settleSubscriptionTx(tx *gorm.DB, id int, delta int64) (*SubscriptionSettlement, error) {
	var sub UserSubscription
	if err := lockForUpdate(tx).Where("id = ?", id).First(&sub).Error; err != nil {
		return nil, err
	}
	if sub.AmountUsed < 0 {
		return nil, errors.New("invalid subscription usage")
	}
	limit := int64(math.MaxInt64)
	if sub.AmountTotal > 0 {
		limit = sub.AmountTotal
	}
	applied := max(-sub.AmountUsed, min(delta, max(limit-sub.AmountUsed, 0)))
	sub.AmountUsed += applied
	if err := tx.Save(&sub).Error; err != nil {
		return nil, err
	}
	if delta > 0 && applied < delta {
		common.SysLog(common.LogText("subscription %d exhausted at settlement, %d quota of the final delta uncovered", id, delta-applied))
	}
	return &SubscriptionSettlement{Delta: applied, Used: sub.AmountUsed, Total: sub.AmountTotal}, nil
}

// Persist the actual deduction in the outbox before marking the journal applied.
// A later log delivery must not recompute it from a newer subscription balance.
func (j *TaskSettlementJournal) settleSubscription(tx *gorm.DB) error {
	result, err := settleSubscriptionTx(tx, j.SubscriptionId, int64(j.Delta))
	if err != nil {
		return err
	}
	j.SubscriptionSettlement = result
	if j.LogDone || j.LogPayload == "" {
		return nil
	}
	var params RecordTaskBillingLogParams
	if err := common.UnmarshalJsonStr(j.LogPayload, &params); err != nil {
		return err
	}
	if params.Other == nil {
		params.Other = NewLogOther()
	}
	params.Other.SetPublic("subscription_post_delta", result.Delta)
	if j.Operation == TaskSettlementOperationSettle {
		params.Other.SetPublic("subscription_consumed", max(int64(j.ExpectedQuota)+result.Delta, 0))
	}
	if result.Total > 0 {
		params.Other.SetPublic("subscription_total", result.Total)
		params.Other.SetPublic("subscription_used", result.Used)
		params.Other.SetPublic("subscription_remain", max(result.Total-result.Used, 0))
	}
	payload, err := common.Marshal(params)
	if err != nil {
		return err
	}
	j.LogPayload = string(payload)
	return nil
}
