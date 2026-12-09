package model

import (
	"context"
	"database/sql"

	"github.com/QuantumNous/new-api/common"
	"gorm.io/gorm"
)

// Limit the actual ID span of a PostgreSQL prefix page once it has started,
// even when the member has fewer matches than the row limit.
const organizationInvoicePrefixIDSpan int64 = 250_000

func readOrganizationInvoiceSourcePage(ctx context.Context, cursor OrganizationInvoiceSourceCursor, through int64) ([]Log, []organizationInvoiceExpenseLog, int64, error) {
	var headers []Log
	var candidates []organizationInvoiceExpenseLog
	postgres := common.UsingLogDatabase(common.DatabaseTypePostgreSQL)
	batch := organizationStatsReadBatchSize(ctx)
	if !cursor.prefix || !postgres {
		err := withOrganizationInvoiceHeavyLogQuery(ctx, func(tx *gorm.DB) error {
			return readOrganizationInvoiceSourceHeaders(tx, cursor, cursor.LogId+1, through, batch, postgres, &headers)
		})
		if err == nil && len(headers) > 0 && cursor.UserId > 0 {
			err = withOrganizationInvoiceHeavyLogQuery(ctx, func(tx *gorm.DB) error {
				return readOrganizationInvoiceSourceCandidates(tx, cursor, cursor.LogId+1, int64(headers[len(headers)-1].Id), &candidates)
			})
		}
		return headers, candidates, through, err
	}

	failures, _ := ctx.Value(organizationStatsRetryKey{}).(int)
	span := organizationInvoicePrefixIDSpan >> min(max(failures, 0), 6)
	if cursor.LogId == 0 && failures == 0 {
		page, err := firstOrganizationInvoicePrefixPage(ctx, cursor, through, batch, span)
		if err == nil || !isOrganizationInvoiceSliceTimeout(err) || ctx.Err() != nil {
			return page.headers, page.candidates, page.checkedThrough, err
		}
		if err := organizationStatsCheckBoundary(ctx); err != nil {
			return nil, nil, 0, err
		}
	}
	var page organizationInvoicePrefixPage
	err := withOrganizationInvoiceHeavyLogQuery(ctx, func(tx *gorm.DB) error {
		var err error
		page, err = readOrganizationInvoicePrefixSpan(tx, cursor, cursor.LogId+1, through, through, batch, span)
		return err
	}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	return page.headers, page.candidates, page.checkedThrough, err
}

func readOrganizationInvoiceSourceHeaders(tx *gorm.DB, cursor OrganizationInvoiceSourceCursor, first, last int64, batch int, postgres bool, headers *[]Log) error {
	query := tx.Model(&Log{}).Select("id,user_id,created_at,type").Where("id >= ? AND id <= ?", first, last)
	if postgres {
		// Preserve the composite-index path when the member is sparse.
		query = query.Where("user_id BETWEEN ? AND ?", cursor.UserId, cursor.UserId).Order("user_id, id")
	} else {
		query = query.Where("user_id = ?", cursor.UserId).Order("id")
	}
	if cursor.prefix {
		query = query.Where("created_at >= ? AND created_at < ?", cursor.FromAt, cursor.PrefixUntil)
	}
	return query.Limit(batch).Find(headers).Error
}

func readOrganizationInvoiceSourceCandidates(tx *gorm.DB, cursor OrganizationInvoiceSourceCursor, first, last int64, rows *[]organizationInvoiceExpenseLog) error {
	query := excludeLegacyBillingDiagnostics(tx.Model(&Log{})).Select("id,user_id,created_at,type,quota,model_name,other").
		Where("id >= ? AND id <= ? AND user_id = ? AND type IN ?", first, last, cursor.UserId, []int{LogTypeConsume, LogTypeRefund}).
		Where("created_at >= ?", cursor.FromAt).
		Where("other LIKE ? OR other LIKE ? OR model_name LIKE ? OR model_name = ?", `%"task_id"%`, `%"is_task"%`, "mj_%", "swap_face")
	if cursor.prefix {
		query = query.Where("created_at < ?", cursor.PrefixUntil)
	}
	return query.Order("id").Find(rows).Error
}
