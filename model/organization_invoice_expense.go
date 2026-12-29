package model

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"gorm.io/gorm"
)

// Coverage proves partition conservation for source rows; Issues additionally
// report business records missing from that source, so conservation alone
// cannot certify a bill. Only bounded references are retained in a snapshot.
type OrganizationInvoiceExpenseIssue struct {
	OriginAt      int64  `json:"origin_at,omitempty"`
	UserId        int    `json:"user_id"`
	TaskId        string `json:"task_id,omitempty"`
	Reason        string `json:"reason"`
	ReservedQuota int64  `json:"reserved_quota"`
}
type OrganizationInvoiceExpenseCoverage struct {
	// Internal shard evidence only. Never infer absence from an older shard.
	NoDiscountCandidates    bool                              `json:"no_discount_candidates,omitempty"`
	WalletIncompleteUserIds []int                             `json:"wallet_incomplete_user_ids,omitempty"`
	WalletIssues            []OrganizationInvoiceExpenseIssue `json:"wallet_issues,omitempty"`
	PendingSourceRows       int64                             `json:"pending_source_rows"`
	Status                  string                            `json:"status"`
	TotalRows               int64                             `json:"total_rows"`
	TotalQuota              int64                             `json:"total_quota"`
	OrdinaryRows            int64                             `json:"ordinary_rows"`
	OrdinaryQuota           int64                             `json:"ordinary_quota"`
	TaskRows                int64                             `json:"task_rows"`
	TaskQuota               int64                             `json:"task_quota"`
	UnknownRows             int64                             `json:"unknown_rows"`
	UnknownQuota            int64                             `json:"unknown_quota"`
	PendingTasks            int64                             `json:"pending_tasks"`
	PendingSettlementCount  int64                             `json:"pending_settlement_count"`
	MissingTaskLogs         int64                             `json:"missing_task_logs"`
	Issues                  []OrganizationInvoiceExpenseIssue `json:"issues,omitempty"`
}

var errOrganizationInvoiceSliceCapacity = errors.New("invoice task evidence slice needs subdivision")

const organizationInvoiceTaskEvidenceLimit = 5000

// Task journals, including zero-delta confirmations, publish one immutable
// amount and a separate funding receipt. Older rows need proof that the task
// quota has left its reservation state before that column can be read as final.
type organizationInvoiceTaskEvidence struct {
	id             int64
	entity         string
	userId         int
	taskId         string
	origin         int64
	originKnown    bool
	model          string
	finalQuota     *int64
	fundingPending bool
	consumes       map[string]organizationInvoiceAggregate
	hasEvent       bool
	hasCharge      bool
	legacyCharge   bool
	unknown        bool
}

type organizationInvoiceTaskRecord struct {
	TaskInvoiceExpense
	ID           int64
	UserId       int
	TaskID       string
	CreatedAt    int64
	Status       TaskStatus
	UsagePending bool
	Quota        *int64
	Properties   Properties
	Action       string
}

type organizationInvoiceLegacyTask struct {
	evidence *organizationInvoiceTaskEvidence
	quota    *int64
	refund   bool
}

type organizationInvoiceExpenseLog struct {
	Id        int
	UserId    int
	CreatedAt int64
	Type      int
	Quota     int64
	ModelName string
	Other     string
}

func (l organizationInvoiceExpenseLog) keysetCreatedAt() int64 { return l.CreatedAt }
func (l organizationInvoiceExpenseLog) keysetId() int64        { return int64(l.Id) }

type organizationInvoiceTaskLogMetadata struct {
	TaskId       string `json:"task_id"`
	IsTask       bool   `json:"is_task"`
	PreQuota     *int64 `json:"pre_consumed_quota"`
	ActualQuota  *int64 `json:"actual_quota"`
	BillingStage string `json:"billing_stage"`
}

func organizationInvoiceBusinessKey(entity string, userId int, taskId string) string {
	return fmt.Sprintf("%s:%d:%s", entity, userId, taskId)
}

