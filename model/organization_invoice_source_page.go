package model

import (
	"context"
	"slices"

	"github.com/QuantumNous/new-api/common"
	"gorm.io/gorm"
)

type organizationInvoiceSourceRow struct {
	Id        int
	UserId    int
	CreatedAt int64
	Type      int
	Quota     int64
	ModelName string
	TaskOther *string
}

// Page by physical member rows, then filter dates. LIMIT after a sparse date
// predicate can exhaust a member's entire history without finding a full page.
// Project task evidence in the same index scan. Filtering on the task marker
// in a second range query can scan millions of unrelated rows for one page.
func readOrganizationInvoiceSourcePage(ctx context.Context, cursor OrganizationInvoiceSourceCursor, through int64, bounds organizationInvoiceSourceBounds) ([]organizationInvoiceSourceRow, int64, error) {
	first := max(cursor.LogId+1, bounds.First)
	if first > bounds.Last {
		return nil, through, nil
	}
	var rows []organizationInvoiceSourceRow
	// Unlike header-only reads, each candidate can require a separate
	// document read. Bound that I/O as we do for discount evidence.
	batch := min(1000, organizationStatsReadBatchSize(ctx))
	err := withOrganizationInvoiceHeavyLogQuery(ctx, func(tx *gorm.DB) error {
		diagnostic, args := legacyBillingDiagnosticSQL()
		eligible := "NOT " + diagnostic + " AND type IN ? AND created_at >= ?"
		args = append(args, []int{LogTypeConsume, LogTypeRefund}, cursor.FromAt)
		if cursor.prefix {
			eligible += " AND created_at < ?"
			args = append(args, cursor.PrefixUntil)
		}
		projection := "id,user_id,created_at,type,quota,model_name, CASE WHEN " + eligible +
			" AND (other LIKE ? OR other LIKE ? OR model_name LIKE ? OR model_name = ?)" +
			" THEN COALESCE(other,'') END AS task_other"
		args = append(args, `%"task_id"%`, `%"is_task"%`, "mj_%", "swap_face")
		query := tx.Model(&Log{}).Select(projection, args...).Where("id >= ? AND id <= ?", first, bounds.Last)
		if common.UsingLogDatabase(common.DatabaseTypePostgreSQL) {
			// Preserve the (user_id,id) seek even for sparse members.
			query = query.Where("user_id BETWEEN ? AND ?", cursor.UserId, cursor.UserId).Order("user_id, id")
		} else {
			query = query.Where("user_id = ?", cursor.UserId).Order("id")
		}
		return query.Limit(batch + 1).Find(&rows).Error
	})
	if err != nil {
		return nil, 0, err
	}
	// Only a short page proves there are no more matches through the head.
	checkedThrough := through
	if len(rows) > batch {
		rows = rows[:batch]
		checkedThrough = int64(rows[batch-1].Id)
	}
	if cursor.prefix {
		rows = slices.DeleteFunc(rows, func(row organizationInvoiceSourceRow) bool {
			return row.CreatedAt < cursor.FromAt || row.CreatedAt >= cursor.PrefixUntil
		})
	}
	return rows, checkedThrough, nil
}
