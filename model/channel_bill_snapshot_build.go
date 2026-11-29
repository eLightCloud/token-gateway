package model

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"math/bits"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const channelBillSnapshotBatch = 1000
const channelBillSnapshotDenseSecond = 16000

func ChannelBillSnapshotEnabled() bool {
	common.OptionMapRWMutex.RLock()
	defer common.OptionMapRWMutex.RUnlock()
	return common.OptionMap[operation_setting.ChannelBillSnapshotOptionKey] != "false"
}

func QueueChannelBillSnapshotRange(ctx context.Context, from, until int64) error {
	if until <= from {
		return nil
	}
	start := BillingCalendarDay(time.Unix(from, 0)).Unix()
	var existing []int64
	if err := DB.WithContext(ctx).Model(&ChannelBillDay{}).Where("day_start >= ? AND day_start < ?", start, until).Pluck("day_start", &existing).Error; err != nil {
		return err
	}
	known := make(map[int64]bool, len(existing))
	for _, day := range existing {
		known[day] = true
	}
	days := make([]ChannelBillDay, 0, (until-start)/billingDaySeconds+1)
	for at := start; at < until; at += billingDaySeconds {
		if !known[at] {
			days = append(days, ChannelBillDay{Day: at})
		}
	}
	if len(days) == 0 {
		return nil
	}
	return DB.WithContext(ctx).Clauses(clause.OnConflict{DoNothing: true}).CreateInBatches(days, 50).Error
}

// BuildNextChannelBillSnapshot resumes one bounded batch. Only published
// generations are exposed and no source lock spans batches.
func QueueRecentChannelBillSnapshots(ctx context.Context, now time.Time) error {
	day := BillingCalendarDay(now)
	month := time.Date(day.Year(), day.Month(), 1, 0, 0, 0, 0, day.Location())
	return QueueChannelBillSnapshotRange(ctx, month.AddDate(0, -1, 0).Unix(), day.Unix()+1)
}

func BuildNextChannelBillSnapshot(ctx context.Context, now time.Time) (bool, error) {
	if err := organizationStatsCheckBoundary(ctx); err != nil {
		return false, err
	}
	today := BillingCalendarDay(now).Unix()
	yesterday := today - billingDaySeconds
	window := today + int64(now.Sub(time.Unix(today, 0)).Truncate(BillingTodaySnapshotInterval)/time.Second)
	var day ChannelBillDay
	query := DB.WithContext(ctx).Where("retry_at <= ? AND day_start <= ?", now.Unix(), today).
		Where("day_start = ? AND (generation = '' OR covered_until < ? OR COALESCE(quota_per_usd, '') = '' OR COALESCE(consumption_generation, '') = '') OR day_start = ? AND (checked_at < ? OR dirty_at > 0) OR day_start < ? AND (generation = '' OR staging <> '' OR dirty_at > 0 OR COALESCE(quota_per_usd, '') = '' OR COALESCE(consumption_generation, '') = '')",
			yesterday, today, today, window, today).
		Clauses(clause.OrderBy{Expression: clause.Expr{SQL: "CASE WHEN day_start = ? THEN 0 WHEN day_start = ? THEN 1 ELSE 2 END, day_start DESC", Vars: []any{yesterday, today}}}).
		Limit(1)
	if err := query.Find(&day).Error; err != nil {
		return false, err
	}
	if day.Day == 0 {
		queued, err := queueOlderChannelBillMonth(ctx, now)
		if err != nil || queued {
			return queued, err
		}
		// Reconcile one previously published day at a time, including imports
		// and late commits that predate the last observed source ID.
		if err := DB.WithContext(ctx).Where("day_start < ? AND checked_at < ? AND retry_at <= ?", today, now.Add(-24*time.Hour).Unix(), now.Unix()).
			Order("checked_at asc, day_start desc").Limit(1).Find(&day).Error; err != nil {
			return false, err
		}
	}
	if day.Day == 0 {
		return false, nil
	}
	if err := buildChannelBillBatch(ctx, day, now); err != nil {
		if ctx.Err() == nil {
			err = errors.Join(err, DB.WithContext(ctx).Model(&ChannelBillDay{}).Where("day_start = ?", day.Day).
				Update("retry_at", now.Add(time.Minute).Unix()).Error)
		}
		return false, err
	}
	return true, nil
}

