package model

import (
	"context"
	"slices"

	"github.com/QuantumNous/new-api/common"
	"gorm.io/gorm"
)

// PostgreSQL can size a time range from (created_at,type) without fetching
// log documents. Split dense ranges before paying for random heap reads.
// This is only a work bound. The aggregation still checks every member,
// timestamp, frozen ID and diagnostic exclusion in each child.
func checkOrganizationInvoiceLogVolume(tx *gorm.DB, start, endExclusive int64) error {
	if !common.UsingLogDatabase(common.DatabaseTypePostgreSQL) || endExclusive-start <= 1 {
		return nil
	}
	const maxCharges = 24_000
	var next []int64
	if err := tx.Model(&Log{}).Where("created_at >= ? AND created_at < ? AND type = ?", start, endExclusive, LogTypeConsume).
		Offset(maxCharges).Limit(1).Pluck("created_at", &next).Error; err != nil {
		return err
	}
	if len(next) != 0 {
		return errOrganizationInvoiceSliceCapacity
	}
	return nil
}

type organizationInvoiceSourceWindow struct {
	from, until, head int64
}

type organizationInvoiceSourceBounds struct {
	First, Last int64
}

type organizationInvoicePrefixWindows map[organizationInvoiceSourceWindow]organizationInvoiceSourceBounds

func (windows organizationInvoicePrefixWindows) bounds(ctx context.Context, cursor OrganizationInvoiceSourceCursor) (organizationInvoiceSourceBounds, error) {
	window := organizationInvoiceSourceWindow{cursor.FromAt, cursor.PrefixUntil, cursor.PrefixHead}
	if bounds, ok := windows[window]; ok {
		return bounds, nil
	}
	if err := organizationStatsCheckBoundary(ctx); err != nil {
		return organizationInvoiceSourceBounds{}, err
	}
	// COUNT keeps PostgreSQL on the (created_at,id) range instead of two
	// unbounded primary key searches. Include late, out-of-order IDs.
	var bounds organizationInvoiceSourceBounds
	err := withOrganizationInvoiceHeavyLogQuery(ctx, func(tx *gorm.DB) error {
		return tx.Model(&Log{}).
			Select("COALESCE(MIN(id),0) AS first, COALESCE(MAX(id),0) AS last, COUNT(*) AS rows_in_window").
			Where("created_at >= ? AND created_at < ? AND id <= ?", window.from, window.until, window.head).
			Scan(&bounds).Error
	})
	if err == nil {
		windows[window] = bounds
	}
	return bounds, err
}

// Register the read heads and capture cursor revisions before sharing date
// bounds. A late delivery changes the revision, so a page computed from old
// bounds cannot advance the cursor. Never reuse bounds across worker passes.
func prepareOrganizationInvoiceLogEvidence(ctx context.Context, source *organizationInvoiceSource, org int, userIDs []int) error {
	for ids := range slices.Chunk(userIDs, 500) {
		if err := organizationStatsCheckBoundary(ctx); err != nil {
			return err
		}
		db := DB.WithContext(ctx)
		if err := db.Model(&OrganizationInvoiceSourceCursor{}).
			Where("organization_id = ? AND user_id IN ?", org, ids).
			Where("read_head IS NULL OR read_head < ?", source.logId).
			Update("read_head", source.logId).Error; err != nil {
			return err
		}
		var cursors []OrganizationInvoiceSourceCursor
		if err := db.Where("organization_id = ? AND user_id IN ?", org, ids).
			Order("user_id").Find(&cursors).Error; err != nil {
			return err
		}
		if len(cursors) != len(ids) {
			return ErrOrganizationInvoiceBuildSuperseded
		}
		windows := make(organizationInvoicePrefixWindows)
		for _, cursor := range cursors {
			if cursor.PrefixUntil > 0 && cursor.LogId <= source.headLogId {
				bounds, err := windows.bounds(ctx, cursor)
				if err != nil {
					return err
				}
				prefix := cursor
				prefix.prefix, prefix.LogId = true, cursor.PrefixLogId
				if err := scanOrganizationInvoiceMemberLogs(ctx, source, prefix, cursor.PrefixHead, bounds); err != nil {
					return err
				}
				if err := finishOrganizationInvoiceSourcePrefix(ctx, cursor); err != nil {
					return err
				}
			}
			if err := scanOrganizationInvoiceMemberLogs(ctx, source, cursor, source.logId, organizationInvoiceSourceBounds{First: 1, Last: source.logId}); err != nil {
				return err
			}
		}
	}
	return nil
}
