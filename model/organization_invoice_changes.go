package model

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/QuantumNous/new-api/common"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type organizationInvoiceDayChange struct{ first, logID int64 }
type organizationInvoiceChangedDays map[int64]organizationInvoiceDayChange

func (days organizationInvoiceChangedDays) add(at, logID int64) {
	if at <= 0 {
		return
	}
	day := organizationInvoiceEvidenceDay(at)
	change := days[day]
	if change.first == 0 || at < change.first {
		change.first = at
	}
	change.logID = max(change.logID, logID)
	days[day] = change
}

// Log pages can overlap older frozen generations. Only replace a publication
// if the changed day and its actual cutoff include the incoming fact. A zero
// logID denotes changed evidence behind the cursor or a task-only update.
func (days organizationInvoiceChangedDays) invalidate(tx *gorm.DB, org int, owner *OrganizationInvoicePeriodSummary) error {
	ordered := slices.Sorted(maps.Keys(days))
	var earliest int64
	for _, day := range ordered {
		change := days[day]
		bills := tx.Model(&OrganizationInvoicePeriodSummary{}).
			Where("organization_id = ? AND calculation_version = ? AND period_start = ? AND period_end = ?", org, OrganizationInvoiceSummaryCalculationVersion, day, day+billingDaySeconds-1).
			Where("source_as_of = 0 OR source_as_of >= ?", change.first).
			Where("status IN ?", []OrganizationInvoiceSummaryStatus{OrganizationInvoiceSummaryStatusReady, OrganizationInvoiceSummaryStatusBuilding, OrganizationInvoiceSummaryStatusFailed})
		if owner != nil {
			bills = bills.Where("id <> ?", owner.Id)
		}
		if change.logID > 0 {
			// A claim without a frozen head has not read any source pages yet.
			bills = bills.Where("(log_high_watermark IS NULL AND status = ?) OR log_high_watermark < ?", OrganizationInvoiceSummaryStatusReady, change.logID)
		}
		result := bills.Updates(map[string]any{"status": OrganizationInvoiceSummaryStatusInvalidated, "payload": nil, "wallet_payload": nil, "error": "invoice source evidence changed", "updated_at": common.GetTimestamp()})
		if result.Error != nil {
			return result.Error
		}
		if (result.RowsAffected > 0 || (owner != nil && change.logID == 0)) && earliest == 0 {
			earliest = day
		}
	}
	if earliest > 0 {
		if err := markOrganizationInvoiceWalletDependents(tx, org, earliest); err != nil {
			return err
		}
	}
	for _, day := range ordered {
		cache := tx.Model(&OrganizationInvoiceDayCache{}).
			Where("organization_id = ? AND start_at < ? AND end_at > ? AND scope_hash NOT LIKE ? AND scope_hash <> ?", org, day+billingDaySeconds, day, organizationInvoiceTaskAssociationScope+":%", organizationInvoiceWatchScope)
		if days[day].logID > 0 {
			cache = cache.Where("log_id < ?", days[day].logID)
		}
		if err := cache.Updates(map[string]any{"usage": nil, "coverage": nil, "wallet_log_facts": nil, "wallet": nil}).Error; err != nil {
			return err
		}
	}
	return nil
}

// Association chunks can span the missing ID. Restart at the beginning of
// that chunk so reprocessing cannot lose a task or count one twice.
func rewindOrganizationInvoiceLogCursor(tx *gorm.DB, org, user int, first int64) error {
	var cursor OrganizationInvoiceSourceCursor
	if err := lockForUpdate(tx).Where("organization_id = ? AND user_id = ? AND read_head >= ?", org, user, first).Limit(1).Find(&cursor).Error; err != nil || cursor.UserId == 0 {
		return err
	}
	pattern := fmt.Sprintf("%s:%d:%%", organizationInvoiceTaskAssociationScope, user)
	rewind := first - 1
	if cursor.PrefixUntil != 0 {
		rewind = 0
	} else {
		var chunk OrganizationInvoiceDayCache
		if err := tx.Select("id,source_start_id").Where("organization_id = ? AND scope_hash LIKE ? AND log_id >= ?", org, pattern, first).Order("source_start_id").Limit(1).Find(&chunk).Error; err != nil {
			return err
		}
		if chunk.Id > 0 {
			rewind = min(rewind, chunk.SourceStartId)
		}
	}
	if err := tx.Where("organization_id = ? AND scope_hash LIKE ? AND log_id > ?", org, pattern, rewind).Delete(&OrganizationInvoiceDayCache{}).Error; err != nil {
		return err
	}
	return tx.Model(&cursor).Updates(map[string]any{"log_id": min(rewind, cursor.LogId), "revision": gorm.Expr("revision + 1"), "prefix_until": 0, "prefix_head": 0, "prefix_log_id": 0}).Error
}

