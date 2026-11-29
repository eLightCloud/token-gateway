package model

import (
	"context"
	"fmt"

	"github.com/QuantumNous/new-api/common"
	"gorm.io/gorm"
)

const (
	organizationLogDiscountIndex                     = "idx_org_invoice_discount_candidate"
	organizationInvoiceDiscountBaseQuotaPattern      = `%"base_quota"%`
	organizationInvoiceDiscountPricingVersionPattern = `%"pricing_version"%`
)

// MaintainOrganizationLogDiscountIndex is an explicit PostgreSQL maintenance
// operation. The index supplies candidates for the existing Go verification.
func MaintainOrganizationLogDiscountIndex(ctx context.Context, db *gorm.DB, kind common.DatabaseType, phase string) error {
	return maintainOrganizationLogCandidateIndex(ctx, db, kind, phase, "invoice-discount")
}

func organizationLogDiscountIndexDefinition() (definition, predicate string) {
	definition = fmt.Sprintf("(created_at, id) WHERE type = %d AND other LIKE '%s' AND other LIKE '%s'",
		LogTypeConsume, organizationInvoiceDiscountBaseQuotaPattern, organizationInvoiceDiscountPricingVersionPattern)
	predicate = fmt.Sprintf("((type = %d) AND (other ~~ '%s'::text) AND (other ~~ '%s'::text))",
		LogTypeConsume, organizationInvoiceDiscountBaseQuotaPattern, organizationInvoiceDiscountPricingVersionPattern)
	return definition, predicate
}
