package model

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

// SeedanceUsageQuery is exclusively the usage-console projection. The caller
// supplies the authenticated role and identity, never a client-selected role.
type SeedanceUsageQuery struct {
	Filter              LogFilter
	ViewerID            int
	Role                int
	Self                bool
	AsOf                int64
	Snapshot            string
	RatesOnly           bool
	DefaultRangeSeconds int64
	statsUntil          int64
	resellerKind        string
	cursorMaxID         *int
}

type seedanceVisibleLog struct {
	Log            `gorm:"embedded"`
	ViewTask       string
	ViewPart       int
	ViewAt         int64
	ViewQuota      int
	ViewTokens     int
	ViewTotal      int
	ViewGeneration int
	ViewBase       string
	ViewReason     string
}

func (q *SeedanceUsageQuery) scope(ctx context.Context) error {
	if q.ViewerID <= 0 || (!q.Self && q.Role < common.RoleAdminUser) {
		return errors.New("invalid log viewer")
	}
	now := time.Now().UnixMicro()
	if q.Snapshot != "" {
		if err := q.restoreUsageSnapshot(now); err != nil {
			return err
		}
	}
	if q.AsOf <= 0 || q.AsOf > now {
		q.AsOf = now
	}
	if q.Self {
		q.Filter.Username, q.Filter.Channel = "", 0
		if q.Role != common.RoleRootUser {
			kind, err := ResellerUserKind(DB.WithContext(ctx), q.ViewerID)
			if err != nil {
				return err
			}
			q.resellerKind = kind
			if kind == "agent_customer" {
				q.Filter.UpstreamRequestId = ""
			}
		}
	}
	return nil
}