const organizationInvoiceWatchScope = "daily-source-check"

// Fingerprint persisted task state, including same-second corrections and
// application of an already confirmed expense. No provisional amount or
// current price is used to calculate a charge here.
func (o *organizationInvoiceDayObservation) readTasks(ctx context.Context, ids []int, start, end int64) error {
	hash := sha256.New()
	type receipt struct {
		Id, Origin, Confirmed  int64
		UserId                 int
		KeyRef, Source, Status string
		Amount                 *int64
		Applied, UsagePending  bool
		Quota                  int64
	}
	for _, mj := range []bool{false, true} {
		var after int64
		for len(ids) != 0 {
			if err := organizationStatsCheckBoundary(ctx); err != nil {
				return err
			}
			projection := "id,user_id,invoice_origin_at AS origin,invoice_expense_quota AS amount,invoice_expense_source AS source,invoice_expense_confirmed_at AS confirmed,invoice_expense_applied AS applied,quota,status"
			q := DB.WithContext(ctx).Where("user_id IN ? AND id > ?", ids, after)
			if mj {
				q = q.Model(&Midjourney{}).Select(projection+",mj_id AS key_ref").
					Where("(invoice_origin_at BETWEEN ? AND ?) OR ((invoice_origin_at IS NULL OR invoice_origin_at = 0) AND submit_time >= ? AND submit_time < ?)", start, end, start*1000, (end+1)*1000)
			} else {
				q = q.Model(&Task{}).Select(projection+",task_id AS key_ref,usage_pending").
					Where("(invoice_origin_at BETWEEN ? AND ?) OR ((invoice_origin_at IS NULL OR invoice_origin_at = 0) AND created_at BETWEEN ? AND ?)", start, end, start, end)
			}
			var rows []receipt
			if err := q.Order("id").Limit(128).Find(&rows).Error; err != nil {
				return err
			}
			if len(rows) == 0 {
				break
			}
			b, err := common.Marshal(rows)
			if err != nil {
				return err
			}
			hash.Write(b)
			for _, r := range rows {
				o.LastConfirmed = max(o.LastConfirmed, r.Confirmed)
			}
			after = rows[len(rows)-1].Id
			if len(rows) < 128 {
				break
			}
		}
		hash.Write([]byte{0})
	}
	// A log can commit before its delivery journal is acknowledged. Clearing
	// that pending marker changes coverage even when no other log arrives.
	if err := forEachOrganizationInvoicePendingSettlement(ctx, DB, ids, func(p organizationInvoicePendingSettlement) error {
		if p.PayloadUnknown || (p.Origin >= start && p.Origin <= end) {
			fmt.Fprintf(hash, "%d,", p.Id)
		}
		return nil
	}); err != nil {
		return err
	}
	o.Tasks = hash.Sum(nil)
	return nil
}

// Logs are append-only between retention runs. Counting the captured date
// range on (created_at,id) catches out-of-order commits without reading log
// bodies. A single addition can be located exactly from the two ID totals.
// These are row IDs, never money or usage.
type organizationInvoiceDayObservation struct {
	RowsInDay, IDTotal, FirstID, LastID int64
	LastConfirmed                       int64
	Tasks                               []byte
}

