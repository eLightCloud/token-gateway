package common

import (
	"encoding/csv"
	"time"
)

// BillingReportFormat identifies the current fields shared by the dashboard and
// its exports. Report data and signed originals have their own revision IDs.
const BillingReportFormat = "billing-v5"

const BeijingTimezone = "Asia/Shanghai"

// BeijingBillingLocation follows the fixed UTC+08:00 accounting calendar.
var BeijingBillingLocation = time.FixedZone(BeijingTimezone, 8*3600)

func UsesCurrentBillingReportFormat(format string) bool {
	return format == "" || format == BillingReportFormat
}

func WriteBillingReportMetadata(w *csv.Writer, fields ...string) error {
	return w.Write(append([]string{"文件格式版本", BillingReportFormat}, fields...))
}

func BillingReportTime(timestamp int64) string {
	if timestamp <= 0 {
		return ""
	}
	return time.Unix(timestamp, 0).In(BeijingBillingLocation).Format(time.DateTime)
}
