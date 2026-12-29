package model

import (
	"context"
	"fmt"

	"github.com/QuantumNous/new-api/common"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// OrganizationInvoiceLogRetention records the durable lower boundary of deleted
// consumption history. The boundary survives restarts and migrations, so a
// cleared month is always reported as "evidence removed" rather than rebuilt
// into a complete zero. The id is a fixed singleton, not a sequence.
type OrganizationInvoiceLogRetention struct {
	Id            int `gorm:"primaryKey;autoIncrement:false"`
	ClearedBefore int64
}

// organizationInvoiceClearedBefore returns the retained history boundary. A
// missing retention row means nothing was ever cleared, not an error.
func organizationInvoiceClearedBefore(ctx context.Context) (int64, error) {
	var state OrganizationInvoiceLogRetention
	if err := DB.WithContext(ctx).Where("id = ?", 1).Limit(1).Find(&state).Error; err != nil {
		return 0, err
	}
	return state.ClearedBefore, nil
}

// prepareOrganizationInvoiceLogCleanup gates log deletion behind the invoice
// artifacts that depend on the affected history. It returns false when there is
// nothing to delete, and true when the caller may proceed; the invoice caches
// for the cleared range are switched to an explicit rebuild inside one main-database
// transaction before the first source row disappears.
func prepareOrganizationInvoiceLogCleanup(ctx context.Context, before int64) (bool, error) {
	var rows []Log
	if err := LOG_DB.WithContext(ctx).Select("created_at").Where("created_at < ?", before).Limit(1).Find(&rows).Error; err != nil {
		return false, err
	}
	if len(rows) == 0 {
		return false, nil
	}
	// Probe outside the transaction so SQLite's single connection stays usable.
	if DB == nil || !DB.WithContext(ctx).Migrator().HasTable(&OrganizationInvoiceSourceCursor{}) {
		return true, nil
	}
	err := DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		state := OrganizationInvoiceLogRetention{Id: 1}
		if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&state).Error; err != nil {
			return err
		}
		if err := lockForUpdate(tx).Where("id = ?", 1).First(&state).Error; err != nil {
			return err
		}
		if before > state.ClearedBefore {
			if err := tx.Model(&OrganizationInvoiceLogRetention{}).Where("id = ?", 1).Update("cleared_before", before).Error; err != nil {
				return err
			}
		}
		if err := tx.Model(&OrganizationInvoicePeriodSummary{}).Where("period_start < ?", before).Updates(map[string]any{"status": OrganizationInvoiceSummaryStatusInvalidated, "payload": nil, "wallet_payload": nil, "error": "source logs cleared", "updated_at": common.GetTimestamp()}).Error; err != nil {
			return err
		}
		// Task-association chunks are immutable id-range evidence; ordinary day
		// caches of cleared days lose their reusable facts and rebuild from the
		// remaining source.
		if err := tx.Model(&OrganizationInvoiceDayCache{}).Where("start_at < ? AND scope_hash NOT LIKE ?", before, organizationInvoiceTaskAssociationScope+":%").Updates(map[string]any{"usage": nil, "wallet_log_facts": nil, "wallet": nil, "coverage": nil}).Error; err != nil {
			return err
		}
		// Cleared history can never be rebuilt for the usage cache either:
		// slices inside the cleared range are dropped and overlapping
		// snapshots invalidated with an explicit evidence-lost reason.
		return InvalidateOrganizationUsageClearedTx(tx, before)
	})
	if err != nil {
		return false, err
	}
	return true, nil
}