func observeOrganizationInvoiceDay(ctx context.Context, ids []int, start, end int64, head *int64) (organizationInvoiceDayObservation, error) {
	var snapshot organizationInvoiceDayObservation
	err := withOrganizationInvoiceHeavyLogQuery(ctx, func(tx *gorm.DB) error {
		query := tx.Model(&Log{}).Where("created_at BETWEEN ? AND ?", start, end)
		if common.UsingLogDatabase(common.DatabaseTypeClickHouse) {
			return query.Where("user_id IN ?", ids).Count(&snapshot.RowsInDay).Error
		}
		if head != nil {
			query = query.Where("id <= ?", *head)
		}
		return query.Select("COUNT(*) AS rows_in_day, COALESCE(SUM(id),0) AS id_total, COALESCE(MIN(id),0) AS first_id, COALESCE(MAX(id),0) AS last_id").Scan(&snapshot).Error
	})
	if err != nil {
		return snapshot, err
	}
	err = snapshot.readTasks(ctx, ids, start, end)
	return snapshot, err
}

// Capture the initial observation before reading a day. Resuming the same
// generation must not overwrite evidence of an intervening commit.
func registerOrganizationInvoiceWatch(ctx context.Context, org int, ids []int, period OrganizationInvoicePeriod, source *organizationInvoiceSource) error {
	start, end := period.StartTimestamp, period.EndTimestamp
	if end-start >= billingDaySeconds || source.owner == nil || source.owner.PeriodEnd != start+billingDaySeconds-1 {
		return nil
	}
	db := DB.WithContext(ctx)
	var current OrganizationInvoiceDayCache
	if err := db.Select("id,source_start_id,evidence_at,task_evidence").Where("organization_id = ? AND start_at = ? AND end_at = ? AND version = ? AND scope_hash = ?", org, start, start+billingDaySeconds, OrganizationInvoiceSummaryCalculationVersion, organizationInvoiceWatchScope).Limit(1).Find(&current).Error; err != nil {
		return err
	}
	if current.Id != 0 && current.SourceStartId == int64(source.owner.Revision) {
		return nil
	}
	observation, err := observeOrganizationInvoiceDay(ctx, ids, start, end, &source.logId)
	if err != nil {
		return err
	}
	var delta organizationInvoiceDayDelta
	if current.Id > 0 {
		// A manual recalculation can win the race with the scheduled check.
		// Validate the previous cutoff before replacing its observation.
		var previous organizationInvoiceDayObservation
		if err := common.Unmarshal(current.TaskEvidence, &previous); err != nil {
			return err
		}
		check := observation
		if current.EvidenceAt != end {
			check, err = observeOrganizationInvoiceDay(ctx, ids, start, current.EvidenceAt, &source.logId)
			if err != nil {
				return err
			}
		}
		delta, err = check.compare(ctx, previous, ids, start, current.EvidenceAt)
		if err != nil {
			return err
		}
	}
	evidence, err := common.Marshal(observation)
	if err != nil {
		return err
	}
	watch := OrganizationInvoiceDayCache{OrganizationId: org, StartAt: start, EndAt: start + billingDaySeconds, EvidenceAt: end, ScopeHash: organizationInvoiceWatchScope, Version: OrganizationInvoiceSummaryCalculationVersion, LogId: source.logId, SourceStartId: int64(source.owner.Revision), TaskEvidence: evidence}
	return db.Transaction(func(tx *gorm.DB) error {
		var owner OrganizationInvoicePeriodSummary
		result := lockForUpdate(tx).Select("id").Where("id = ? AND revision = ? AND status = ?", source.owner.Id, source.owner.Revision, OrganizationInvoiceSummaryStatusBuilding).Limit(1).Find(&owner)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return ErrOrganizationInvoiceBuildSuperseded
		}
		if delta.changed {
			if err := delta.invalidate(tx, org, start, source.owner); err != nil {
				return err
			}
			if err := tx.Model(&owner).Updates(map[string]any{"payload": nil, "wallet_payload": nil}).Error; err != nil {
				return err
			}
		}
		return tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "organization_id"}, {Name: "start_at"}, {Name: "end_at"}, {Name: "scope_hash"}, {Name: "version"}}, DoUpdates: clause.AssignmentColumns([]string{"log_id", "source_start_id", "evidence_at", "task_evidence", "updated_at"})}).Create(&watch).Error
	})
}

