package operation_setting

import "github.com/QuantumNous/new-api/setting/config"

const BillingDailyPilotOptionKey = "billing_report_setting.daily_pilot_enabled"
const OrganizationInvoiceIssuanceOptionKey = "billing_report_setting.organization_invoice_issuance_enabled"

var billingReportSetting struct {
	DailyPilotEnabled                  bool `json:"daily_pilot_enabled"`
	OrganizationInvoiceIssuanceEnabled bool `json:"organization_invoice_issuance_enabled"`
}

func init() {
	config.GlobalConfig.Register("billing_report_setting", &billingReportSetting)
}
