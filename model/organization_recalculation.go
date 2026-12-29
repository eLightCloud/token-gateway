package model

import (
	"context"
	"crypto/sha256"
	"fmt"

	"github.com/QuantumNous/new-api/common"
	"gorm.io/gorm"
)

// The token binds an explicit recalculation to the generations the user saw.
// It also deduplicates retries after a fast build has already finished.
func OrganizationInvoiceRecalculationToken(organizationId int, periods []OrganizationInvoicePeriod) (string, error) {
	var rows []OrganizationInvoicePeriodSummary
	if err := organizationInvoiceRecalculationRows(DB, organizationId, periods).Find(&rows).Error; err != nil {
		return "", err
	}
	return organizationInvoiceRecalculationToken(organizationId, periods, rows), nil
}

func organizationInvoiceRecalculationRows(tx *gorm.DB, organizationId int, periods []OrganizationInvoicePeriod) *gorm.DB {
	db := tx.Model(&OrganizationInvoicePeriodSummary{}).Select("id", "period_start", "period_end", "revision", "status", "wallet_dependency_pending")
	if len(periods) == 0 {
		return db.Where("1 = 0")
	}
	first := periods[0]
	if len(periods) == 1 {
		return db.Where("organization_id = ? AND calculation_version = ? AND period_start = ? AND period_end = ?", organizationId, OrganizationInvoiceSummaryCalculationVersion, first.StartTimestamp, first.EndTimestamp)
	}
	return invoiceDailyRange(db, organizationId, OrganizationInvoicePeriod{StartTimestamp: first.StartTimestamp, EndTimestamp: periods[len(periods)-1].EndTimestamp})
}

func organizationInvoiceRecalculationToken(organizationId int, periods []OrganizationInvoicePeriod, rows []OrganizationInvoicePeriodSummary) string {
	hash := sha256.New()
	fmt.Fprintf(hash, "%d/%d;", organizationId, OrganizationInvoiceSummaryCalculationVersion)
	for _, period := range periods {
		fmt.Fprintf(hash, "%d/%d;", period.StartTimestamp, period.EndTimestamp)
	}
	for _, row := range rows {
		fmt.Fprintf(hash, "%d/%d/%s/%t;", row.Id, row.Revision, row.Status, row.WalletDependencyPending)
	}
	return fmt.Sprintf("%x", hash.Sum(nil))
}

// RecalculateOrganizationInvoicePeriods retains published payloads and all
// source-validated day caches. Only the requested derived generations change.
// Adopt active workers. A changed manifest requires a fresh request.
func RecalculateOrganizationInvoicePeriods(ctx context.Context, organizationId int, periods []OrganizationInvoicePeriod, expectedToken string) error {
	return recalculateOrganizationInvoicePeriods(ctx, organizationId, periods, expectedToken, common.GetTimestamp())
}

