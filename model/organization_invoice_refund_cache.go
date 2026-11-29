package model

import "context"

const organizationInvoiceEmptyRefundCacheScope = "refund-empty-v1:"

// Only cache a verified empty refund section. Nonempty sections can depend on
// charges from earlier periods and keep the original linkage query.
func buildOrganizationInvoiceRefundEvidenceCached(ctx context.Context, org int, period OrganizationInvoicePeriod, scopes []organizationInvoiceAccountScope, ids []int, source *organizationInvoiceSource, projection *OrganizationInvoiceDiscounts) error {
	part := organizationInvoiceTimeSlice{start: period.StartTimestamp, endExclusive: period.EndTimestamp + 1}
	cache, cacheErr := loadOrganizationInvoiceDayCache(ctx, org, part, source, organizationInvoiceEmptyRefundCacheScope+source.scopeHash)
	// Older builds can finish after newer cursors have already processed a
	// refund. Their empty result is valid only at their own frozen cutoff.
	if cacheErr == nil && cache.LogId == source.logId && string(cache.Usage) == "[]" {
		projection.RefundsAvailable = true
		if source.metrics != nil {
			source.metrics.RefundEmptyCacheHits++
		}
		return nil
	}
	if err := buildOrganizationInvoiceRefundEvidence(ctx, period, scopes, ids, source.logId, projection); err != nil {
		return err
	}
	if cacheErr == nil && len(projection.Refunds) == 0 {
		return saveOrganizationInvoiceDayCache(ctx, cache, map[string]any{"usage": []byte("[]")})
	}
	return nil
}