// Both branches are local to the log database. An active revision is usable
// only while its original charge survives log retention.
func (q SeedanceUsageQuery) visibleRelation(ctx context.Context, rawOnly bool) (*gorm.DB, error) {
	db := LOG_DB.WithContext(ctx)
	cutoff := q.AsOf / 1_000_000
	raw := db.Table("logs").Select("logs.*, '' AS view_task, 0 AS view_part, logs.created_at AS view_at, logs.quota AS view_quota, 0 AS view_tokens, 0 AS view_total, 0 AS view_generation, '' AS view_base, '' AS view_reason").
		Where("logs.created_at <= ?", cutoff)
	if q.Self {
		raw = raw.Where("logs.user_id = ?", q.ViewerID)
	}
	if q.cursorMaxID != nil {
		raw = raw.Where("logs.id <= ?", *q.cursorMaxID)
	}
	raw, err := q.Filter.apply(raw)
	if err != nil {
		return nil, err
	}
	if q.statsUntil > 0 {
		raw = raw.Where("(logs.created_at <= ? OR logs.created_at >= ?)", q.statsUntil, cutoff-60)
	}
	if rawOnly || (q.Filter.Type != LogTypeUnknown && q.Filter.Type != LogTypeConsume && q.Filter.Type != LogTypeRefund) {
		return db.Table("(?) AS presented", raw), nil
	}
	latest := db.Table("seedance_usage_revisions").Select("task_id, user_id, MAX(revision) AS latest_revision").
		Where("revision <= ? AND (published_at = 0 OR published_at <= ?)", q.AsOf, q.AsOf).Group("task_id, user_id")
	if q.Self {
		latest = latest.Where("user_id = ?", q.ViewerID)
	}
	live := db.Table("seedance_usage_revisions AS r").Select("DISTINCT r.task_id, r.user_id, r.revision, r.anchor_operation, r.total_quota, r.generation_quota, r.tokens, r.pending_reason, r.base_model, r.origin_at").
		Joins("JOIN (?) AS newest ON newest.task_id = r.task_id AND newest.user_id = r.user_id AND newest.latest_revision = r.revision", latest).
		Where("r.active = ? AND r.anchor_operation <> '' AND r.origin_at BETWEEN 1 AND ? AND r.total_quota >= 0", true, cutoff)
	// Replayed ClickHouse inserts may represent the same published revision
	// more than once; DISTINCT and membership tests preserve set semantics.
	// Build the surviving set from matching anchors, rather than materialize
	// every unrelated billing operation in a large ClickHouse deployment.
	anchors := db.Table("logs AS a").Select("v.user_id, v.task_id, v.revision").
		Joins("JOIN (?) AS v ON a.user_id = v.user_id AND a.billing_operation_id = v.anchor_operation", live).
		Where("a.type = ? AND a.created_at <= ?", LogTypeConsume, cutoff)
	if q.Self {
		anchors = anchors.Where("a.user_id = ?", q.ViewerID)
	}
	if q.cursorMaxID != nil {
		anchors = anchors.Where("a.id <= ?", *q.cursorMaxID)
	}
	covered := db.Table("seedance_usage_operations AS op").Select("op.user_id, op.operation_id").
		Joins("JOIN (?) AS v ON v.task_id = op.task_id AND v.user_id = op.user_id AND v.revision = op.revision", anchors)
	raw = raw.Where("(logs.type NOT IN ? OR logs.billing_operation_id IS NULL OR (logs.user_id,logs.billing_operation_id) NOT IN (?))", []int{LogTypeConsume, LogTypeRefund}, covered)
	if q.Filter.Type != LogTypeUnknown && q.Filter.Type != LogTypeConsume {
		return db.Table("(?) AS presented", raw), nil
	}
	anchorLogs := db.Table("logs").Where("type = ? AND billing_operation_id IS NOT NULL AND created_at <= ?", LogTypeConsume, cutoff)
	if q.Self {
		anchorLogs = anchorLogs.Where("user_id = ?", q.ViewerID)
	}
	if q.cursorMaxID != nil {
		anchorLogs = anchorLogs.Where("id <= ?", *q.cursorMaxID)
	}
	// Search the original request on its indexed columns before ClickHouse
	// sorts candidate anchors for deduplication. Dates belong to the invoice.
	f := q.Filter
	f.Type, f.StartTimestamp, f.EndTimestamp = 0, 0, 0
	anchorLogs, err = f.apply(anchorLogs)
	if err != nil {
		return nil, err
	}
	projection := db.Table("(?) AS logs", anchorLogs).
		Joins("JOIN (?) AS v ON v.user_id = logs.user_id AND v.anchor_operation = logs.billing_operation_id", live)
	if q.Filter.StartTimestamp != 0 {
		projection = projection.Where("v.origin_at >= ?", q.Filter.StartTimestamp)
	}
	if q.Filter.EndTimestamp != 0 {
		projection = projection.Where("v.origin_at <= ?", q.Filter.EndTimestamp)
	}
	if q.statsUntil > 0 {
		projection = projection.Where("(v.origin_at <= ? OR v.origin_at >= ?)", q.statsUntil, cutoff-60)
	}
	// part 0 is an unmodified raw row, 1/2 are the two root-only stages,
	// 3 is the net consumer charge, and 4 a root charge awaiting evidence.
	part, amount := "3", "v.total_quota"
	if q.Role == common.RoleRootUser {
		projection = projection.Joins("CROSS JOIN (SELECT 1 AS part UNION ALL SELECT 2 AS part) AS stages").
			Where("(stages.part = 1 OR (v.pending_reason = '' AND v.generation_quota >= 0 AND v.generation_quota <= v.total_quota))")
		part = "CASE WHEN v.pending_reason <> '' OR v.generation_quota < 0 OR v.generation_quota > v.total_quota THEN 4 ELSE stages.part END"
		amount = "CASE WHEN v.pending_reason <> '' OR v.generation_quota < 0 OR v.generation_quota > v.total_quota THEN v.total_quota WHEN stages.part = 1 THEN v.generation_quota ELSE v.total_quota - v.generation_quota END"
	}
	projection = projection.Select("logs.*, v.task_id AS view_task, " + part + " AS view_part, v.origin_at AS view_at, " + amount + " AS view_quota, v.tokens AS view_tokens, v.total_quota AS view_total, v.generation_quota AS view_generation, v.base_model AS view_base, v.pending_reason AS view_reason")
	if common.UsingLogDatabase(common.DatabaseTypeClickHouse) {
		// MergeTree admits retried inserts. Pick one matching anchor per stage
		// after filtering, so unrelated raw logs never enter this sort.
		projection = db.Raw("? ORDER BY logs.created_at, logs.request_id LIMIT 1 BY logs.user_id, logs.billing_operation_id, view_part", projection)
	}
	return db.Table("(? UNION ALL ?) AS presented", raw, projection), nil
}