func queueOlderChannelBillMonth(ctx context.Context, now time.Time) (bool, error) {
	today := BillingCalendarDay(now)
	recent := time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, today.Location()).AddDate(0, -1, 0).Unix()
	var registered []int64
	if err := DB.WithContext(ctx).Model(&ChannelBillDay{}).Where("day_start <= ?", recent).Order("day_start DESC").Pluck("day_start", &registered).Error; err != nil {
		return false, err
	}
	if len(registered) == 0 || registered[0] != recent {
		return false, nil
	}
	oldestDay := recent
	for _, day := range registered[1:] {
		if day != oldestDay-billingDaySeconds {
			break
		}
		oldestDay = day
	}
	cleared, err := channelBillCoverage(DB.WithContext(ctx), now.Unix(), false)
	if err != nil || (cleared > 0 && oldestDay <= BillingCalendarDay(time.Unix(cleared, 0)).Unix()) {
		return false, err
	}
	read, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	var first struct{ CreatedAt int64 }
	err = LOG_DB.WithContext(read).Model(&Log{}).Select("created_at").Where("type = ? AND created_at >= ? AND created_at < ?", LogTypeConsume, max(cleared, int64(1)), oldestDay).
		Order("created_at").Limit(1).Find(&first).Error
	if err != nil {
		return false, err
	}
	var attempt ChannelBillAttempt
	if err := DB.WithContext(read).Select("occurred_at").Where("occurred_at >= ? AND occurred_at < ?", max(cleared, int64(1)), oldestDay).
		Order("occurred_at").Limit(1).Find(&attempt).Error; err != nil {
		return false, err
	}
	if attempt.OccurredAt > 0 && (first.CreatedAt == 0 || attempt.OccurredAt < first.CreatedAt) {
		first.CreatedAt = attempt.OccurredAt
	}
	if first.CreatedAt == 0 {
		return false, nil
	}
	prior := time.Unix(oldestDay, 0).In(BillingDailyPilotZone).AddDate(0, 0, -1)
	month := time.Date(prior.Year(), prior.Month(), 1, 0, 0, 0, 0, prior.Location())
	return true, QueueChannelBillSnapshotRange(ctx, month.Unix(), oldestDay)
}

