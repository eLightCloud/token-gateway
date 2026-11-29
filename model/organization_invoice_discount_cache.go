package model

import (
	"context"

	"github.com/QuantumNous/new-api/common"
	"gorm.io/gorm"
)

const (
	organizationInvoiceDiscountCacheScope    = "discount-v1:"
	organizationInvoiceDiscountCacheMaxBytes = 1 << 20
)

// Rows follow first occurrence in log order. LastGroupFirstSeen preserves the
// period-wide capacity check when the final distinct group fills the limit.
// An empty non-nil Rows records a completed check with no verified evidence.
type organizationInvoiceDiscountDay struct {
	Rows               []OrganizationInvoiceDiscountRow `json:"rows"`
	LastGroupFirstSeen bool                             `json:"last_group_first_seen,omitempty"`
}

type organizationInvoiceDiscountDaySlot struct {
	slice organizationInvoiceTimeSlice
	cache *OrganizationInvoiceDayCache
	day   organizationInvoiceDiscountDay
}

func collectOrganizationInvoiceChargeDiscounts(ctx context.Context, org int, period OrganizationInvoicePeriod, ids []int, members map[int][]OrganizationMember, source *organizationInvoiceSource) (map[organizationInvoiceDiscountKey]OrganizationInvoiceDiscountRow, error) {
	slices := organizationInvoiceDaySlices(period)
	days := make([]organizationInvoiceDiscountDaySlot, 0, len(slices))
	for _, slice := range slices {
		slice.start = max(slice.start, period.StartTimestamp)
		// Use the ordinary day-cache watermark and invalidation rules, with a
		// distinct scope so wallet or usage writes cannot advance this result.
		cache, err := loadOrganizationInvoiceDayCache(ctx, org, slice, source, organizationInvoiceDiscountCacheScope+source.scopeHash)
		if err != nil {
			return nil, err
		}
		var day organizationInvoiceDiscountDay
		if len(cache.Usage) > 0 {
			if err := common.Unmarshal(cache.Usage, &day); err != nil {
				return nil, err
			}
		}
		days = append(days, organizationInvoiceDiscountDaySlot{slice: slice, cache: cache, day: day})
	}

	charges := make(map[organizationInvoiceDiscountKey]OrganizationInvoiceDiscountRow)
	mergeDay := func(day organizationInvoiceDiscountDay) error {
		for i, row := range day.Rows {
			if len(charges) >= organizationInvoiceExportDetailLimit {
				return errOrganizationInvoiceDiscountCapacity
			}
			if err := mergeOrganizationInvoiceDiscountRow(charges, row); err != nil {
				return err
			}
			if len(charges) == organizationInvoiceExportDetailLimit && (i != len(day.Rows)-1 || !day.LastGroupFirstSeen) {
				return errOrganizationInvoiceDiscountCapacity
			}
		}
		return nil
	}

	for start := 0; start < len(days); {
		if err := organizationStatsCheckBoundary(ctx); err != nil {
			return nil, err
		}
		if days[start].day.Rows != nil {
			if source.metrics != nil {
				source.metrics.DiscountDayCacheHits++
			}
			if err := mergeDay(days[start].day); err != nil {
				return nil, err
			}
			start++
			continue
		}

		end := start + 1
		for end < len(days) && days[end].day.Rows == nil {
			end++
		}
		if source.metrics != nil {
			source.metrics.DiscountDaysScanned += int64(end - start)
		}
		if err := fillOrganizationInvoiceDiscountDays(ctx, days[start:end], ids, members, source, mergeDay); err != nil {
			return nil, err
		}
		start = end
	}
	return charges, nil
}