// Only the selected slice's task logs are removed from the ordinary totals.
// Neither later adjustment amounts nor wallet movements enter the expense.
func loadOrganizationInvoiceTaskEvidence(ctx context.Context, org int, scope organizationInvoiceTimeSlice, members map[int][]OrganizationMember) (map[string]*organizationInvoiceTaskEvidence, error) {
	result := make(map[string]*organizationInvoiceTaskEvidence)
	if len(members) == 0 {
		return result, nil
	}
	ids := slices.Sorted(maps.Keys(members))
	err := forEachOrganizationInvoiceTaskAssociation(ctx, org, ids, scope, func(rows []organizationInvoiceExpenseLog) error {
		for _, r := range rows {
			if !organizationInvoiceSliceOwnsConsumption(members[r.UserId], scope, r.UserId, r.CreatedAt) {
				continue
			}
			var m organizationInvoiceTaskLogMetadata
			if common.UnmarshalJsonStr(r.Other, &m) != nil {
				m = organizationInvoiceTaskLogMetadata{}
			}
			entity := TaskSettlementEntityTask
			if strings.HasPrefix(r.ModelName, "mj_") || r.ModelName == "swap_face" {
				entity = TaskSettlementEntityMidjourney
			}
			key := organizationInvoiceBusinessKey(entity, r.UserId, m.TaskId)
			if m.TaskId == "" {
				key = fmt.Sprintf("unclassified:%d:%d:%d", r.UserId, r.CreatedAt, r.Id)
			}
			e := result[key]
			if e == nil {
				if len(result) >= organizationInvoiceTaskEvidenceLimit {
					return errOrganizationInvoiceSliceCapacity
				}
				e = &organizationInvoiceTaskEvidence{entity: entity, userId: r.UserId, taskId: m.TaskId, origin: r.CreatedAt, model: r.ModelName, unknown: m.TaskId == ""}
				result[key] = e
			}
			e.hasEvent = true
			if r.Type != LogTypeConsume {
				continue
			}
			if m.ActualQuota == nil && m.PreQuota == nil && (!e.hasCharge || r.CreatedAt < e.origin) {
				e.hasCharge = true
				e.origin, e.model = r.CreatedAt, r.ModelName
				e.legacyCharge = m.BillingStage == ""
			}
			if e.consumes == nil {
				e.consumes = make(map[string]organizationInvoiceAggregate)
			}
			cell := e.consumes[r.ModelName]
			if err := addOrganizationInvoiceQuota(&cell.TotalQuota, r.Quota); err != nil {
				return err
			}
			if err := addOrganizationInvoiceQuota(&cell.RequestCount, 1); err != nil {
				return err
			}
			e.consumes[r.ModelName] = cell
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	evidenceAt := common.GetTimestamp()
	if source, ok := ctx.Value(organizationInvoiceSourceContextKey{}).(*organizationInvoiceSource); ok {
		evidenceAt = source.evidenceAt
	}
	for _, entity := range []string{TaskSettlementEntityTask, TaskSettlementEntityMidjourney} {
		var target any = &Task{}
		dateCol, idCol, unit := "created_at", "task_id", int64(1)
		if entity == TaskSettlementEntityMidjourney {
			target = &Midjourney{}
			dateCol, idCol, unit = "submit_time", "mj_id", 1000
		}
		// Submission time scopes old records and missing-origin diagnostics.
		// A confirmed receipt is always attributed by invoice_origin_at.
		dates := DB.WithContext(ctx).Model(target).Where("user_id IN ?", ids).Where("(invoice_origin_at >= ? AND invoice_origin_at < ?) OR ((invoice_origin_at IS NULL OR invoice_origin_at = 0) AND "+dateCol+" >= ? AND "+dateCol+" < ?)",
			scope.start, scope.endExclusive, scope.start*unit, scope.endExclusive*unit)
		if err := readOrganizationInvoiceTaskRecords(ctx, dates, entity, evidenceAt, result); err != nil {
			return nil, err
		}
		// A delta on another day belongs to the task's original day. Resolve
		// these keys in batches instead of issuing a query per adjustment.
		links := make(map[int][]string)
		for _, e := range result {
			if e.id == 0 && !e.unknown && e.entity == entity {
				links[e.userId] = append(links[e.userId], e.taskId)
			}
		}
		for userId, keys := range links {
			for batch := range slices.Chunk(keys, 128) {
				linked := DB.WithContext(ctx).Model(target).Where("user_id = ? AND "+idCol+" IN ?", userId, batch)
				if err := readOrganizationInvoiceTaskRecords(ctx, linked, entity, evidenceAt, result); err != nil {
					return nil, err
				}
			}
		}
	}
	return result, nil
}

// Project just the invoice receipt and the fields needed to identify the
// historical settlement contract. Never replace a missing modern receipt
// with a reservation, even when the upstream job reports SUCCESS.
func readOrganizationInvoiceTaskRecords(ctx context.Context, query *gorm.DB, entity string, evidenceAt int64, result map[string]*organizationInvoiceTaskEvidence) error {
	columns := "id,user_id,status,quota,invoice_origin_at,invoice_expense_quota,invoice_expense_confirmed_at,invoice_expense_source,invoice_expense_applied,"
	if entity == TaskSettlementEntityMidjourney {
		columns += "mj_id AS task_id,submit_time AS created_at,action"
	} else {
		columns += "task_id,created_at,properties,usage_pending"
	}
	var after int64
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		var rows []organizationInvoiceTaskRecord
		if err := query.Session(&gorm.Session{}).Select(columns).Where("id > ?", after).Order("id").Limit(128).Find(&rows).Error; err != nil {
			return err
		}
		legacy := make(map[int64]organizationInvoiceLegacyTask)
		for _, t := range rows {
			key := organizationInvoiceBusinessKey(entity, t.UserId, t.TaskID)
			e := result[key]
			if e == nil {
				if len(result) >= organizationInvoiceTaskEvidenceLimit {
					return errOrganizationInvoiceSliceCapacity
				}
				e = &organizationInvoiceTaskEvidence{entity: entity, userId: t.UserId, taskId: t.TaskID}
				result[key] = e
			}
			if e.id != 0 {
				return NewOrganizationInvoiceDataError(fmt.Errorf("ambiguous task billing identity %s", key))
			}
			e.id = t.ID
			if !e.hasCharge {
				e.origin, e.model = t.CreatedAt, t.Properties.OriginModelName
				if entity == TaskSettlementEntityMidjourney {
					e.origin = t.CreatedAt / 1000
					if t.Action != "" {
						e.model = "mj_" + strings.ToLower(t.Action)
					}
					if t.Action == "SWAP_FACE" {
						e.model = "swap_face"
					}
				}
			}
			if t.InvoiceOriginAt > 0 {
				e.origin, e.originKnown = t.InvoiceOriginAt, true
			}
			if t.TaskID == "" {
				continue
			}
			if t.TaskInvoiceExpense != (TaskInvoiceExpense{}) {
				if t.InvoiceExpenseQuota != nil && t.InvoiceExpenseSource != "" && t.InvoiceExpenseConfirmedAt > 0 && t.InvoiceExpenseConfirmedAt <= evidenceAt {
					e.finalQuota = t.InvoiceExpenseQuota
					e.fundingPending = !t.InvoiceExpenseApplied
				}
				continue
			}
			if !e.legacyCharge || t.Quota == nil || t.UsagePending || (t.Status != TaskStatusSuccess && t.Status != TaskStatusFailure) {
				continue
			}
			e.originKnown = true
			if entity == TaskSettlementEntityMidjourney {
				// Legacy MJ charges a fixed fee at submission. A failed task
				// with remaining quota is still awaiting its refund.
				if t.Status == TaskStatusSuccess || *t.Quota == 0 {
					e.finalQuota = t.Quota
				}
				continue
			}
			if t.Status == TaskStatusSuccess || *t.Quota == 0 {
				legacy[t.ID] = organizationInvoiceLegacyTask{evidence: e, quota: t.Quota, refund: t.Status == TaskStatusFailure}
			}
		}
		if len(legacy) > 0 {
			if err := readOrganizationInvoiceLegacySettlements(ctx, legacy, evidenceAt); err != nil {
				return err
			}
		}
		if len(rows) < 128 {
			return nil
		}
		after = rows[len(rows)-1].ID
	}
}

// In the pre-receipt journal contract, applying a recalculation or refund
// commits tasks.quota with the funds. Its operation ID is delivered afterwards.
// A terminal status alone is insufficient: failed pricing retained reservations.
func readOrganizationInvoiceLegacySettlements(ctx context.Context, legacy map[int64]organizationInvoiceLegacyTask, evidenceAt int64) error {
	var ids []int64
	for id, task := range legacy {
		if !task.refund {
			ids = append(ids, id)
		}
	}
	if len(ids) > 0 {
		var tasks []Task
		if err := DB.WithContext(ctx).Select("id,private_data").Where("id IN ?", ids).Find(&tasks).Error; err != nil {
			return err
		}
		for _, t := range tasks {
			task := legacy[t.ID]
			usage := t.PrivateData.UsageReconciliation
			billing := t.PrivateData.BillingContext
			// PersistTaskUsage sets SettledAt only after completion. Fixed
			// charges without a tiered contract do not generate a delta.
			if usage != nil {
				if usage.SettledAt > 0 && usage.SettledAt <= evidenceAt {
					task.evidence.finalQuota = task.quota
				}
				delete(legacy, t.ID)
			} else if billing != nil && billing.PerCallBilling && billing.TieredSnapshot == nil {
				task.evidence.finalQuota = task.quota
				delete(legacy, t.ID)
			}
		}
	}
	operations := make(map[string]organizationInvoiceLegacyTask, len(legacy))
	for id, task := range legacy {
		if task.refund {
			operations[fmt.Sprintf("task-refund:%d", id)] = task
		} else {
			operations[fmt.Sprintf("task-recalculate:%d", id)] = task
		}
	}
	if len(operations) == 0 {
		return nil
	}
	var receipts []Log
	err := withOrganizationInvoiceHeavyLogQuery(ctx, func(tx *gorm.DB) error {
		q := tx.Select("user_id,billing_operation_id,created_at,type").
			Where("billing_operation_id IN ? AND created_at <= ? AND type IN ?", slices.Collect(maps.Keys(operations)), evidenceAt, []int{LogTypeConsume, LogTypeRefund})
		if source, ok := ctx.Value(organizationInvoiceSourceContextKey{}).(*organizationInvoiceSource); ok && !common.UsingLogDatabase(common.DatabaseTypeClickHouse) {
			q = q.Where("id <= ?", source.logId)
		}
		return q.Limit(len(operations) + 1).Find(&receipts).Error
	})
	if err != nil {
		return err
	}
	for _, receipt := range receipts {
		task := operations[*receipt.BillingOperationId]
		e := task.evidence
		if e == nil || e.finalQuota != nil || receipt.UserId != e.userId || receipt.CreatedAt < e.origin || (task.refund && receipt.Type != LogTypeRefund) {
			return NewOrganizationInvoiceDataError(errors.New("ambiguous task settlement receipt"))
		}
		e.finalQuota = task.quota
	}
	return nil
}

func reconcileOrganizationInvoiceExpenseSlice(ctx context.Context, org int, slice organizationInvoiceTimeSlice, members []OrganizationMember, all []organizationInvoiceAggregate) ([]organizationInvoiceAggregate, OrganizationInvoiceExpenseCoverage, error) {
	coverage := OrganizationInvoiceExpenseCoverage{Status: "complete"}
	cells := make(map[organizationInvoiceCellKey]*organizationInvoiceAggregate)
	month := time.Unix(slice.start, 0).In(organizationInvoiceLocation)
	monthKey := month.Year()*100 + int(month.Month())
	for _, a := range all {
		copy := a
		cells[organizationInvoiceCellKey{userId: a.UserId, modelName: a.ModelName, periodMonth: a.PeriodMonth}] = &copy
		if err := addOrganizationInvoiceQuota(&coverage.TotalQuota, a.TotalQuota); err != nil {
			return nil, coverage, err
		}
		if err := addOrganizationInvoiceQuota(&coverage.TotalRows, a.RequestCount); err != nil {
			return nil, coverage, err
		}
	}
	byUser := make(map[int][]OrganizationMember)
	for _, member := range members {
		if _, _, ok := organizationInvoiceMembershipSliceBounds(member, slice); ok {
			byUser[member.UserId] = append(byUser[member.UserId], member)
		}
	}
	evidence, err := loadOrganizationInvoiceTaskEvidence(ctx, org, slice, byUser)
	if err != nil {
		return nil, coverage, err
	}
	for _, e := range evidence {
		for modelName, raw := range e.consumes {
			key := organizationInvoiceCellKey{userId: e.userId, modelName: modelName, periodMonth: monthKey}
			cell := cells[key]
			if cell == nil || cell.TotalQuota < raw.TotalQuota || cell.RequestCount < raw.RequestCount {
				return nil, coverage, NewOrganizationInvoiceDataError(errors.New("task/source partition mismatch"))
			}
			cell.TotalQuota -= raw.TotalQuota
			cell.RequestCount -= raw.RequestCount
			quota, rows := &coverage.TaskQuota, &coverage.TaskRows
			if e.unknown {
				quota, rows = &coverage.UnknownQuota, &coverage.UnknownRows
			}
			if err := addOrganizationInvoiceQuota(quota, raw.TotalQuota); err != nil {
				return nil, coverage, err
			}
			if err := addOrganizationInvoiceQuota(rows, raw.RequestCount); err != nil {
				return nil, coverage, err
			}
		}
	}
	// If a known task has no correlated original charge, an unmarked log in
	// its account/model cell is not proven ordinary consumption. Keep that raw
	// bucket unknown rather than billing it alongside the confirmed task again.
	ambiguousCells := make(map[organizationInvoiceCellKey]bool)
	ambiguousUsers := make(map[int]bool)
	for _, e := range evidence {
		if e.hasCharge || !organizationInvoiceSliceOwnsConsumption(byUser[e.userId], slice, e.userId, e.origin) {
			continue
		}
		if e.model == "" {
			ambiguousUsers[e.userId] = true
			continue
		}
		ambiguousCells[organizationInvoiceCellKey{userId: e.userId, modelName: e.model, periodMonth: monthKey}] = true
	}
	for key, cell := range cells {
		ambiguous := ambiguousUsers[key.userId] || ambiguousCells[key]
		if !ambiguous {
			continue
		}
		if err := addOrganizationInvoiceQuota(&coverage.UnknownRows, cell.RequestCount); err != nil {
			return nil, coverage, err
		}
		if err := addOrganizationInvoiceQuota(&coverage.UnknownQuota, cell.TotalQuota); err != nil {
			return nil, coverage, err
		}
		cell.RequestCount = 0
		cell.TotalQuota = 0
	}
	for _, e := range evidence {
		if !organizationInvoiceSliceOwnsConsumption(byUser[e.userId], slice, e.userId, e.origin) {
			continue
		}
		if !e.hasCharge {
			coverage.MissingTaskLogs++
		}
		walletReason := ""
		if e.fundingPending && e.originKnown && e.model != "" {
			coverage.PendingSettlementCount++
			walletReason = "task_funding_pending"
		} else if !e.hasCharge && (e.hasEvent || e.finalQuota != nil && *e.finalQuota > 0) {
			walletReason = "original_task_charge_missing"
		}
		if walletReason != "" && walletReason != "task_funding_pending" && !slices.Contains(coverage.WalletIncompleteUserIds, e.userId) {
			coverage.WalletIncompleteUserIds = append(coverage.WalletIncompleteUserIds, e.userId)
		}
		if walletReason != "" && len(coverage.WalletIssues) < 100 {
			coverage.WalletIssues = append(coverage.WalletIssues, OrganizationInvoiceExpenseIssue{UserId: e.userId, TaskId: e.taskId, Reason: walletReason, OriginAt: e.origin})
		}
		if e.finalQuota == nil || e.model == "" || !e.originKnown {
			coverage.PendingTasks++
			reason := "final_expense_evidence_missing"
			if !e.originKnown {
				reason = "expense_origin_missing"
			}
			if len(coverage.Issues) < 100 {
				coverage.Issues = append(coverage.Issues, OrganizationInvoiceExpenseIssue{UserId: e.userId, TaskId: e.taskId, Reason: reason, OriginAt: e.origin})
			}
			continue
		}
		key := organizationInvoiceCellKey{userId: e.userId, modelName: e.model, periodMonth: monthKey}
		target := cells[key]
		if target == nil {
			target = &organizationInvoiceAggregate{UserId: e.userId, ModelName: e.model, PeriodMonth: monthKey}
			cells[key] = target
		}
		if *e.finalQuota < 0 || *e.finalQuota > common.MaxWalletQuota {
			return nil, coverage, NewOrganizationInvoiceDataError(errors.New("invalid confirmed task expense"))
		}
		if err := addOrganizationInvoiceQuota(&target.TotalQuota, *e.finalQuota); err != nil {
			return nil, coverage, err
		}
		if err := addOrganizationInvoiceQuota(&target.RequestCount, 1); err != nil {
			return nil, coverage, err
		}
	}
	coverage.OrdinaryRows = coverage.TotalRows - coverage.TaskRows - coverage.UnknownRows
	coverage.OrdinaryQuota = coverage.TotalQuota - coverage.TaskQuota - coverage.UnknownQuota
	if coverage.OrdinaryRows < 0 || coverage.OrdinaryQuota < 0 {
		return nil, coverage, NewOrganizationInvoiceDataError(errors.New("invoice source partition conservation failed"))
	}
	if coverage.PendingTasks > 0 || coverage.UnknownRows > 0 || coverage.PendingSourceRows > 0 || !common.LogConsumeEnabled {
		coverage.Status = "incomplete"
	}
	rows := make([]organizationInvoiceAggregate, 0, len(cells))
	for _, a := range cells {
		if a.RequestCount > 0 || a.TotalQuota > 0 {
			rows = append(rows, *a)
		}
	}
	return rows, coverage, nil
}

func mergeOrganizationInvoiceExpenseCoverage(target *OrganizationInvoiceExpenseCoverage, value OrganizationInvoiceExpenseCoverage) error {
	if target.Status == "" {
		target.Status = "complete"
	}
	if value.Status != "complete" {
		target.Status = "incomplete"
	}
	fields := []struct {
		p *int64
		v int64
	}{
		{&target.PendingSourceRows, value.PendingSourceRows},
		{&target.TotalRows, value.TotalRows}, {&target.TotalQuota, value.TotalQuota},
		{&target.OrdinaryRows, value.OrdinaryRows}, {&target.OrdinaryQuota, value.OrdinaryQuota},
		{&target.TaskRows, value.TaskRows}, {&target.TaskQuota, value.TaskQuota},
		{&target.UnknownRows, value.UnknownRows}, {&target.UnknownQuota, value.UnknownQuota},
		{&target.PendingTasks, value.PendingTasks}, {&target.MissingTaskLogs, value.MissingTaskLogs},
		{&target.PendingSettlementCount, value.PendingSettlementCount},
	}
	for _, f := range fields {
		if err := addOrganizationInvoiceQuota(f.p, f.v); err != nil {
			return err
		}
	}
	for _, id := range value.WalletIncompleteUserIds {
		if !slices.Contains(target.WalletIncompleteUserIds, id) {
			target.WalletIncompleteUserIds = append(target.WalletIncompleteUserIds, id)
		}
	}
	for _, i := range value.WalletIssues {
		if len(target.WalletIssues) < 100 {
			target.WalletIssues = append(target.WalletIssues, i)
		}
	}
	for _, i := range value.Issues {
		if len(target.Issues) < 100 {
			target.Issues = append(target.Issues, i)
		}
	}
	return nil
}

func organizationInvoiceBuildExpenseCoverage(ctx context.Context, summary OrganizationInvoicePeriodSummary, period OrganizationInvoicePeriod) (OrganizationInvoiceExpenseCoverage, error) {
	result := OrganizationInvoiceExpenseCoverage{Status: "complete"}
	shards, err := LoadOrganizationInvoiceUsageShards(summary)
	if err != nil {
		return result, err
	}
	covered, err := organizationInvoiceCoveredShards(organizationInvoiceDaySlices(organizationInvoiceEffectiveDataPeriod(summary, period)), shards)
	if err != nil {
		return result, err
	}
	for _, s := range covered {
		var c OrganizationInvoiceExpenseCoverage
		if len(s.Coverage) > 0 {
			if err := common.Unmarshal(s.Coverage, &c); err != nil {
				return result, err
			}
		}
		if source, ok := ctx.Value(organizationInvoiceSourceContextKey{}).(*organizationInvoiceSource); ok {
			day := organizationInvoiceEvidenceDay(s.ShardStart)
			if c.NoDiscountCandidates {
				if source.discountEmptySeconds == nil {
					source.discountEmptySeconds = make(map[int64]int64)
				}
				source.discountEmptySeconds[day] += s.ShardEnd - s.ShardStart
			}
			if source.walletIncompleteDays == nil {
				source.walletIncompleteDays = make(map[int64]map[int]bool)
			}
			if source.walletIncompleteDays[day] == nil {
				source.walletIncompleteDays[day] = make(map[int]bool)
			}
			for _, id := range c.WalletIncompleteUserIds {
				source.walletIncompleteDays[day][id] = true
			}
		}
		if err := mergeOrganizationInvoiceExpenseCoverage(&result, c); err != nil {
			return result, err
		}
	}
	return result, nil
}

// Consumption ownership follows the existing member interval, even when a
// task is completed or refunded after that member has left the organization.
func organizationInvoiceSliceOwnsConsumption(members []OrganizationMember, scope organizationInvoiceTimeSlice, userId int, at int64) bool {
	for _, member := range members {
		if member.UserId != userId {
			continue
		}
		lo, hi, ok := organizationInvoiceMembershipSliceBounds(member, scope)
		if ok && at >= lo && at < hi {
			return true
		}
	}
	return false
}
