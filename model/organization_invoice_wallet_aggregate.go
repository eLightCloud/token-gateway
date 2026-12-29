package model

import (
	"context"
	"fmt"
	"slices"

	"github.com/QuantumNous/new-api/common"
	"gorm.io/gorm"
)

// Money ownership differs from consumption membership. Tile at every actual
// ownership boundary and evaluate the existing owner rule at each segment;
// this preserves overlap precedence and pre-join attribution exactly.
func organizationInvoiceWalletOwnershipRanges(scope organizationInvoiceAccountScope, period OrganizationInvoicePeriod) []organizationInvoiceTimeSlice {
	bounds := []int64{period.StartTimestamp, period.EndTimestamp + 1}
	for _, o := range scope.financialOwnership {
		for _, t := range []int64{o.start, o.endExclusive} {
			if t > period.StartTimestamp && t <= period.EndTimestamp {
				bounds = append(bounds, t)
			}
		}
	}
	slices.Sort(bounds)
	bounds = slices.Compact(bounds)
	var result []organizationInvoiceTimeSlice
	for i := 0; i+1 < len(bounds); i++ {
		if !organizationInvoiceFinancialFactInScope(scope, period, bounds[i]) {
			continue
		}
		if len(result) > 0 && result[len(result)-1].endExclusive == bounds[i] {
			result[len(result)-1].endExclusive = bounds[i+1]
		} else {
			result = append(result, organizationInvoiceTimeSlice{start: bounds[i], endExclusive: bounds[i+1]})
		}
	}
	return result
}

type organizationInvoiceWalletAggregate struct {
	UserId        int
	Type          int
	BillingSource string
	TotalQuota    int64
	AbsoluteQuota int64
	MinimumQuota  int64
	Rows          int64 `gorm:"column:row_count"`
	LegacyJSON    int   `gorm:"column:legacy_json"`
}

// Count legacy JSON separately in the same scan as structured and unmarked
// sources. Only the JSON group needs individual rows to determine ownership.
func aggregateOrganizationInvoiceWalletSource(ctx context.Context, scopes []organizationInvoiceAccountScope, period OrganizationInvoicePeriod, metrics *OrganizationInvoiceCoverageMetrics, apply func(walletLogFact, string) error) (bool, error) {
	hasLegacy := false
	for batch := range slices.Chunk(scopes, organizationInvoiceLogMemberBatchSize()) {
		filter, args := organizationInvoiceWalletWindowFilter(batch, period)
		if filter == "" {
			continue
		}
		var rows []organizationInvoiceWalletAggregate
		err := withOrganizationInvoiceHeavyLogQuery(ctx, func(tx *gorm.DB) error {
			q := excludeLegacyBillingDiagnostics(tx.Model(&Log{})).Where("type IN ?", []int{LogTypeConsume, LogTypeRefund}).Where("("+filter+")", args...)
			if source, ok := ctx.Value(organizationInvoiceSourceContextKey{}).(*organizationInvoiceSource); ok && !common.UsingLogDatabase(common.DatabaseTypeClickHouse) {
				if err := checkOrganizationInvoiceLogVolume(tx, period.StartTimestamp, period.EndTimestamp+1); err != nil {
					return err
				}
				q = q.Where("id <= ? AND created_at >= ? AND created_at <= ?", source.logId, period.StartTimestamp, period.EndTimestamp)
			}
			quotaExpression := "quota"
			if common.UsingLogDatabase(common.DatabaseTypeClickHouse) {
				quotaExpression = "toInt64(quota)"
			}
			columns := fmt.Sprintf("user_id,type,billing_source,COALESCE(sum(quota),0) AS total_quota,COALESCE(sum(CASE WHEN quota < 0 THEN -%s ELSE %s END),0) AS absolute_quota,COALESCE(min(quota),0) AS minimum_quota,count(*) AS row_count", quotaExpression, quotaExpression)
			columns += ", CASE WHEN (billing_source IS NULL OR billing_source = '') AND other LIKE ? THEN 1 ELSE 0 END AS legacy_json"
			return q.Select(columns, `%"billing_source"%`).Group("user_id,type,billing_source,legacy_json").Scan(&rows).Error
		})
		if err != nil {
			return false, err
		}
		for _, r := range rows {
			if r.LegacyJSON != 0 {
				hasLegacy = true
				continue
			}
			if r.Type == LogTypeConsume && r.MinimumQuota < 0 && (r.BillingSource == "" || r.BillingSource == "wallet") {
				return false, NewOrganizationInvoiceDataError(fmt.Errorf("negative wallet consume quota for user %d", r.UserId))
			}
			if metrics != nil {
				metrics.WalletCandidateRows += r.Rows
				if r.BillingSource != "" {
					metrics.StructuredSourceRows += r.Rows
				} else {
					metrics.EmptySourceRows += r.Rows
				}
			}
			quota := r.TotalQuota
			if r.Type == LogTypeRefund {
				quota = r.AbsoluteQuota
			}
			if err := apply(walletLogFact{UserId: r.UserId, Type: r.Type, Quota: quota, CandidateCount: r.Rows}, r.BillingSource); err != nil {
				return false, err
			}
		}
	}
	return hasLegacy, nil
}