// During an upgrade or rollback the log database may still have only the
// original tables. Retry that shape only for a missing projection table.
// Network failures, invalid queries and permission errors remain visible.
func (q SeedanceUsageQuery) read(ctx context.Context, run func(*gorm.DB) error) error {
	rel, err := q.visibleRelation(ctx, false)
	if err != nil {
		return err
	}
	if err = run(rel); err == nil {
		return nil
	}
	if !missingSeedanceUsageTables(err) {
		return err
	}
	raw, err := q.visibleRelation(ctx, true)
	if err != nil {
		return err
	}
	return run(raw)
}

func missingSeedanceUsageTables(err error) bool {
	// Inspect the driver message only here. Callers keep the protected error
	// for every failure other than these missing projection tables.
	if dbErr, ok := errors.AsType[*databaseError](err); ok {
		err = dbErr.cause
	}
	message := strings.ToLower(err.Error())
	for _, table := range []string{"seedance_usage_operations", "seedance_usage_revisions"} {
		missing := strings.Contains(message, "no such table: "+table) ||
			strings.Contains(message, "relation \""+table+"\" does not exist") ||
			strings.Contains(message, "."+table+"' doesn't exist") ||
			strings.Contains(message, "unknown table expression identifier '"+table+"'") ||
			strings.Contains(message, "."+table+" does not exist")
		if missing {
			return true
		}
	}
	return false
}

func (q SeedanceUsageQuery) rowOrder() string {
	if common.UsingLogDatabase(common.DatabaseTypeClickHouse) {
		return "view_at DESC, request_id DESC, user_id DESC, id DESC, billing_operation_id DESC, view_task DESC, view_part ASC, type DESC, quota DESC, token_id DESC, channel_id DESC, cityHash64(model_name,content,other) DESC"
	}
	return "view_at DESC, id DESC, view_part ASC"
}