// RefreshOrganizationInvoiceChanges rotates one published or building day per
// organization. Existing publications from before monitoring are enrolled at
// their own frozen head, without reading invoice details or resetting jobs.
func RefreshOrganizationInvoiceChanges(ctx context.Context, org int, now time.Time) error {
	db := DB.WithContext(ctx)
	var row struct {
		OrganizationInvoicePeriodSummary
		WatchID      int64
		TaskEvidence []byte
	}
	err := db.Table("organization_invoice_period_summaries AS s").
		Select("s.id,s.period_start,s.period_end,s.revision,s.source_as_of,s.log_high_watermark,s.evidence_as_of,s.status,w.id AS watch_id,w.task_evidence").
		Joins("LEFT JOIN organization_invoice_day_caches AS w ON w.organization_id = s.organization_id AND w.start_at = s.period_start AND w.end_at = s.period_end + 1 AND w.version = s.calculation_version AND w.scope_hash = ?", organizationInvoiceWatchScope).
		Where("s.organization_id = ? AND s.calculation_version = ? AND s.period_end = s.period_start + ?", org, OrganizationInvoiceSummaryCalculationVersion, billingDaySeconds-1).
		Where("s.status = ? OR (s.status IN ? AND w.source_start_id = s.revision)", OrganizationInvoiceSummaryStatusReady, []OrganizationInvoiceSummaryStatus{OrganizationInvoiceSummaryStatusBuilding, OrganizationInvoiceSummaryStatusFailed}).
		Order("COALESCE(w.updated_at,0),s.id").Limit(1).Scan(&row).Error
	if err != nil || row.Id == 0 {
		return err
	}
	start, end := row.PeriodStart, row.PeriodEnd
	if row.SourceAsOf >= start {
		end = min(end, row.SourceAsOf)
	}
	var ids []int
	if err := db.Model(&OrganizationMember{}).Distinct().Where("organization_id = ? AND (left_at IS NULL OR left_at = 0 OR left_at > ?) AND CASE WHEN billing_start_at > 0 THEN billing_start_at ELSE joined_at END <= ?", org, start, end).Order("user_id").Pluck("user_id", &ids).Error; err != nil {
		return err
	}
	check, err := observeOrganizationInvoiceDay(ctx, ids, start, end, nil)
	if err != nil {
		return err
	}
	var prior organizationInvoiceDayObservation
	if row.WatchID != 0 {
		if err := common.Unmarshal(row.TaskEvidence, &prior); err != nil {
			return err
		}
	} else {
		prior = check
		if row.LogHighWatermark != nil && check.LastID > *row.LogHighWatermark {
			prior, err = observeOrganizationInvoiceDay(ctx, ids, start, end, row.LogHighWatermark)
			if err != nil {
				return err
			}
		}
	}
	delta, err := check.compare(ctx, prior, ids, start, end)
	if err != nil {
		return err
	}
	if row.WatchID == 0 && row.EvidenceAsOf > 0 && check.LastConfirmed > row.EvidenceAsOf {
		delta.changed = true
	}
	evidence, err := common.Marshal(check)
	if err != nil {
		return err
	}
	return db.Transaction(func(tx *gorm.DB) error {
		var current OrganizationInvoicePeriodSummary
		guard := lockForUpdate(tx).Select("id").Where("id = ? AND revision = ? AND status = ?", row.Id, row.Revision, row.Status).Limit(1).Find(&current)
		if guard.Error != nil || guard.RowsAffected == 0 {
			return guard.Error
		}
		if !delta.changed {
			if row.WatchID != 0 {
				updates := map[string]any{"updated_at": now.Unix()}
				if !bytes.Equal(row.TaskEvidence, evidence) {
					updates["task_evidence"] = evidence
				}
				return tx.Model(&OrganizationInvoiceDayCache{}).Where("id = ?", row.WatchID).Updates(updates).Error
			}
			watch := OrganizationInvoiceDayCache{OrganizationId: org, StartAt: start, EndAt: row.PeriodEnd + 1, EvidenceAt: end, ScopeHash: organizationInvoiceWatchScope, Version: OrganizationInvoiceSummaryCalculationVersion, SourceStartId: int64(row.Revision), TaskEvidence: evidence, UpdatedAt: now.Unix()}
			return tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&watch).Error
		}
		if err := delta.invalidate(tx, org, start, nil); err != nil {
			return err
		}
		if row.WatchID == 0 {
			return nil
		}
		return tx.Delete(&OrganizationInvoiceDayCache{}, row.WatchID).Error
	})
}