func fillOrganizationInvoiceDiscountDays(ctx context.Context, days []organizationInvoiceDiscountDaySlot, ids []int, members map[int][]OrganizationMember, source *organizationInvoiceSource, mergeDay func(organizationInvoiceDiscountDay) error) error {
	size := len(days)
	for len(days) > 0 {
		if err := organizationStatsCheckBoundary(ctx); err != nil {
			return err
		}
		size = min(size, len(days))
		if source.metrics != nil {
			source.metrics.DiscountScanRanges++
		}
		completed, err := scanOrganizationInvoiceDiscountRange(ctx, days[:size], ids, members, source, mergeDay)
		if err == nil {
			days = days[size:]
			continue
		}
		if ctx.Err() != nil || size == 1 || !isOrganizationInvoiceSliceTimeout(err) {
			return err
		}
		// Retain completed days and retry only the unfinished suffix in smaller ranges.
		size = max(1, (size-completed+1)/2)
		days = days[completed:]
	}
	return nil
}

func scanOrganizationInvoiceDiscountRange(ctx context.Context, days []organizationInvoiceDiscountDaySlot, ids []int, members map[int][]OrganizationMember, source *organizationInvoiceSource, mergeDay func(organizationInvoiceDiscountDay) error) (int, error) {
	charges := make(map[organizationInvoiceDiscountKey]OrganizationInvoiceDiscountRow)
	order := make([]organizationInvoiceDiscountKey, 0)
	completed := 0
	lastGroupFirstSeen := false
	finishDay := func() error {
		day := organizationInvoiceDiscountDay{
			Rows:               make([]OrganizationInvoiceDiscountRow, 0, len(order)),
			LastGroupFirstSeen: lastGroupFirstSeen,
		}
		for _, key := range order {
			day.Rows = append(day.Rows, charges[key])
		}
		payload, err := common.Marshal(day)
		if err != nil {
			return err
		}
		// Keep a single cache write below common database packet limits.
		if len(payload) <= organizationInvoiceDiscountCacheMaxBytes {
			if err := saveOrganizationInvoiceDayCache(ctx, days[completed].cache, map[string]any{"usage": payload}); err != nil {
				return err
			}
		}
		if err := mergeDay(day); err != nil {
			return err
		}
		completed++
		clear(charges)
		order = order[:0]
		lastGroupFirstSeen = false
		return nil
	}
	err := forEachOrganizationInvoiceKeysetBatch[organizationInvoiceExpenseLog](ctx,
		[]string{"id", "user_id", "created_at", "type", "quota", "model_name", "other"},
		func(q *gorm.DB) *gorm.DB {
			return excludeLegacyBillingDiagnostics(q).Where("user_id IN ? AND created_at >= ? AND created_at < ? AND type = ?", ids,
				max(days[0].slice.start, source.clearedBefore), days[len(days)-1].slice.endExclusive, LogTypeConsume).
				Where("other LIKE ? AND other LIKE ?", organizationInvoiceDiscountBaseQuotaPattern, organizationInvoiceDiscountPricingVersionPattern)
		},
		func(rows []organizationInvoiceExpenseLog) error {
			for _, log := range rows {
				for log.CreatedAt >= days[completed].slice.endExclusive {
					if err := finishDay(); err != nil {
						return err
					}
				}
				if !organizationInvoiceSliceOwnsConsumption(members[log.UserId], days[completed].slice, log.UserId, log.CreatedAt) {
					continue
				}
				row, valid := organizationInvoiceDiscountEvidence(log)
				if !valid {
					continue
				}
				if len(charges) >= organizationInvoiceExportDetailLimit {
					return errOrganizationInvoiceDiscountCapacity
				}
				key := organizationInvoiceDiscountKey{row.UserID, row.Model, row.Source, row.Ratio}
				_, exists := charges[key]
				lastGroupFirstSeen = !exists
				if !exists {
					order = append(order, key)
				}
				if err := mergeOrganizationInvoiceDiscountRow(charges, row); err != nil {
					return err
				}
			}
			return nil
		})
	if err != nil {
		return completed, err
	}
	for completed < len(days) {
		if err := finishDay(); err != nil {
			return completed, err
		}
	}
	return completed, nil
}