// Fresh metadata prevents estimated reservation tiers and money amounts from
// being attributed to a finalized stage. Preserve frozen exchange information.
func (entry *seedanceVisibleLog) visible(q SeedanceUsageQuery) *Log {
	log := &entry.Log
	if q.Self {
		log.ChannelName = ""
		log.formatForViewer(logOtherVisibilityUser)
	} else if q.Role == common.RoleRootUser {
		log.formatForViewer(logOtherVisibilityRoot)
	} else {
		log.formatForViewer(logOtherVisibilityAdmin)
	}
	if entry.ViewPart == 0 {
		return log
	}
	other := NewLogOther()
	var original map[string]any
	if common.UnmarshalJsonStr(log.Other, &original) == nil {
		for _, k := range []string{"is_task", "billing_source", "organization_id", "organization_name", "subscription_id"} {
			if v, ok := original[k]; ok {
				other.SetPublic(k, v)
			}
		}
	}
	if money := VerifiedBillingLogMoneySnapshot(log.Type, int64(log.Quota), log.Other); money != nil {
		if calculated, err := money.WithQuota(int64(entry.ViewQuota)); err == nil {
			if entry.ViewPart == 2 {
				// Carry 8-decimal historical CNY rounding into enhancement so
				// the two exported amounts equal the customer's rounded total.
				total, _ := money.WithQuota(int64(entry.ViewTotal))
				generation, _ := money.WithQuota(int64(entry.ViewGeneration))
				calculated.Amount = decimal.RequireFromString(total.Amount).Sub(decimal.RequireFromString(generation.Amount)).StringFixed(8)
			}
			other.SetPublic("money_snapshot", calculated)
		}
	}
	log.CreatedAt, log.Quota = entry.ViewAt, entry.ViewQuota
	log.PromptTokens, log.CompletionTokens = 0, 0
	other.SetPublic("video_enhance", true)
	other.SetPublic("is_task", true)
	other.SetPublic("task_id", entry.ViewTask)
	stage := "total"
	log.Content = "Enhanced video"
	if q.Role == common.RoleRootUser {
		other.SetPublic("seedance_total_quota", entry.ViewTotal)
		if entry.ViewBase != "" {
			other.SetPublic("seedance_base_model", entry.ViewBase)
		}
		switch entry.ViewPart {
		case 1:
			stage, log.Content = "generation", "Original video generation"
			other.SetPublic("seedance_generation_quota", entry.ViewGeneration)
			log.CompletionTokens = entry.ViewTokens
		case 2:
			stage, log.Content = "enhancement", "Video enhancement"
			other.SetPublic("seedance_generation_quota", entry.ViewGeneration)
		case 4:
			stage = "pending"
			other.SetPublic("seedance_split_reason", entry.ViewReason)
			log.CompletionTokens = entry.ViewTokens
		}
	}
	other.SetPublic("seedance_usage_stage", stage)
	log.Other = other.JSONString()
	return log
}

func (q SeedanceUsageQuery) present(entry *seedanceVisibleLog) (*Log, error) {
	log := entry.visible(q)
	if q.resellerKind != "agent_customer" {
		return log, nil
	}
	if err := redactLogsForReseller(q.resellerKind, []*Log{log}); err != nil {
		return nil, err
	}
	if entry.ViewPart == 3 {
		// Only a verified net charge can carry this label. Keep the existing
		// customer metadata allowlist, including its task/routing privacy.
		var restricted LogOther
		if err := common.UnmarshalJsonStr(log.Other, &restricted); err != nil {
			return nil, err
		}
		restricted.SetPublic("seedance_usage_stage", "total")
		log.Other = restricted.JSONString()
	}
	return log, nil
}

func (q SeedanceUsageQuery) shape(scanned []seedanceVisibleLog, offset int) ([]*Log, error) {
	logs := make([]*Log, 0, len(scanned))
	for i := range scanned {
		log, err := q.present(&scanned[i])
		if err != nil {
			return nil, err
		}
		logs = append(logs, log)
	}
	if q.Self {
		assignDisplayLogIds(logs, offset)
	} else {
		hydrateLogChannelNames(logs)
		if common.UsingLogDatabase(common.DatabaseTypeClickHouse) {
			assignDisplayLogIds(logs, offset)
		}
	}
	return logs, nil
}

func ListSeedanceUsageLogs(ctx context.Context, q SeedanceUsageQuery, offset, size int) ([]*Log, int64, error) {
	if err := q.scope(ctx); err != nil {
		return nil, 0, err
	}
	var total int64
	var scanned []seedanceVisibleLog
	err := q.read(ctx, func(rel *gorm.DB) error {
		if err := rel.Session(&gorm.Session{}).Count(&total).Error; err != nil {
			return err
		}
		return rel.Order(q.rowOrder()).Offset(max(0, offset)).Limit(size).Scan(&scanned).Error
	})
	if err != nil {
		return nil, 0, err
	}
	logs, err := q.shape(scanned, offset)
	return logs, total, err
}

