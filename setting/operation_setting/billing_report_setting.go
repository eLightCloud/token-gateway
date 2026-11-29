package operation_setting

import "github.com/QuantumNous/new-api/setting/config"

const ChannelBillSnapshotOptionKey = "billing_report_setting.channel_bill_snapshot_enabled"
const BillingDailyPilotOptionKey = "billing_report_setting.daily_pilot_enabled"
const OrganizationInvoiceIssuanceOptionKey = "billing_report_setting.organization_invoice_issuance_enabled"
const CustomerWalletReceiptCutoffOptionKey = "billing_report_setting.customer_wallet_receipt_cutoff"

type billingReportSettings struct {
	ChannelBillSnapshotEnabled         bool  `json:"channel_bill_snapshot_enabled"`
	DailyPilotEnabled                  bool  `json:"daily_pilot_enabled"`
	OrganizationInvoiceIssuanceEnabled bool  `json:"organization_invoice_issuance_enabled"`
	CustomerWalletReceiptCutoff        int64 `json:"customer_wallet_receipt_cutoff"`
}

var billingReportSetting = billingReportSettings{ChannelBillSnapshotEnabled: true}

func init() {
	config.GlobalConfig.Register("billing_report_setting", &billingReportSetting)
}
