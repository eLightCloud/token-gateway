package model

import "gorm.io/gorm"

func resellerActivityRefundNumbers(tx *gorm.DB, events []ResellerEvent, from, until int64) (map[string]string, error) {
	var requests []string
	for _, event := range events {
		if event.Kind == "refund" && event.OriginalOperationID != "" {
			requests = append(requests, event.RequestID)
		}
	}
	if len(requests) == 0 {
		return nil, nil
	}
	var approvals []PlatformWalletRefund
	if err := tx.Select("number", "request_id").Where("request_id IN ? AND effective_at >= ? AND effective_at < ?", requests, from, until).Find(&approvals).Error; err != nil {
		return nil, err
	}
	numbers := make(map[string]string, len(approvals))
	for _, approval := range approvals {
		operation := PersonalOperationID(approval.RequestID, platformWalletRefundLogPrefix+approval.Number)
		numbers[operation] = approval.Number
	}
	return numbers, nil
}