func buildChannelBillBatch(ctx context.Context, day ChannelBillDay, now time.Time) error {
	gen, from, until := day.Staging, day.StagingNext, day.StagingUntil
	started, verify := day.StagingStarted, day.StagingVerify
	if gen == "" {
		gen, from, until = common.GetUUID(), day.Day, min(day.Day+billingDaySeconds, now.Unix()+1)
		started = now.UnixNano()
	}
	cleared, err := channelBillCoverage(DB.WithContext(ctx), now.Unix(), false)
	if err != nil {
		return err
	}
	limited := !common.LogConsumeEnabled || day.Day < cleared
	if day.Staging == "" {
		verify = day.Generation != "" && day.QuotaPerUSD != "" && day.Until == until && day.DirtyAt == 0 && day.Limited == limited
	}
	to := min(from+3600, until)
	var entries []ChannelBillSnapshotEntry
	for {
		limit := channelBillSnapshotBatch
		if to-from == 1 {
			limit = channelBillSnapshotDenseSecond
		}
		readCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		entries, err = nil, nil
		if logFrom := max(from, cleared); logFrom < to {
			entries, err = scanChannelBillSnapshotBatch(readCtx, gen, logFrom, to, limit)
		}
		if err == nil && len(entries) <= limit {
			err = WithBillingStatementMainRead(readCtx, func(tx *gorm.DB) error {
				var attempts []struct {
					ChannelBillAttempt
					VersionedCost string
				}
				if err := tx.Table("channel_bill_attempts AS a").
					Select("a.*, COALESCE(e.payload, '') AS versioned_cost").
					Joins("LEFT JOIN channel_bill_cost_evidences AS e ON e.attempt_id = a.id AND e.revision = a.cost_revision").
					Where("a.occurred_at >= ? AND a.occurred_at < ?", from, to).Limit(limit + 1).Find(&attempts).Error; err != nil {
					return err
				}
				for _, attempt := range attempts {
					entries = append(entries, ChannelBillSnapshotEntry{Generation: gen, At: attempt.OccurredAt, ChannelID: attempt.ChannelID, Model: attempt.Model, Request: attempt.Request, Upstream: common.BoundedUpstreamRequestID(attempt.Upstream), Prompt: attempt.Prompt, Completion: attempt.Completion, Test: attempt.Test, Dispatch: true, AttemptID: attempt.ID, Outcome: attempt.Outcome, CostEvidence: attempt.VersionedCost, ActorID: attempt.ActorID, Trigger: attempt.Trigger, TaskID: attempt.TaskID})
				}
				if day.Generation == "" || from >= cleared || len(entries) > limit {
					return nil
				}
				// Current costs come from live attempts. A consistent read of the
				// published generation keeps dispatches removed by retention and
				// legacy tests whose original log has been cleared.
				var retained []ChannelBillSnapshotEntry
				if err := tx.Model(&ChannelBillSnapshotEntry{}).
					Where("generation = ? AND occurred_at >= ? AND occurred_at < ?", day.Generation, from, min(to, cleared)).
					Where("(test = ? AND dispatch = ?) OR (dispatch = ? AND NOT EXISTS (?))", true, false, true,
						tx.Model(&ChannelBillAttempt{}).Select("1").Where("channel_bill_attempts.id = channel_bill_snapshot_entries.attempt_id")).
					Limit(limit - len(entries) + 1).Find(&retained).Error; err != nil {
					return err
				}
				for i := range retained {
					retained[i].ID, retained[i].Generation = 0, gen
				}
				entries = append(entries, retained...)
				return nil
			})
		}
		cancel()
		if err != nil {
			if errors.Is(err, context.DeadlineExceeded) && ctx.Err() == nil && to-from > 1 {
				to = from + (to-from)/2
				continue
			}
			return err
		}
		if len(entries) <= limit {
			break
		}
		if to-from == 1 {
			return fmt.Errorf("channel bill source batch at %d exceeds its read limit", from)
		}
		to = from + (to-from)/2
	}
	var fingerprint, consumptionFingerprint [32]byte
	if _, err := hex.Decode(fingerprint[:], []byte(day.StagingDigest)); err != nil {
		return err
	}
	if _, err := hex.Decode(consumptionFingerprint[:], []byte(day.StagingConsumptionDigest)); err != nil {
		return err
	}
	for _, entry := range entries {
		value, err := common.Marshal([]any{entry.At, entry.ChannelID, entry.Model, entry.Request, entry.Upstream, entry.Quota, entry.Prompt, entry.Completion, entry.Test, entry.Dispatch, entry.AttemptID, entry.Outcome, entry.CostEvidence, entry.ActorID, entry.Trigger, entry.TaskID})
		if err != nil {
			return err
		}
		part := sha256.Sum256(value)
		addChannelBillFingerprint(&fingerprint, part)
		if !entry.Test && !entry.Dispatch {
			addChannelBillFingerprint(&consumptionFingerprint, part)
		}
	}
	digest := hex.EncodeToString(fingerprint[:])
	consumptionDigest := hex.EncodeToString(consumptionFingerprint[:])
	return DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := validateHeavyStatsPermitTx(tx, ctx); err != nil {
			return err
		}
		var locked ChannelBillDay
		if err := lockForUpdate(tx).First(&locked, "day_start = ?", day.Day).Error; err != nil {
			return err
		}
		if locked.Staging != day.Staging || locked.StagingNext != day.StagingNext || locked.CheckedAt != day.CheckedAt {
			return nil
		}
		if !verify && len(entries) > 0 {
			groups, err := groupChannelBillSnapshotEntries(entries)
			if err != nil {
				return err
			}
			if err := tx.CreateInBatches(entries, 50).Error; err != nil {
				return err
			}
			if err := tx.CreateInBatches(groups, 50).Error; err != nil {
				return err
			}
		}
		if to < until {
			return tx.Model(&locked).Updates(map[string]any{"staging": gen, "staging_digest": digest, "staging_consumption_digest": consumptionDigest, "staging_next": to, "staging_until": until, "staging_started": started, "staging_verify": verify, "retry_at": 0}).Error
		}
		updates := map[string]any{"checked_at": now.Unix(), "retry_at": 0, "staging": "", "staging_digest": "", "staging_consumption_digest": "", "staging_next": 0, "staging_until": 0, "staging_started": 0, "staging_verify": false}
		if verify {
			if locked.Digest != digest || locked.Limited != limited {
				updates["dirty_at"] = max(locked.DirtyAt, started)
			}
			if (locked.ConsumptionDigest != "" && locked.ConsumptionDigest != consumptionDigest) || locked.Limited != limited {
				updates["consumption_dirty_at"] = max(locked.ConsumptionDirtyAt, started)
			} else if locked.ConsumptionDigest == "" && locked.Digest == digest {
				updates["consumption_digest"] = consumptionDigest
			}
			return tx.Model(&locked).Updates(updates).Error
		}
		if locked.DirtyAt > started {
			if err := tx.Create(&ChannelBillRetiredSnapshot{Generation: gen}).Error; err != nil {
				return err
			}
			return tx.Model(&locked).Updates(updates).Error
		}
		updates["dirty_at"], updates["consumption_dirty_at"] = 0, 0
		if locked.QuotaPerUSD == "" {
			unit, err := channelBillUnit()
			if err != nil {
				return err
			}
			updates["quota_per_usd"] = unit.String()
		}
		nextOperations, nextConsumption := locked.Generation, locked.ConsumptionGeneration
		if locked.Digest != digest || locked.Until != until || locked.Limited != limited || nextOperations == "" {
			nextOperations = gen
			updates["generation"], updates["digest"], updates["covered_until"], updates["limited"] = gen, digest, until, limited
			if err := publishChannelBillCatalog(tx, gen, day.Day); err != nil {
				return err
			}
		}
		if locked.ConsumptionDigest != consumptionDigest || locked.Until != until || locked.Limited != limited || nextConsumption == "" {
			nextConsumption = gen
			if nextOperations != gen && locked.Digest == digest {
				nextConsumption = nextOperations
			}
			updates["consumption_generation"], updates["consumption_digest"] = nextConsumption, consumptionDigest
		}
		for generation := range map[string]struct{}{gen: {}, locked.Generation: {}, locked.ConsumptionGeneration: {}} {
			if generation != "" && generation != nextOperations && generation != nextConsumption {
				if err := tx.Create(&ChannelBillRetiredSnapshot{Generation: generation}).Error; err != nil {
					return err
				}
			}
		}
		return tx.Model(&locked).Updates(updates).Error
	})
}

