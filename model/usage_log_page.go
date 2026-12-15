package model

import (
	"context"
	"crypto/hmac"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"gorm.io/gorm"
)

func ReadAdminSeedanceUsagePage(ctx context.Context, q SeedanceUsageQuery, size int, cursor string) (PersonalLogPage, error) {
	if q.Self || !supportsPersonalLogCursor() {
		return PersonalLogPage{}, common.NewMessage("Personal log pagination is unavailable")
	}
	return readSeedanceUsagePage(ctx, q, size, 0, cursor)
}

// The snapshot carries no access rights. The same viewer can use it with
// other page sizes and export ranges. The page cursor also binds the filter.
func (q SeedanceUsageQuery) usageSnapshotSignature(bound string) string {
	return common.GenerateHMAC(fmt.Sprintf("usage-snapshot:v1:%d:%d:%t:%s", q.ViewerID, q.Role, q.Self, bound))
}

func (q SeedanceUsageQuery) usageSnapshot() string {
	bound := fmt.Sprintf("%d.%d", q.AsOf, *q.cursorMaxID)
	return bound + "." + q.usageSnapshotSignature(bound)
}

func (q *SeedanceUsageQuery) restoreUsageSnapshot(now int64) error {
	invalid := common.NewMessage("Invalid or expired log cursor")
	if len(q.Snapshot) > 128 || !supportsPersonalLogCursor() {
		return invalid
	}
	stamp, rest, ok := strings.Cut(q.Snapshot, ".")
	id, signature, signed := strings.Cut(rest, ".")
	if !ok || !signed || !hmac.Equal([]byte(signature), []byte(q.usageSnapshotSignature(stamp+"."+id))) {
		return invalid
	}
	asOf, err := strconv.ParseInt(stamp, 10, 64)
	if err != nil || asOf <= 0 || asOf > now || now-asOf > time.Hour.Microseconds() {
		return invalid
	}
	maxID, err := strconv.Atoi(id)
	if err != nil || maxID < 0 {
		return invalid
	}
	q.AsOf, q.cursorMaxID = asOf, &maxID
	if q.DefaultRangeSeconds > 0 {
		end := asOf / 1_000_000
		if q.Filter.EndTimestamp != 0 {
			end = min(end, q.Filter.EndTimestamp)
		}
		q.Filter.StartTimestamp = end - q.DefaultRangeSeconds
	}
	return nil
}

// Check for a newer publication before filtering on activity or invoice date.
// Otherwise a cancelled or corrected task could resurrect an older revision.
func (q SeedanceUsageQuery) currentUsageRevision(query *gorm.DB) *gorm.DB {
	return query.Where("r.revision <= ? AND (r.published_at = 0 OR r.published_at <= ?)", q.AsOf, q.AsOf).
		Where("r.active = ? AND r.anchor_operation <> '' AND r.origin_at BETWEEN 1 AND ? AND r.total_quota >= 0", true, q.AsOf/1_000_000).
		Where(`NOT EXISTS (SELECT 1 FROM seedance_usage_revisions newer
			WHERE newer.user_id = r.user_id AND newer.task_id = r.task_id
			AND newer.revision > r.revision AND newer.revision <= ?
			AND (newer.published_at = 0 OR newer.published_at <= ?))`, q.AsOf, q.AsOf)
}

