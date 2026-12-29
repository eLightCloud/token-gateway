package model

import (
	"crypto/sha256"
	"fmt"

	"github.com/QuantumNous/new-api/common"
)

const OrganizationInvoiceLegacyExportFormat = "reconciliation-v1"
const OrganizationInvoiceExportFormat = common.BillingReportFormat
const OrganizationInvoiceUSDDisplayExportFormat = "reconciliation-v4"
const OrganizationInvoiceHistoricalDisplayExportFormat = "reconciliation-v3"
const OrganizationInvoiceDiscountExportFormat = "reconciliation-v2"

// Publication identity comes from the payload's revision, independent of any
// replacement being built in the same cache row.
type organizationInvoicePublicationReference struct {
	ID                      int64
	OrganizationID          int
	Revision                int
	WalletDependencyPending bool
}

type OrganizationInvoiceDelivery struct {
	CustomerDiscount  *BillingDiscountCoverage `json:"customer_discount,omitempty"`
	Version           string                   `json:"version"`
	Format            string                   `json:"format"`
	Kind              string                   `json:"kind"`
	QuotaPerUSD       string                   `json:"quota_per_usd"`
	BalanceObservedAt int64                    `json:"balance_observed_at"`
	CanIssue          bool                     `json:"can_issue,omitempty"`
	IssuanceEnabled   bool                     `json:"issuance_enabled,omitempty"`
}

func SetOrganizationInvoiceDelivery(invoice *OrganizationInvoice, details *OrganizationInvoiceExportContext) {
	if invoice.GenerationStatus != OrganizationInvoiceGenerationStatusReady || invoice.publicationToken == "" {
		return
	}
	scale, err := invoice.quotaScaleForDisplay()
	if err != nil {
		return
	}
	usd := scale.String()
	manifest, err := common.Marshal([]any{OrganizationInvoiceExportFormat, invoice.publicationToken, usd, details, invoice.Coverage})
	if err != nil {
		return
	}
	hash := sha256.Sum256(manifest)
	customerDiscount := invoice.OverviewDiscount
	if !invoice.OverviewOnly {
		customerDiscount = invoice.Discounts.CustomerCoverage()
	}
	invoice.Export = &OrganizationInvoiceDelivery{
		Version: fmt.Sprintf("%x", hash), Format: OrganizationInvoiceExportFormat, Kind: "review", QuotaPerUSD: usd,
		BalanceObservedAt: invoice.EvidenceAsOf, CustomerDiscount: customerDiscount,
	}
	invoice.Export.IssuanceEnabled = OrganizationInvoiceIssuanceEnabled()
	invoice.Export.CanIssue = invoice.Export.IssuanceEnabled && invoice.publicationToken == invoice.RecalculationToken && invoice.EligibleForOfficialIssue(common.GetTimestamp())
}
