package model

import (
	"context"
	"database/sql"
	"time"

	"github.com/QuantumNous/new-api/common"
	"gorm.io/gorm"
)

var organizationInvoiceDiscountColumns = []string{"id", "user_id", "created_at", "type", "quota", "model_name", "other"}

func organizationInvoiceDiscountCandidates(query *gorm.DB, ids []int) *gorm.DB {
	return excludeLegacyBillingDiagnostics(query).
		Where("user_id IN ? AND type = ?", ids, LogTypeConsume).
		Where("other LIKE ? AND other LIKE ?", organizationInvoiceDiscountBaseQuotaPattern, organizationInvoiceDiscountPricingVersionPattern)
}

type organizationInvoiceDiscountAccumulator struct {
	charges            map[organizationInvoiceDiscountKey]OrganizationInvoiceDiscountRow
	order              []organizationInvoiceDiscountKey
	lastGroupFirstSeen bool
}

func (a *organizationInvoiceDiscountAccumulator) add(log organizationInvoiceExpenseLog, member []OrganizationMember, slice organizationInvoiceTimeSlice) error {
	if !organizationInvoiceSliceOwnsConsumption(member, slice, log.UserId, log.CreatedAt) {
		return nil
	}
	row, valid := organizationInvoiceDiscountEvidence(log)
	if !valid {
		return nil
	}
	if len(a.charges) >= organizationInvoiceExportDetailLimit {
		return errOrganizationInvoiceDiscountCapacity
	}
	if a.charges == nil {
		a.charges = make(map[organizationInvoiceDiscountKey]OrganizationInvoiceDiscountRow)
	}
	key := organizationInvoiceDiscountKey{row.UserID, row.Model, row.Source, row.Ratio}
	_, exists := a.charges[key]
	a.lastGroupFirstSeen = !exists
	if !exists {
		a.order = append(a.order, key)
	}
	return mergeOrganizationInvoiceDiscountRow(a.charges, row)
}

func (a *organizationInvoiceDiscountAccumulator) day() organizationInvoiceDiscountDay {
	day := organizationInvoiceDiscountDay{
		Rows:               make([]OrganizationInvoiceDiscountRow, 0, len(a.order)),
		LastGroupFirstSeen: a.lastGroupFirstSeen,
	}
	for _, key := range a.order {
		day.Rows = append(day.Rows, a.charges[key])
	}
	return day
}

func finishOrganizationInvoiceDiscountDay(ctx context.Context, cache *OrganizationInvoiceDayCache, a *organizationInvoiceDiscountAccumulator, source *organizationInvoiceSource, mergeDay func(organizationInvoiceDiscountDay) error) error {
	day := a.day()
	payload, err := common.Marshal(day)
	if err != nil {
		return err
	}
	if len(payload) <= organizationInvoiceDiscountCacheMaxBytes {
		if err := saveOrganizationInvoiceDayCache(ctx, cache, map[string]any{"usage": payload}); err != nil {
			return err
		}
	} else if common.UsingLogDatabase(common.DatabaseTypePostgreSQL) && source.owner != nil {
		// Keep an oversized completed day reusable for this generation
		// when the worker later yields while processing another day.
		complete := organizationInvoiceDiscountCheckpoint{Complete: true, Day: day}
		if err := saveOrganizationInvoiceDiscountCheckpoint(ctx, cache, source, complete); err != nil {
			return err
		}
	}
	return mergeDay(day)
}