// Distinguish an unrelated delivery from a change to this organization.
// Ordered additions and a single late lower ID can be located without
// fetching the other rows of a busy day.
type organizationInvoiceDayDelta struct {
	changed bool
	first   int64
	users   []int
}

func (check organizationInvoiceDayObservation) compare(ctx context.Context, prior organizationInvoiceDayObservation, ids []int, start, end int64) (organizationInvoiceDayDelta, error) {
	delta := organizationInvoiceDayDelta{changed: !bytes.Equal(prior.Tasks, check.Tasks)}
	added := check.RowsInDay - prior.RowsInDay
	if len(ids) == 0 || (added == 0 && check.IDTotal == prior.IDTotal) {
		return delta, nil
	}
	if common.UsingLogDatabase(common.DatabaseTypeClickHouse) {
		delta.changed = true
		return delta, nil
	}
	var keys []int64
	const maxKeys = 256
	if added > 1 && added <= maxKeys && check.LastID > prior.LastID {
		err := withOrganizationInvoiceHeavyLogQuery(ctx, func(tx *gorm.DB) error {
			return tx.Model(&Log{}).Where("created_at BETWEEN ? AND ? AND id > ? AND id <= ?", start, end, prior.LastID, check.LastID).Order("created_at,id").Limit(maxKeys).Pluck("id", &keys).Error
		})
		if err != nil {
			return delta, err
		}
	}
	if int64(len(keys))+1 == added {
		missing := check.IDTotal - prior.IDTotal
		for _, id := range keys {
			missing -= id
		}
		if missing > 0 {
			keys = append(keys, missing)
		}
	}
	if len(keys) == 0 || int64(len(keys)) != added {
		// Several lower IDs can arrive in the same transaction. Their exact
		// identities are ambiguous, so fence the changed day and rewind only
		// from its earliest observed ID. Never attempt to reconstruct amounts.
		return organizationInvoiceDayDelta{changed: true, first: check.FirstID, users: ids}, nil
	}
	var logs []Log
	err := withOrganizationInvoiceHeavyLogQuery(ctx, func(tx *gorm.DB) error {
		return tx.Select("id,user_id,type").Where("id IN ? AND created_at BETWEEN ? AND ?", keys, start, end).Find(&logs).Error
	})
	if err != nil {
		return delta, err
	}
	if len(logs) != len(keys) {
		return delta, ErrOrganizationInvoiceBuildSuperseded
	}
	for _, log := range logs {
		if !slices.Contains(ids, log.UserId) || (log.Type != LogTypeConsume && log.Type != LogTypeRefund && log.Type != LogTypeTopup && log.Type != LogTypeManage) {
			continue
		}
		delta.changed = true
		if delta.first == 0 || int64(log.Id) < delta.first {
			delta.first = int64(log.Id)
		}
		if !slices.Contains(delta.users, log.UserId) {
			delta.users = append(delta.users, log.UserId)
		}
	}
	slices.Sort(delta.users)
	return delta, nil
}

func (delta organizationInvoiceDayDelta) invalidate(tx *gorm.DB, org int, start int64, owner *OrganizationInvoicePeriodSummary) error {
	days := make(organizationInvoiceChangedDays)
	days.add(start, 0)
	if err := days.invalidate(tx, org, owner); err != nil {
		return err
	}
	if delta.first > 0 {
		for _, uid := range delta.users {
			if err := rewindOrganizationInvoiceLogCursor(tx, org, uid, delta.first); err != nil {
				return err
			}
		}
	}
	return nil
}