func addChannelBillFingerprint(fingerprint *[32]byte, part [32]byte) {
	var carry uint64
	for i := 0; i < len(fingerprint); i += 8 {
		var sum uint64
		sum, carry = bits.Add64(binary.LittleEndian.Uint64(fingerprint[i:]), binary.LittleEndian.Uint64(part[i:]), carry)
		binary.LittleEndian.PutUint64(fingerprint[i:], sum)
	}
}

func scanChannelBillSnapshotBatch(ctx context.Context, generation string, from, until int64, limit int) ([]ChannelBillSnapshotEntry, error) {
	condition, args := legacyBillingDiagnosticSQL()
	query := channelBillLogs(LOG_DB.WithContext(ctx), ChannelBillScope{From: from, Until: until}).
		Select("created_at, COALESCE(channel_id,0), COALESCE(model_name,''), COALESCE(request_id,''), COALESCE(upstream_request_id,''), COALESCE(quota,0), COALESCE(prompt_tokens,0), COALESCE(completion_tokens,0), CASE WHEN "+condition+" THEN 1 ELSE 0 END", args...).
		Limit(limit + 1)
	rows, err := query.Rows()
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	entries := make([]ChannelBillSnapshotEntry, 0, channelBillSnapshotBatch)
	for rows.Next() {
		entry := ChannelBillSnapshotEntry{Generation: generation}
		var diagnostic int
		if err := rows.Scan(&entry.At, &entry.ChannelID, &entry.Model, &entry.Request, &entry.Upstream, &entry.Quota, &entry.Prompt, &entry.Completion, &diagnostic); err != nil {
			return nil, err
		}
		entry.Test = diagnostic != 0
		entry.Upstream = common.BoundedUpstreamRequestID(entry.Upstream)
		entries = append(entries, entry)
	}
	return entries, rows.Err()
}