func scanPostgresOrganizationInvoiceDiscountDay(ctx context.Context, slot organizationInvoiceDiscountDaySlot, ids []int, members map[int][]OrganizationMember, source *organizationInvoiceSource, mergeDay func(organizationInvoiceDiscountDay) error) error {
	checkpoint, err := loadOrganizationInvoiceDiscountCheckpoint(ctx, slot.cache, source)
	if err != nil {
		return err
	}
	if checkpoint.Complete {
		return mergeDay(checkpoint.Day)
	}
	var accumulator organizationInvoiceDiscountAccumulator
	afterAt, afterId := checkpoint.CreatedAt, checkpoint.LogId
	if afterId > 0 {
		accumulator.charges = make(map[organizationInvoiceDiscountKey]OrganizationInvoiceDiscountRow, len(checkpoint.Day.Rows))
		accumulator.lastGroupFirstSeen = checkpoint.Day.LastGroupFirstSeen
		for _, row := range checkpoint.Day.Rows {
			key := organizationInvoiceDiscountKey{row.UserID, row.Model, row.Source, row.Ratio}
			accumulator.order = append(accumulator.order, key)
			accumulator.charges[key] = row
		}
	}
	saveProgress := func(err error) error {
		if (afterAt == checkpoint.CreatedAt && afterId == checkpoint.LogId) || source.owner == nil || ctx.Err() != nil || !IsOrganizationStatsYield(err) {
			return err
		}
		next := organizationInvoiceDiscountCheckpoint{CreatedAt: afterAt, LogId: afterId, Day: accumulator.day()}
		if saveErr := saveOrganizationInvoiceDiscountCheckpoint(ctx, slot.cache, source, next); saveErr != nil {
			return saveErr
		}
		return err
	}

	limit := min(1000, organizationStatsReadBatchSize(ctx))
	failures, _ := ctx.Value(organizationStatsRetryKey{}).(int)
	if afterId == 0 && failures == 0 {
		if err := organizationStatsCheckBoundary(ctx); err != nil {
			return err
		}
		rows, err := readPostgresOrganizationInvoiceDiscountDayHead(ctx, slot.slice, ids, source, limit)
		switch {
		case err == nil:
			for _, row := range rows {
				if err := accumulator.add(row, members[row.UserId], slot.slice); err != nil {
					return err
				}
			}
			if len(rows) < limit {
				return finishOrganizationInvoiceDiscountDay(ctx, slot.cache, &accumulator, source, mergeDay)
			}
			last := rows[len(rows)-1]
			afterAt, afterId = last.CreatedAt, int64(last.Id)
		case ctx.Err() != nil || !isOrganizationInvoiceSliceTimeout(err):
			return err
		}
	}
	rawPages := context.WithValue(ctx, organizationInvoiceWideReadKey{}, true)
	for {
		if err := organizationStatsCheckBoundary(ctx); err != nil {
			return saveProgress(err)
		}
		var headers []Log
		var rows []organizationInvoiceExpenseLog
		err := withOrganizationInvoiceHeavyLogQuery(rawPages, func(tx *gorm.DB) error {
			// LIMIT applies to light index entries before inspecting sparse
			// discount markers. The raw page advances even with zero matches.
			query := tx.Model(&Log{}).Select("id,created_at").
				Where("created_at >= ? AND created_at < ? AND id <= ?", max(slot.slice.start, source.clearedBefore), slot.slice.endExclusive, source.logId)
			query = applyOrganizationLogKeyset(query, afterAt, afterId, false)
			if err := query.Order("created_at, id").Limit(limit).Find(&headers).Error; err != nil || len(headers) == 0 {
				return err
			}
			pageIds := make([]int, len(headers))
			for i, header := range headers {
				pageIds[i] = header.Id
			}
			return organizationInvoiceDiscountCandidates(tx.Model(&Log{}), ids).Select(organizationInvoiceDiscountColumns).
				Where("id IN ?", pageIds).Order("created_at, id").Scan(&rows).Error
		}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
		if err != nil {
			return saveProgress(err)
		}
		for _, row := range rows {
			if err := accumulator.add(row, members[row.UserId], slot.slice); err != nil {
				return err
			}
		}
		if len(headers) < limit {
			return finishOrganizationInvoiceDiscountDay(ctx, slot.cache, &accumulator, source, mergeDay)
		}
		last := headers[len(headers)-1]
		afterAt, afterId = last.CreatedAt, int64(last.Id)
	}
}

// Most days can be checked with one indexed read. Put a short budget on
// this attempt so an unfavorable plan falls back to bounded raw pages
// before it can hold resources for the entire statistics work unit.
func readPostgresOrganizationInvoiceDiscountDayHead(ctx context.Context, slice organizationInvoiceTimeSlice, ids []int, source *organizationInvoiceSource, limit int) ([]organizationInvoiceExpenseLog, error) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	var rows []organizationInvoiceExpenseLog
	err := withOrganizationInvoiceHeavyLogQuery(ctx, func(tx *gorm.DB) error {
		if err := tx.Exec("SET LOCAL max_parallel_workers_per_gather = 0").Error; err != nil {
			return err
		}
		return organizationInvoiceDiscountCandidates(tx.Model(&Log{}), ids).Select(organizationInvoiceDiscountColumns).
			Where("created_at >= ? AND created_at < ? AND id <= ?", max(slice.start, source.clearedBefore), slice.endExclusive, source.logId).
			Order("created_at, id").Limit(limit).Scan(&rows).Error
	}, &sql.TxOptions{ReadOnly: true})
	return rows, err
}