func StreamSeedanceUsageLogs(ctx context.Context, q SeedanceUsageQuery, write func(*Log) error) error {
	if err := q.scope(ctx); err != nil {
		return err
	}
	// Resolve main-DB data before opening the export's SQL rows: in a
	// single-connection installation both databases may be the same handle.
	names := map[int]string{}
	if !q.Self {
		var channels []struct {
			Id   int
			Name string
		}
		if err := DB.WithContext(ctx).Table("channels").Select("id,name").Find(&channels).Error; err != nil {
			return err
		}
		for _, ch := range channels {
			names[ch.Id] = ch.Name
		}
	}
	var rows *sql.Rows
	err := q.read(ctx, func(rel *gorm.DB) error {
		var err error
		rows, err = rel.Order(q.rowOrder()).Rows()
		return err
	})
	if err != nil {
		return err
	}
	defer rows.Close()
	index := 0
	for rows.Next() {
		var entry seedanceVisibleLog
		if err := LOG_DB.ScanRows(rows, &entry); err != nil {
			return err
		}
		log, err := q.present(&entry)
		if err != nil {
			return err
		}
		if q.Self || common.UsingLogDatabase(common.DatabaseTypeClickHouse) {
			index++
			log.Id = index
		}
		if !q.Self {
			log.ChannelName = names[log.ChannelId]
		}
		if err := write(log); err != nil {
			return err
		}
	}
	return rows.Err()
}

func SumSeedanceUsageLogs(ctx context.Context, q SeedanceUsageQuery) (Stat, error) {
	if err := q.scope(ctx); err != nil {
		return Stat{}, err
	}
	// Quota follows the selected dates; RPM/TPM keep the existing independent
	// 60-second window under the same viewer and request filters.
	from, until := q.Filter.StartTimestamp, q.Filter.EndTimestamp
	asOf := q.AsOf / 1_000_000
	if until == 0 {
		until = asOf
	}
	recent := asOf - 60
	if q.RatesOnly {
		from, until = recent, asOf
	} else if until < recent {
		q.statsUntil = until
	}
	q.Filter.StartTimestamp, q.Filter.EndTimestamp = min(from, recent), asOf
	var totals Stat
	err := q.read(ctx, func(rel *gorm.DB) error {
		return excludeLegacyBillingDiagnostics(rel).Where("type = ? AND ((view_at BETWEEN ? AND ?) OR view_at >= ?)", LogTypeConsume, from, until, recent).Select(
			"COALESCE(SUM(CASE WHEN view_at BETWEEN ? AND ? THEN view_quota ELSE 0 END),0) AS quota, COALESCE(SUM(CASE WHEN view_at >= ? AND view_part <> 2 THEN 1 ELSE 0 END),0) AS rpm, COALESCE(SUM(CASE WHEN view_at < ? OR view_part = 2 THEN 0 WHEN view_part = 0 THEN COALESCE(prompt_tokens,0)+COALESCE(completion_tokens,0) ELSE view_tokens END),0) AS tpm", from, until, recent, recent).Scan(&totals).Error
	})
	return totals, err
}

func seedanceRecordKey(user int, row *seedanceVisibleLog) string {
	return common.GenerateHMAC(strings.Join([]string{"usage-log:seedance:v1", fmt.Sprint(user), fmt.Sprint(row.Id), row.ViewTask, fmt.Sprint(row.ViewPart)}, ":"))
}

type seedanceLogCursor struct {
	Scope    string
	AsOf     int64
	BeforeAt int64
	BeforeID int
	Part     int
	MaxID    int
}

func ReadPersonalSeedanceUsagePage(ctx context.Context, q SeedanceUsageQuery, size int, maxRange int64, cursor string) (PersonalLogPage, error) {
	if !q.Self || !supportsPersonalLogCursor() {
		return PersonalLogPage{}, common.NewMessage("Personal log pagination is unavailable")
	}
	return readSeedanceUsagePage(ctx, q, size, maxRange, cursor)
}

