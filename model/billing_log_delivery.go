package model

import "github.com/QuantumNous/new-api/common"

// acknowledgeExistingBillingLog resolves a durable billing retry by
// operation id instead of writing a duplicate log. It reports whether an
// existing log was found; a found log is acknowledged exactly like a fresh
// delivery. ClickHouse keeps no autolog id, so the preserved operation id is
// the only existence proof.
func acknowledgeExistingBillingLog(operation string) (bool, error) {
	var log Log
	if err := LOG_DB.Where("billing_operation_id = ?", operation).Limit(1).Find(&log).Error; err != nil {
		return false, err
	}
	if common.UsingLogDatabase(common.DatabaseTypeClickHouse) {
		return log.BillingOperationId != nil, acknowledgeChannelBillConsumeLog(DB, &log)
	}
	if log.Id == 0 {
		return false, nil
	}
	return true, acknowledgeOrganizationUsageLog(&log)
}

func createLogWithUsageDelivery(log *Log) error {
	prepared, err := prepareOrganizationUsageDelivery(log)
	if err != nil {
		return err
	}
	if prepared {
		return deliverOrganizationUsageLog(log)
	}
	if err := LOG_DB.Create(log).Error; err != nil {
		return err
	}
	return acknowledgeOrganizationUsageLog(log)
}
