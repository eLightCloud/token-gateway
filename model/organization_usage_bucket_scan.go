package model

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sort"
	"time"

	"gorm.io/gorm"
)

// computeOrganizationUsageBucketCells derives usage and historical money from
// each row in the same bounded source read before the source fence is checked.
func computeOrganizationUsageBucketCells(ctx context.Context, windows []OrganizationMember, tiles []organizationUsageTile) ([][]OrganizationUsageCell, error) {
	ctx, finish := observeOrganizationStatsPhase(ctx, "source")
	defer finish()
	type cellKey struct {
		userID, channelID, logType int
		model                      string
	}
	type usageCell struct {
		OrganizationUsageCell
		money HistoricalBillTotals
	}
	merged := make([]map[cellKey]*usageCell, len(tiles))
	for i := range merged {
		merged[i] = make(map[cellKey]*usageCell)
	}
	rangeTile := organizationUsageTile{start: tiles[0].start, end: tiles[len(tiles)-1].end}
	var totalCells int64
	for batch := range slices.Chunk(windows, organizationUsageMemberBatchSize) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		err := withOrganizationInvoiceHeavyLogQuery(ctx, func(tx *gorm.DB) error {
			query := excludeLegacyBillingDiagnostics(tx.Model(&Log{})).Where("type = ?", LogTypeConsume)
			query = applyOrganizationUsageMemberWindows(query, batch, rangeTile)
			rows, err := query.Select("created_at, user_id, COALESCE(model_name, ''), COALESCE(channel_id, 0), type, COALESCE(quota, 0), COALESCE(prompt_tokens, 0), COALESCE(completion_tokens, 0), other").Rows()
			if err != nil {
				return err
			}
			defer rows.Close()
			for rows.Next() {
				var key cellKey
				var at, quota, prompt, completion int64
				var other *string
				if err := rows.Scan(&at, &key.userID, &key.model, &key.channelID, &key.logType, &quota, &prompt, &completion, &other); err != nil {
					return err
				}
				bucket := sort.Search(len(tiles), func(i int) bool { return tiles[i].end > at })
				if bucket == len(tiles) || at < tiles[bucket].start {
					return fmt.Errorf("usage source returned an unexpected time bucket")
				}
				cell := merged[bucket][key]
				if cell == nil {
					if totalCells >= organizationUsageSliceCellCap() {
						return ErrOrganizationUsageSliceCapacity
					}
					cell = &usageCell{OrganizationUsageCell: OrganizationUsageCell{UserId: key.userID, ChannelId: key.channelID, LogType: key.logType, ModelName: key.model}}
					merged[bucket][key] = cell
					totalCells++
				}
				for _, sum := range [...]struct {
					total  *int64
					amount int64
				}{
					{&cell.Quota, quota}, {&cell.RequestCount, 1}, {&cell.PromptTokens, prompt}, {&cell.CompletionTokens, completion},
				} {
					*sum.total, err = addOrganizationInvoiceSignedQuota(*sum.total, sum.amount)
					if err != nil {
						return err
					}
				}
				cell.money.observeLog(key.logType, quota, other)
			}
			return rows.Err()
		})
		if err != nil {
			return nil, err
		}
	}
	result := make([][]OrganizationUsageCell, len(tiles))
	for i, cells := range merged {
		for _, cell := range cells {
			cell.HistoricalCNY = cell.money.ConsumeCNY.String()
			cell.HistoricalCount = cell.money.Recorded
			result[i] = append(result[i], cell.OrganizationUsageCell)
		}
	}
	return result, nil
}

// ensureNext coalesces only adjacent, uncached normal buckets of one day.
// Historical day slices and timeout subdivisions retain the existing path.
func (build *organizationUsageBuildDependencies) ensureNext(ctx context.Context, tiles []organizationUsageTile) (int, error) {
	first := tiles[0]
	maximum := build.scanBuckets
	fence, err := build.sourceFence(ctx, first)
	if err != nil {
		return 0, err
	}
	count := 0
	for _, tile := range tiles[:min(len(tiles), maximum)] {
		if tile.end-tile.start != organizationUsageBucketSeconds() || organizationUsageDayKey(tile.start) != fence.Day ||
			(count > 0 && tiles[count-1].end != tile.start) {
			break
		}
		if _, reusable := build.reusable(tile, fence); reusable {
			break
		}
		count++
	}
	if count < 2 {
		_, err := build.ensure(ctx, first)
		return 1, err
	}
	group := tiles[:count]
	rangeTile := organizationUsageTile{start: first.start, end: group[len(group)-1].end}
	// Bound the entire group (scan AND persistence), leaving time for a
	// single-bucket fallback after a dense scan or a rolled-back write.
	groupCtx, cancel := context.WithTimeout(ctx, min(5*time.Second, organizationStatsUnitBudget(ctx)/2))
	defer cancel()
	cells, err := computeOrganizationUsageBucketCells(groupCtx, organizationUsageMemberWindows(build.members, rangeTile), group)
	if err != nil {
		if ctx.Err() == nil && (errors.Is(err, ErrOrganizationUsageSliceCapacity) || isOrganizationInvoiceSliceTimeout(err)) {
			build.scanBuckets = 1
			_, err = build.ensure(ctx, first)
			return 1, err
		}
		return 0, err
	}
	err = organizationStatsDB(groupCtx, DB).Transaction(func(tx *gorm.DB) error {
		if err := validateHeavyStatsPermitTx(tx, groupCtx); err != nil {
			return err
		}
		current, err := lockOrganizationUsageSourceTx(tx, build.organizationId, fence.Day)
		if err != nil {
			return err
		}
		if current.Members != fence.Members || current.Revision != fence.Revision {
			return ErrOrganizationUsageBuildSuperseded
		}
		if err := organizationUsageSourceReadyTx(tx, build.organizationId, rangeTile.start, rangeTile.end); err != nil {
			return err
		}
		for i, tile := range group {
			hash := organizationUsageMemberHash(organizationUsageMemberWindows(build.members, tile))
			if _, err := persistOrganizationUsageSliceTx(tx, build.organizationId, tile, hash, cells[i], fence.Revision); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		if groupCtx.Err() != nil {
			err = groupCtx.Err()
		}
		if ctx.Err() == nil && isOrganizationInvoiceSliceTimeout(err) {
			build.scanBuckets = 1
			_, err = build.ensure(ctx, first)
			return 1, err
		}
	}
	if err == nil {
		recordOrganizationStatsProgress(ctx)
	}
	return count, err
}