func groupChannelBillSnapshotEntries(entries []ChannelBillSnapshotEntry) ([]ChannelBillSnapshotGroup, error) {
	type groupKey struct {
		channelBillSnapshotKey
		generation string
		test       bool
		dispatch   bool
	}
	totals := make(map[groupKey]ChannelBillTotals)
	for _, entry := range entries {
		key := groupKey{channelBillSnapshotKey{entry.ChannelID, entry.Model}, entry.Generation, entry.Test, entry.Dispatch}
		total := totals[key]
		value := ChannelBillTotals{Quota: entry.Quota, Records: 1, Prompt: entry.Prompt, Completion: entry.Completion}
		if entry.CostEvidence != "" {
			var cost ChannelBillCost
			if err := common.UnmarshalJsonStr(entry.CostEvidence, &cost); err != nil {
				return nil, err
			}
			value.CostEvidence = 1
			if cost.USD != "" {
				value.CostKnown = 1
				value.CostUSD = cost.USD
				switch cost.Source {
				case "reconciled":
					value.CostReconciled = cost.USD
				case "provider":
					value.CostReported = cost.USD
				case "estimate":
					value.CostEstimated = cost.USD
				}
			}
		}
		if err := total.add(value); err != nil {
			return nil, err
		}
		totals[key] = total
	}
	groups := make([]ChannelBillSnapshotGroup, 0, len(totals))
	for key, total := range totals {
		groups = append(groups, ChannelBillSnapshotGroup{Generation: key.generation, ChannelID: key.channel, Model: key.model, Test: key.test, Dispatch: key.dispatch,
			Quota: total.Quota, Records: total.Records, Prompt: total.Prompt, Completion: total.Completion, CostUSD: total.CostUSD, CostKnown: total.CostKnown, CostEvidence: total.CostEvidence, CostReconciled: total.CostReconciled, CostReported: total.CostReported, CostEstimated: total.CostEstimated})
	}
	return groups, nil
}

func publishChannelBillCatalog(tx *gorm.DB, generation string, day int64) error {
	var ids []int
	if err := tx.Model(&ChannelBillSnapshotGroup{}).Where("generation = ?", generation).Distinct("channel_id").Pluck("channel_id", &ids).Error; err != nil {
		return err
	}
	if len(ids) == 0 {
		return nil
	}
	var channels []Channel
	if err := tx.Select("id", "name").Where("id IN ?", ids).Find(&channels).Error; err != nil {
		return err
	}
	names := make(map[int]string, len(channels))
	for _, channel := range channels {
		names[channel.Id] = channel.Name
	}
	for _, id := range ids {
		row := ChannelBillCatalogEntry{ChannelID: id, FirstAt: day, Name: names[id]}
		if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&row).Error; err != nil {
			return err
		}
		if err := tx.Model(&ChannelBillCatalogEntry{}).Where("channel_id = ? AND first_at > ?", id, day).Update("first_at", day).Error; err != nil {
			return err
		}
		if row.Name != "" {
			if err := tx.Model(&ChannelBillCatalogEntry{}).Where("channel_id = ? AND name <> ?", id, row.Name).Update("name", row.Name).Error; err != nil {
				return err
			}
		}
	}
	return nil
}

func markChannelBillLateLog(ctx context.Context, db *gorm.DB, at int64, consumption bool) error {
	now := time.Now()
	today := BillingCalendarDay(now).Unix()
	if at <= 0 || at >= today {
		return nil
	}
	day := BillingCalendarDay(time.Unix(at, 0)).Unix()
	if db == nil {
		return gorm.ErrInvalidDB
	}
	stamp := now.UnixNano()
	updates := map[string]any{"dirty_at": gorm.Expr("CASE WHEN dirty_at > ? THEN dirty_at ELSE ? END", stamp, stamp)}
	if consumption {
		updates["consumption_dirty_at"] = gorm.Expr("CASE WHEN consumption_dirty_at > ? THEN consumption_dirty_at ELSE ? END", stamp, stamp)
	}
	return db.WithContext(ctx).Model(&ChannelBillDay{}).Where("day_start = ?", day).Updates(updates).Error
}