// Both branches apply visibility before LIMIT. A row below either branch's
// first K rows cannot be in the global first K. Only the final K keys join
// back to logs for content and other, in the same statement and read snapshot.
func (q SeedanceUsageQuery) usagePageRows(ctx context.Context, state seedanceLogCursor, limit int, rawOnly bool) ([]seedanceVisibleLog, error) {
	db := LOG_DB.WithContext(ctx)
	base := db.Table("logs").Where("logs.created_at <= ? AND logs.id <= ?", state.AsOf/1_000_000, state.MaxID)
	if q.Self {
		base = base.Where("logs.user_id = ?", q.ViewerID)
	}
	raw, err := q.Filter.apply(base.Session(&gorm.Session{}))
	if err != nil {
		return nil, err
	}
	if state.BeforeID > 0 {
		raw = applyOrganizationLogKeyset(raw, state.BeforeAt, int64(state.BeforeID), true)
	}
	includeCharges := q.Filter.Type == LogTypeUnknown || q.Filter.Type == LogTypeConsume
	if !rawOnly && (includeCharges || q.Filter.Type == LogTypeRefund) {
		// A refund in today's range may be covered by yesterday's invoice.
		// Match its operation, independent of the selected invoice dates.
		covered := db.Table("seedance_usage_operations AS op").Select("1").
			Joins("JOIN seedance_usage_revisions AS r ON r.task_id = op.task_id AND r.user_id = op.user_id AND r.revision = op.revision").
			Joins("JOIN logs AS a ON a.user_id = r.user_id AND a.billing_operation_id = r.anchor_operation").
			Where("op.operation_id = logs.billing_operation_id AND op.user_id = logs.user_id").
			Where("a.type = ? AND a.created_at <= ? AND a.id <= ?", LogTypeConsume, state.AsOf/1_000_000, state.MaxID)
		covered = q.currentUsageRevision(covered)
		if common.UsingLogDatabase(common.DatabaseTypePostgreSQL) {
			// Keep the indexed per-operation lookup instead of hashing every
			// covered operation before serving a small page.
			covered = db.Raw("? OFFSET 0", covered)
		}
		raw = raw.Where("(logs.type NOT IN ? OR logs.billing_operation_id IS NULL OR NOT EXISTS (?))", []int{LogTypeConsume, LogTypeRefund}, covered)
	}
	var scanned []seedanceVisibleLog
	raw = raw.Order("logs.created_at DESC, logs.id DESC").Limit(limit)
	if rawOnly || !includeCharges {
		err := raw.Select("logs.*, logs.created_at AS view_at").Scan(&scanned).Error
		return scanned, err
	}
	// PostgreSQL 9.6 cannot coerce untyped literals through the nested
	// LIMIT subquery at UNION time. Resolve the text type inside the branch.
	raw = raw.Select("logs.id, logs.created_at AS view_at, 0 AS view_part, COALESCE('', '') AS view_task, 0 AS view_quota, 0 AS view_tokens, 0 AS view_total, 0 AS view_generation, COALESCE('', '') AS view_base, COALESCE('', '') AS view_reason")
	invoices, err := q.usageInvoiceKeys(base.Session(&gorm.Session{}))
	if err != nil {
		return nil, err
	}
	stages := db.Table("(?) AS invoice", invoices)
	if state.BeforeID > 0 {
		stages = stages.Where("(view_at < ? OR (view_at = ? AND (id < ? OR (id = ? AND view_part > ?))))", state.BeforeAt, state.BeforeAt, state.BeforeID, state.BeforeID, state.Part)
	}
	stages = stages.Order(q.rowOrder()).Limit(limit)
	merged := db.Table("(SELECT * FROM (?) AS receipts UNION ALL SELECT * FROM (?) AS charges) AS candidates", raw, stages).
		Order(q.rowOrder()).Limit(limit)
	err = db.Table("(?) AS hits", merged).
		Select("logs.*, hits.view_at, hits.view_part, hits.view_task, hits.view_quota, hits.view_tokens, hits.view_total, hits.view_generation, hits.view_base, hits.view_reason").
		Joins("JOIN logs ON logs.id = hits.id").
		Order("hits.view_at DESC, hits.id DESC, hits.view_part ASC").Scan(&scanned).Error
	return scanned, err
}

func (q SeedanceUsageQuery) usageInvoiceKeys(base *gorm.DB) (*gorm.DB, error) {
	filter := q.Filter
	filter.Type, filter.StartTimestamp, filter.EndTimestamp = 0, 0, 0
	invoices, err := filter.apply(base)
	if err != nil {
		return nil, err
	}
	invoices = invoices.Where("logs.type = ? AND logs.billing_operation_id IS NOT NULL", LogTypeConsume).
		Joins("JOIN seedance_usage_revisions AS r ON r.user_id = logs.user_id AND r.anchor_operation = logs.billing_operation_id")
	invoices = q.currentUsageRevision(invoices)
	if q.Filter.StartTimestamp != 0 {
		invoices = invoices.Where("r.origin_at >= ?", q.Filter.StartTimestamp)
	}
	if q.Filter.EndTimestamp != 0 {
		invoices = invoices.Where("r.origin_at <= ?", q.Filter.EndTimestamp)
	}
	part, amount := "3", "r.total_quota"
	if q.Role == common.RoleRootUser {
		const pending = "r.pending_reason <> '' OR r.generation_quota < 0 OR r.generation_quota > r.total_quota"
		invoices = invoices.Joins("CROSS JOIN (SELECT 1 AS part UNION ALL SELECT 2 AS part) AS stages").
			Where("(stages.part = 1 OR NOT (" + pending + "))")
		part = "CASE WHEN " + pending + " THEN 4 ELSE stages.part END"
		amount = "CASE WHEN " + pending + " THEN r.total_quota WHEN stages.part = 1 THEN r.generation_quota ELSE r.total_quota - r.generation_quota END"
	}
	return invoices.Select("logs.id, r.origin_at AS view_at, " + part + " AS view_part, r.task_id AS view_task, " + amount + " AS view_quota, r.tokens AS view_tokens, r.total_quota AS view_total, r.generation_quota AS view_generation, r.base_model AS view_base, r.pending_reason AS view_reason"), nil
}
