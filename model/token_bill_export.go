package model

import (
	"context"
	"database/sql"
	"errors"

	"github.com/QuantumNous/new-api/common"
	"gorm.io/gorm"
)

var ErrBillingReadLimit = errors.New("billing result is too large; shorten the date range or narrow the filters")

// ErrTokenBillExportLimit is retained for callers of the original exporter.
var ErrTokenBillExportLimit = ErrBillingReadLimit

const (
	tokenBillExportBatch             = 1000
	tokenBillExportMaxRows           = 250000
	tokenBillClickHouseExportMaxRows = 20000
)

// ScanTokenBillExport keeps both row selectors and display lookups on fixed
// views. When the stores are split, each has its own read boundary.
func ScanTokenBillExport(ctx context.Context, filters TokenBillFilters, write func([]TokenBillEntry) error) error {
	options := &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true}
	if common.UsingMainDatabase(common.DatabaseTypeSQLite) {
		options.Isolation = sql.LevelSerializable
	}
	return DB.WithContext(ctx).Transaction(func(main *gorm.DB) error {
		if DB == LOG_DB {
			return scanTokenBillExport(main, main, filters, write)
		}
		if common.UsingLogDatabase(common.DatabaseTypeClickHouse) {
			return scanTokenBillExport(main, LOG_DB.WithContext(ctx), filters, write)
		}
		logOptions := &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true}
		if common.UsingLogDatabase(common.DatabaseTypeSQLite) {
			logOptions.Isolation = sql.LevelSerializable
		}
		return LOG_DB.WithContext(ctx).Transaction(func(logs *gorm.DB) error {
			return scanTokenBillExport(main, logs, filters, write)
		}, logOptions)
	}, options)
}

func scanTokenBillExport(main, logs *gorm.DB, filters TokenBillFilters, write func([]TokenBillEntry) error) error {
	query, err := tokenBillQueryOn(main, logs, filters)
	if err != nil {
		return err
	}
	// Keep the CSV projection and its cursor. The raw log body, IP and
	// diagnostic fields outside other are unused by the billing file.
	query = query.Select("id,user_id,token_id,channel_id,created_at,type,request_id,upstream_request_id,username,token_name,model_name,prompt_tokens,completion_tokens,quota,other,billing_operation_id")
	if common.UsingLogDatabase(common.DatabaseTypeClickHouse) {
		var rows []*Log
		if err := query.Order(tokenBillOrder()).Limit(tokenBillClickHouseExportMaxRows + 1).Find(&rows).Error; err != nil {
			return err
		}
		if len(rows) > tokenBillClickHouseExportMaxRows {
			return ErrTokenBillExportLimit
		}
		items := projectTokenBillEntries(rows)
		if filters.Perspective == TokenBillPerspectiveCustomer && filters.DiscountExport {
			projectTokenBillDiscounts(main, logs, items, rows)
		}
		if err := hydrateTokenBillEntriesOn(main, items, filters.OrganizationId); err != nil {
			return err
		}
		return write(items)
	}
	var last *Log
	seen := 0
	for {
		batch := query.Session(&gorm.Session{})
		if last != nil {
			if common.UsingLogDatabase(common.DatabaseTypePostgreSQL) {
				batch = batch.Where("(created_at, id) < (?, ?)", last.CreatedAt, last.Id)
			} else {
				batch = batch.Where("(created_at < ? OR (created_at = ? AND id < ?))", last.CreatedAt, last.CreatedAt, last.Id)
			}
		}
		var rows []*Log
		if err := batch.Order(tokenBillOrder()).Limit(tokenBillExportBatch).Find(&rows).Error; err != nil {
			return err
		}
		seen += len(rows)
		if seen > tokenBillExportMaxRows {
			return ErrTokenBillExportLimit
		}
		items := projectTokenBillEntries(rows)
		if filters.Perspective == TokenBillPerspectiveCustomer && filters.DiscountExport {
			projectTokenBillDiscounts(main, logs, items, rows)
		}
		if err := hydrateTokenBillEntriesOn(main, items, filters.OrganizationId); err != nil {
			return err
		}
		if err := write(items); err != nil {
			return err
		}
		if len(rows) < tokenBillExportBatch {
			return nil
		}
		last = rows[len(rows)-1]
	}
}