func recalculateOrganizationInvoicePeriods(ctx context.Context, organizationId int, periods []OrganizationInvoicePeriod, expectedToken string, now int64) error {
	return DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var rows []OrganizationInvoicePeriodSummary
		if err := organizationInvoiceRecalculationRows(lockForUpdate(tx), organizationId, periods).Find(&rows).Error; err != nil {
			return err
		}
		if expectedToken == "" || expectedToken != organizationInvoiceRecalculationToken(organizationId, periods, rows) {
			return ErrOrganizationInvoiceBuildSuperseded
		}
		if OrganizationInvoiceBuildPaused() {
			return ErrOrganizationInvoicePaused
		}
		known := make(map[int64]bool, len(rows))
		var refresh []int64
		for _, row := range rows {
			known[row.PeriodStart] = true
			if row.Status == OrganizationInvoiceSummaryStatusBuilding || row.PeriodStart > now {
				continue
			}
			refresh = append(refresh, row.Id)
		}
		var missing []OrganizationInvoicePeriodSummary
		for _, day := range periods {
			if day.StartTimestamp > now || known[day.StartTimestamp] {
				continue
			}
			missing = append(missing, OrganizationInvoicePeriodSummary{
				OrganizationId: organizationId, PeriodStart: day.StartTimestamp, PeriodEnd: day.EndTimestamp,
				CalculationVersion: OrganizationInvoiceSummaryCalculationVersion, Revision: 1, Priority: 10,
				Status: OrganizationInvoiceSummaryStatusBuilding, Stage: OrganizationInvoiceStagePending,
				SourceAsOf: min(now, day.EndTimestamp), Finalized: now > day.EndTimestamp, CreatedAt: now, UpdatedAt: now,
			})
		}
		if len(missing) > 0 {
			if err := tx.CreateInBatches(missing, 20).Error; err != nil {
				return err
			}
		}
		if ids := refresh; len(ids) > 0 {
			result := tx.Model(&OrganizationInvoicePeriodSummary{}).Where("id IN ?", ids).
				Updates(map[string]any{
					"revision": gorm.Expr("revision + 1"), "status": OrganizationInvoiceSummaryStatusBuilding,
					"stage": OrganizationInvoiceStagePending, "priority": 10,
					"source_as_of":   gorm.Expr("CASE WHEN period_end < ? THEN period_end ELSE ? END", now, now),
					"evidence_as_of": 0, "log_high_watermark": nil,
					"metrics": "", "error": "", "failure_kind": "", "finalized": gorm.Expr("period_end < ?", now), "updated_at": now,
				})
			if result.Error != nil {
				return result.Error
			}
			if result.RowsAffected != int64(len(ids)) {
				return ErrOrganizationInvoiceBuildSuperseded
			}
		}
		return nil
	})
}

// RecalculateOrganizationUsageSnapshot uses the same organization fence as
// normal registration, source invalidation and retirement. Published totals
// remain available while source-valid slices are reused by the new build.
func RecalculateOrganizationUsageSnapshot(ctx context.Context, req OrganizationUsageRequest, expectedId int64, expectedRevision int) error {
	return organizationStatsDB(ctx, DB).Transaction(func(tx *gorm.DB) error {
		if _, err := lockOrganizationUsageSourceTx(tx, req.OrganizationId, 0); err != nil {
			return err
		}
		var row OrganizationUsageSnapshot
		if err := tx.Where("id = ? AND organization_id = ? AND range_start = ? AND range_end = ? AND scope_hash = ? AND version = ?", expectedId, req.OrganizationId, req.RangeStart, req.EffectiveEnd, req.Scope.hash(), OrganizationUsageCalculationVersion).Limit(1).Find(&row).Error; err != nil {
			return err
		}
		if row.Id == 0 || row.Revision != expectedRevision || row.Status == OrganizationUsageStatusBuilding {
			return nil
		}
		if OrganizationUsageBuildPaused() {
			return ErrOrganizationUsagePaused
		}
		if !OrganizationUsageBuildAllowedFor(req.OrganizationId) {
			return fmt.Errorf("organization not enabled for usage builds")
		}
		var building int64
		if err := tx.Model(&OrganizationUsageSnapshot{}).Where("organization_id = ? AND version = ? AND status = ?", req.OrganizationId, OrganizationUsageCalculationVersion, OrganizationUsageStatusBuilding).Count(&building).Error; err != nil {
			return err
		}
		if building >= int64(organizationUsageSnapshotBuildCap()) {
			return fmt.Errorf("usage recalculation capacity reached")
		}
		return tx.Model(&row).Where("revision = ?", expectedRevision).Updates(map[string]any{
			"status": OrganizationUsageStatusBuilding, "revision": row.Revision + 1,
			"slice_done": 0, "slice_total": 0, "build_owner": "", "build_claimed_until": 0,
			"failure_kind": "", "queue_reason": "", "error": "", "build_plan": nil,
		}).Error
	})
}
