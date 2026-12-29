package model

import (
	"context"
	"database/sql"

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

	// The covering (created_at,id) index supplies just the last key of a
	// bounded physical page. Read candidates inside that exact range, without
	// transferring every header to the client and sending it back in an IN list.
	pageSize := min(organizationInvoiceDefaultReadBatchSize, organizationStatsReadBatchSize(ctx))
	limit := min(1000, pageSize)
	rawPages := context.WithValue(ctx, organizationInvoiceWideReadKey{}, true)
	for {
		if err := organizationStatsCheckBoundary(ctx); err != nil {
			return saveProgress(err)
		}
		var boundary []Log
		var rows []organizationInvoiceExpenseLog
		err := withOrganizationInvoiceHeavyLogQuery(rawPages, func(tx *gorm.DB) error {
			window := tx.Model(&Log{}).Where("created_at >= ? AND created_at < ? AND id <= ?",
				max(slot.slice.start, source.clearedBefore, afterAt), slot.slice.endExclusive, source.logId)
			window = applyOrganizationLogKeyset(window, afterAt, afterId, false).Order("created_at, id").Session(&gorm.Session{})
			if err := window.Select("created_at,id").Offset(pageSize - 1).Limit(1).Find(&boundary).Error; err != nil {
				return err
			}
			query := organizationInvoiceDiscountCandidates(window, ids)
			if len(boundary) != 0 {
				end := boundary[0]
				query = query.Where("created_at <= ? AND (created_at, id) <= (?, ?)", end.CreatedAt, end.CreatedAt, end.Id)
			}
			return query.Select(organizationInvoiceDiscountColumns).Limit(limit).Scan(&rows).Error
		}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
		if err != nil {
			return saveProgress(err)
		}
		for _, row := range rows {
			if err := accumulator.add(row, members[row.UserId], slot.slice); err != nil {
				return err
			}
		}
		switch {
		case len(rows) == limit:
			last := rows[len(rows)-1]
			afterAt, afterId = last.CreatedAt, int64(last.Id)
		case len(boundary) != 0:
			afterAt, afterId = boundary[0].CreatedAt, int64(boundary[0].Id)
		default:
			return finishOrganizationInvoiceDiscountDay(ctx, slot.cache, &accumulator, source, mergeDay)
		}
	}
}