func readSeedanceUsagePage(ctx context.Context, q SeedanceUsageQuery, size int, maxRange int64, cursor string) (PersonalLogPage, error) {
	size = min(max(size, 1), 100)
	if err := q.scope(ctx); err != nil {
		return PersonalLogPage{}, err
	}
	scopeJSON, err := common.Marshal(q.Filter)
	if err != nil {
		return PersonalLogPage{}, err
	}
	scope := fmt.Sprintf("%d:%d:%d:%d:%x", q.ViewerID, q.Role, size, maxRange, sha256.Sum256(scopeJSON))
	if !q.Self {
		scope = "all:" + scope
	}
	now := time.Now().UnixMicro()
	state := seedanceLogCursor{Scope: scope, AsOf: q.AsOf}
	if cursor != "" {
		invalid := common.NewMessage("Invalid or expired log cursor")
		payload, sig, ok := strings.Cut(cursor, ".")
		if len(cursor) > 700 || !ok || !hmac.Equal([]byte(sig), []byte(common.GenerateHMAC("seedance-log-page:v1:"+payload))) {
			return PersonalLogPage{}, invalid
		}
		data, err := base64.RawURLEncoding.DecodeString(payload)
		if err != nil || common.Unmarshal(data, &state) != nil || state.Scope != scope || state.AsOf > now || now-state.AsOf > time.Hour.Microseconds() || state.AsOf <= 0 || state.BeforeID <= 0 || state.BeforeID > state.MaxID || state.BeforeAt < 0 || state.Part < 0 || state.Part > 4 {
			return PersonalLogPage{}, invalid
		}
		if q.cursorMaxID != nil && (state.AsOf != q.AsOf || state.MaxID != *q.cursorMaxID) {
			return PersonalLogPage{}, invalid
		}
		q.AsOf = state.AsOf
	} else if q.cursorMaxID != nil {
		state.MaxID = *q.cursorMaxID
	} else {
		// A buffered raw log can arrive later with a past created_at. Freeze
		// the original ID boundary alongside the publication timestamp.
		bound := LOG_DB.WithContext(ctx).Model(&Log{})
		if q.Self {
			bound = bound.Where("user_id = ?", q.ViewerID)
		}
		err := bound.Select("COALESCE(MAX(id),0)").Scan(&state.MaxID).Error
		if err != nil {
			return PersonalLogPage{}, err
		}
	}
	q.cursorMaxID = &state.MaxID
	if q.Filter.EndTimestamp == 0 {
		q.Filter.EndTimestamp = q.AsOf / 1_000_000
	}
	if maxRange > 0 && q.Filter.StartTimestamp == 0 {
		q.Filter.StartTimestamp = min(q.Filter.EndTimestamp, q.AsOf/1_000_000) - maxRange
	}
	scanned, err := q.usagePageRows(ctx, state, size+1, false)
	if err != nil && missingSeedanceUsageTables(err) {
		scanned, err = q.usagePageRows(ctx, state, size+1, true)
	}
	if err != nil {
		return PersonalLogPage{}, err
	}
	page := PersonalLogPage{Snapshot: q.usageSnapshot()}
	if len(scanned) > size {
		scanned = scanned[:size]
		last := scanned[size-1]
		state.BeforeAt, state.BeforeID, state.Part = last.ViewAt, last.Id, last.ViewPart
		encoded, err := common.Marshal(state)
		if err != nil {
			return PersonalLogPage{}, err
		}
		payload := base64.RawURLEncoding.EncodeToString(encoded)
		page.NextCursor = payload + "." + common.GenerateHMAC("seedance-log-page:v1:"+payload)
	}
	page.RecordKeys = make([]string, len(scanned))
	for i := range scanned {
		page.RecordKeys[i] = seedanceRecordKey(q.ViewerID, &scanned[i])
	}
	page.ResellerKind = q.resellerKind
	page.Logs, err = q.shape(scanned, 0)
	return page, err
}
