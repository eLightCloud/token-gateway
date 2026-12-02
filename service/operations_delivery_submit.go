package service

import (
	"context"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
)

// Claim before submission. A node that dies after the provider accepts leaves
// a sending record, which CleanupOperations marks unknown for human review.
func submitOperationsDelivery(ctx context.Context, row model.OperationsDelivery, kind common.EmailKind) (bool, error) {
	claimed := model.DB.WithContext(ctx).Model(&model.OperationsDelivery{}).
		Where(&model.OperationsDelivery{Key: row.Key, Status: row.Status}).Where("attempts = ?", row.Attempts).
		Updates(map[string]any{"status": "sending", "attempts": row.Attempts + 1, "updated_at": time.Now().Unix(),
			"recipient": row.Recipient, "subject": row.Subject, "body": row.Body, "template_version": model.OperationsTemplateVersion})
	if claimed.Error != nil || claimed.RowsAffected != 1 {
		return false, claimed.Error
	}
	report, sendErr := operations.send(ctx, row.Subject, row.Recipient, row.Body, kind)
	status := "accepted"
	if sendErr != nil {
		status = "failed"
	}
	if report.Code == "EMAIL_DELIVERY_UNKNOWN" {
		status = "unknown"
	}
	saveCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
	defer cancel()
	err := model.DB.WithContext(saveCtx).Model(&model.OperationsDelivery{}).
		Where(&model.OperationsDelivery{Key: row.Key, Status: "sending"}).
		Updates(map[string]any{"status": status, "reason": operationsDeliveryReason(report), "updated_at": time.Now().Unix(), "next_attempt": time.Now().Add(5 * time.Minute).Unix()}).Error
	return sendErr == nil, err
}
