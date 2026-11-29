package model

import "gorm.io/gorm"

func resellerStatementRefundNumbers(tx *gorm.DB, filter BillingStatementFilter) (map[string]string, error) {
	requests := resellerStatementEvents(tx, filter).Where("occurred_at >= ? AND kind = ?", filter.From, "refund").Select("request_id")
	var approvals []PlatformWalletRefund
	if err := tx.Select("number,request_id").Where("effective_at >= ? AND effective_at < ?", filter.From, filter.Until).
		Where("request_id IN (?)", requests).Limit(billingStatementLimit + 1).Find(&approvals).Error; err != nil {
		return nil, err
	}
	if len(approvals) > billingStatementLimit {
		return nil, ErrBillingReadLimit
	}
	numbers := make(map[string]string, len(approvals))
	for _, approval := range approvals {
		operation := PersonalOperationID(approval.RequestID, platformWalletRefundLogPrefix+approval.Number)
		numbers[operation] = approval.Number
	}
	return numbers, nil
}