// registerOrganizationInvoiceSourceCoverage records that a member's source is
// being read through `through` from `from`. The insert-first-then-lock order
// means a concurrent first registration loses the insert and adopts the
// existing row under lock. A cursor from another version or without a start
// boundary must restart. An earlier requested start instead registers a
// disjoint prefix checkpoint while preserving valid suffix associations.
func registerOrganizationInvoiceSourceCoverage(ctx context.Context, org int, ids []int, from, through int64) error {
	var existing []int
	if err := DB.WithContext(ctx).Model(&OrganizationInvoiceSourceCursor{}).
		Where("organization_id = ? AND version = ? AND from_at > 0 AND from_at <= ? AND covered_through >= ?", org, OrganizationInvoiceSummaryCalculationVersion, from, through).
		Pluck("user_id", &existing).Error; err != nil {
		return err
	}
	covered := make(map[int]bool, len(existing))
	for _, id := range existing {
		covered[id] = true
	}
	for _, uid := range ids {
		if covered[uid] {
			continue
		}
		if err := organizationStatsCheckBoundary(ctx); err != nil {
			return err
		}
		if err := DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			row := OrganizationInvoiceSourceCursor{OrganizationId: org, UserId: uid, Version: OrganizationInvoiceSummaryCalculationVersion, FromAt: from, CoveredThrough: through}
			if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&row).Error; err != nil {
				return err
			}
			if err := lockForUpdate(tx).Where("organization_id = ? AND user_id = ?", org, uid).First(&row).Error; err != nil {
				return err
			}
			if row.Version != OrganizationInvoiceSummaryCalculationVersion || row.FromAt == 0 {
				if err := tx.Where("organization_id = ? AND scope_hash LIKE ?", org, fmt.Sprintf("%s:%d:%%", organizationInvoiceTaskAssociationScope, uid)).Delete(&OrganizationInvoiceDayCache{}).Error; err != nil {
					return err
				}
				row.Version = OrganizationInvoiceSummaryCalculationVersion
				row.FromAt = from
				row.LogId = 0
				row.ReadHead = 0
				row.Revision++
				row.PrefixUntil, row.PrefixHead, row.PrefixLogId = 0, 0, 0
			} else if from < row.FromAt {
				if err := extendOrganizationInvoiceSourcePrefix(tx, &row, from); err != nil {
					return err
				}
			}
			row.CoveredThrough = max(row.CoveredThrough, through)
			return tx.Model(&OrganizationInvoiceSourceCursor{}).Where("organization_id = ? AND user_id = ?", org, uid).Updates(map[string]any{"prefix_until": row.PrefixUntil, "prefix_head": row.PrefixHead, "prefix_log_id": row.PrefixLogId, "version": row.Version, "from_at": row.FromAt, "log_id": row.LogId, "read_head": row.ReadHead, "revision": row.Revision, "covered_through": row.CoveredThrough}).Error
		}); err != nil {
			return err
		}
	}
	return nil
}

// advanceOrganizationInvoiceSourceCursor commits an incremental source page
// with a conditional update guarded by the cursor generation the page was read
// with. A lost update means a delivery rewound the cursor or a rebuild
// superseded this scan; the caller must stop instead of publishing over newer
// state.
func advanceOrganizationInvoiceSourceCursor(tx *gorm.DB, cursor OrganizationInvoiceSourceCursor, next int64) error {
	if cursor.prefix {
		result := tx.Model(&OrganizationInvoiceSourceCursor{}).
			Where("organization_id = ? AND user_id = ? AND version = ? AND revision = ? AND prefix_until = ? AND prefix_log_id = ?", cursor.OrganizationId, cursor.UserId, cursor.Version, cursor.Revision, cursor.PrefixUntil, cursor.LogId).
			Update("prefix_log_id", next)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return ErrOrganizationInvoiceBuildSuperseded
		}
		return nil
	}
	result := tx.Model(&OrganizationInvoiceSourceCursor{}).
		Where("organization_id = ? AND user_id = ? AND version = ? AND revision = ? AND log_id = ?", cursor.OrganizationId, cursor.UserId, cursor.Version, cursor.Revision, cursor.LogId).
		Update("log_id", next)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return ErrOrganizationInvoiceBuildSuperseded
	}
	return nil
}
