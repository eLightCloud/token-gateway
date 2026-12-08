package model

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/pkg/seedanceenhance"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// The main database retains the exact payload until both log-side writes
// succeed. Replaying it never invokes a funding or settlement operation.
type SeedanceUsagePublication struct {
	ExecutionID   uint `gorm:"primaryKey;autoIncrement:false"`
	Revision      int64
	Delivered     int64
	Payload       string `gorm:"type:text"`
	SourceUpdated int64
	RetailVersion int64
	ConfirmedAt   int64
	Confirmation  string `gorm:"size:128"`
	NextCheck     int64
}

type SeedanceUsageRevision struct {
	TaskID          string `gorm:"primaryKey;size:191"`
	UserID          int    `gorm:"primaryKey;autoIncrement:false"`
	Revision        int64  `gorm:"primaryKey;autoIncrement:false"`
	PublishedAt     int64
	Active          bool
	AnchorOperation string `gorm:"size:128"`
	TotalQuota      int
	GenerationQuota int
	Tokens          int
	PendingReason   string `gorm:"size:64"`
	OriginAt        int64
	BaseModel       string `gorm:"type:text"`
}

type SeedanceUsageOperation struct {
	TaskID      string `gorm:"primaryKey;size:191"`
	UserID      int    `gorm:"primaryKey;autoIncrement:false"`
	Revision    int64  `gorm:"primaryKey;autoIncrement:false"`
	OperationID string `gorm:"primaryKey;size:128;index"`
}

type seedanceUsageDelivery struct {
	Summary    SeedanceUsageRevision
	Operations []string
}

func migrateSeedanceUsageReadModel(db *gorm.DB) error {
	if db.Dialector.Name() != "clickhouse" {
		return db.AutoMigrate(&SeedanceUsageRevision{}, &SeedanceUsageOperation{})
	}
	if err := db.Exec(`CREATE TABLE IF NOT EXISTS seedance_usage_operations
		(task_id String, user_id Int64, revision Int64, operation_id String)
		ENGINE = MergeTree() ORDER BY (user_id, task_id, revision, operation_id)`).Error; err != nil {
		return err
	}
	return db.Exec(`CREATE TABLE IF NOT EXISTS seedance_usage_revisions
		(task_id String, user_id Int64, revision Int64, published_at Int64, active UInt8, anchor_operation String,
		total_quota Int64, generation_quota Int64, tokens Int64, pending_reason String, origin_at Int64, base_model String)
		ENGINE = MergeTree() ORDER BY (user_id, task_id, revision)`).Error
}

type SeedanceUsageReceipt struct {
	Time  int64 `json:"time"`
	Type  int   `json:"type"`
	Quota int   `json:"quota"`
}

// Only exact task metadata and an idempotent billing operation identify a
// receipt. The LIKE predicate is a prefilter, never proof of ownership.
func seedanceUsageReceipts(ctx context.Context, task *Task) ([]Log, error) {
	var rows []Log
	err := LOG_DB.WithContext(ctx).Model(&Log{}).
		Select("created_at,type,quota,request_id,billing_operation_id,other").
		Where("user_id = ? AND model_name = ? AND type IN ? AND billing_operation_id IS NOT NULL AND other LIKE ?",
			task.UserId, task.Properties.OriginModelName, []int{LogTypeConsume, LogTypeRefund}, "%"+task.TaskID+"%").
		Order("created_at, billing_operation_id").Find(&rows).Error
	if err != nil {
		return nil, err
	}
	type receiptKey struct {
		operation, request string
		kind, quota        int
	}
	seen := map[receiptKey]bool{}
	receipts := rows[:0]
	for _, r := range rows {
		var meta struct {
			TaskID   string `json:"task_id"`
			Enhanced bool   `json:"video_enhance"`
		}
		if r.BillingOperationId == nil || *r.BillingOperationId == "" || common.UnmarshalJsonStr(r.Other, &meta) != nil || meta.TaskID != task.TaskID || !meta.Enhanced {
			continue
		}
		key := receiptKey{*r.BillingOperationId, r.RequestId, r.Type, r.Quota}
		if seen[key] {
			continue
		}
		seen[key] = true
		receipts = append(receipts, r)
	}
	return receipts, nil
}

// The caller authorizes access to this task before requesting its public
// accounting history. Operation IDs and the original log metadata stay private.
func SeedanceUsageReceipts(ctx context.Context, task *Task, asOf int64) ([]SeedanceUsageReceipt, error) {
	rows, err := seedanceUsageReceipts(ctx, task)
	if err != nil {
		return nil, err
	}
	result := make([]SeedanceUsageReceipt, 0, len(rows))
	for _, row := range rows {
		if asOf > 0 && row.CreatedAt > asOf/1_000_000 {
			continue
		}
		result = append(result, SeedanceUsageReceipt{Time: row.CreatedAt, Type: row.Type, Quota: row.Quota})
	}
	return result, nil
}

// The details panel uses only a fully published revision for its stage amounts.
func SeedancePublishedUsage(ctx context.Context, task *Task, asOf int64) (SeedanceUsageRevision, error) {
	var revision SeedanceUsageRevision
	query := LOG_DB.WithContext(ctx).Where("task_id = ? AND user_id = ?", task.TaskID, task.UserId)
	if asOf > 0 {
		query = query.Where("published_at <= ? AND revision <= ?", asOf, asOf)
	}
	err := query.Order("revision DESC").Limit(1).Find(&revision).Error
	if err != nil && missingSeedanceUsageTables(err) {
		return SeedanceUsageRevision{}, nil
	}
	if err == nil && revision.Active {
		anchor := LOG_DB.WithContext(ctx).Model(&Log{}).Select("created_at").
			Where("user_id = ? AND type = ? AND billing_operation_id = ?", task.UserId, LogTypeConsume, revision.AnchorOperation)
		if asOf > 0 {
			anchor = anchor.Where("created_at <= ?", asOf/1_000_000)
		}
		var row Log
		read := anchor.Limit(1).Find(&row)
		if read.Error != nil {
			return SeedanceUsageRevision{}, read.Error
		}
		revision.Active = read.RowsAffected == 1 && revision.OriginAt > 0 && (asOf <= 0 || revision.OriginAt <= asOf/1_000_000)
	}
	return revision, err
}

func prepareSeedanceUsageDelivery(ctx context.Context, task *Task, execution *SeedanceEnhanceExecution) (seedanceUsageDelivery, error) {
	d := seedanceUsageDelivery{Summary: SeedanceUsageRevision{TaskID: task.TaskID, UserID: task.UserId}}
	total := task.InvoiceExpenseQuota
	if task.Status != TaskStatusSuccess || task.UsagePending || !task.InvoiceExpenseApplied || total == nil || *total < 0 || *total > common.MaxWalletQuota || strings.HasPrefix(task.InvoiceExpenseSource, "task-refund:") {
		return d, nil
	}
	rows, err := seedanceUsageReceipts(ctx, task)
	if err != nil {
		return d, err
	}
	var net int64
	for _, row := range rows {
		op := *row.BillingOperationId
		if row.Quota < 0 {
			return d, nil
		}
		switch {
		case row.RequestId != "" && op == "settle:"+row.RequestId && row.Type == LogTypeConsume:
			if d.Summary.AnchorOperation != "" {
				return d, nil
			}
			d.Summary.AnchorOperation = op
			d.Summary.OriginAt = row.CreatedAt
		case strings.HasPrefix(op, fmt.Sprintf("task-reserve:%d:", task.ID)) && row.Type == LogTypeConsume:
		case op == task.InvoiceExpenseSource && strings.HasPrefix(op, "task-recalculate:"):
		default:
			return d, nil
		}
		if row.Type == LogTypeRefund {
			net -= int64(row.Quota)
		} else {
			net += int64(row.Quota)
		}
		d.Operations = append(d.Operations, op)
	}
	if net != *total || d.Summary.AnchorOperation == "" {
		return d, nil
	}
	slices.Sort(d.Operations)
	if len(slices.Compact(d.Operations)) != len(d.Operations) {
		return d, nil
	}
	d.Summary.TotalQuota = int(*total)
	if task.InvoiceOriginAt > 0 {
		d.Summary.OriginAt = task.InvoiceOriginAt
	}
	d.Summary.BaseModel, _ = seedanceenhance.SplitEnhanced(task.Properties.OriginModelName)
	if bc := task.PrivateData.BillingContext; bc != nil && bc.SeedanceBillingVersion != 0 {
		state := task.PrivateData.UsageReconciliation
		if bc.SeedanceBillingVersion != SeedanceAdditiveBilling || state == nil || state.SeedanceCharge == nil {
			return d, nil
		}
		charge := state.SeedanceCharge
		totals, err := charge.Totals()
		if err != nil || charge.Tokens <= 0 || charge.Tokens > common.MaxQuota || task.Quota != totals.Customer || int64(totals.Customer) != *total {
			return d, nil
		}
		d.Summary.GenerationQuota, d.Summary.Tokens = charge.Generation.Customer, charge.Tokens
	} else {
		d.Summary.GenerationQuota, d.Summary.Tokens, d.Summary.PendingReason = SeedanceUsageAllocation(task, execution.SourceUsage, int(*total))
	}
	d.Summary.Active = true
	return d, nil
}

func deliverSeedanceUsageRevision(ctx context.Context, publication SeedanceUsagePublication) error {
	var delivery seedanceUsageDelivery
	if err := common.UnmarshalJsonStr(publication.Payload, &delivery); err != nil {
		return err
	}
	r := &delivery.Summary
	r.Revision = publication.Revision
	logDB := LOG_DB.WithContext(ctx)
	if logDB.Dialector.Name() != "clickhouse" {
		logDB = logDB.Clauses(clause.OnConflict{DoNothing: true})
	}
	if r.Active {
		ops := make([]SeedanceUsageOperation, 0, len(delivery.Operations))
		for _, op := range delivery.Operations {
			ops = append(ops, SeedanceUsageOperation{TaskID: r.TaskID, UserID: r.UserID, Revision: r.Revision, OperationID: op})
		}
		if err := logDB.Session(&gorm.Session{}).Create(&ops).Error; err != nil {
			return err
		}
	}
	// This row is the commit marker, including for an explicit withdrawal.
	r.PublishedAt = time.Now().UnixMicro()
	if err := logDB.Session(&gorm.Session{}).Create(r).Error; err != nil {
		return err
	}
	return DB.WithContext(ctx).Model(&SeedanceUsagePublication{}).Where("execution_id = ? AND revision = ?", publication.ExecutionID, publication.Revision).Update("delivered", publication.Revision).Error
}

func syncSeedanceUsage(ctx context.Context, executionID uint) error {
	db := DB.WithContext(ctx)
	var prev SeedanceUsagePublication
	if err := db.Where("execution_id = ?", executionID).Limit(1).Find(&prev).Error; err != nil {
		return err
	}
	if prev.Delivered < prev.Revision {
		return deliverSeedanceUsageRevision(ctx, prev)
	}
	var execution SeedanceEnhanceExecution
	if err := db.Select("id,task_id,source_usage,updated_at").First(&execution, executionID).Error; err != nil {
		return err
	}
	var tasks []Task
	if err := db.Where("task_id = ?", execution.TaskID).Limit(2).Find(&tasks).Error; err != nil {
		return err
	}
	if len(tasks) != 1 || !tasks[0].IsSeedanceEnhanceTask() {
		return nil
	}
	task := &tasks[0]
	var retailRows []ResellerRequest
	if err := db.Select("id,state,customer_quota,version").
		Where("entity_type = ? AND entity_id = ? AND customer_user_id = ?", TaskSettlementEntityTask, task.ID, task.UserId).
		Find(&retailRows).Error; err != nil {
		return err
	}
	var d seedanceUsageDelivery
	bc := task.PrivateData.BillingContext
	retailExpected := bc != nil && bc.PersonalPricing != nil
	var retailVersion int64
	var confirmedRetail bool
	for _, retail := range retailRows {
		retailVersion += retail.Version
		matches := len(retailRows) == 1
		if retailExpected {
			matches = retail.ID == bc.PersonalPricing.RequestID
		}
		if matches {
			confirmedRetail = retail.State == "settled" && retail.CustomerQuota != nil &&
				task.InvoiceExpenseQuota != nil && *retail.CustomerQuota == *task.InvoiceExpenseQuota
		}
	}
	if (len(retailRows) == 0 && !retailExpected) || confirmedRetail {
		var err error
		d, err = prepareSeedanceUsageDelivery(ctx, task, &execution)
		if err != nil {
			return err
		}
	}
	// Incomplete, expired or withdrawn receipts never hide any raw entries.
	if !d.Summary.Active {
		d = seedanceUsageDelivery{Summary: SeedanceUsageRevision{TaskID: task.TaskID, UserID: task.UserId}}
	}
	payload, err := common.Marshal(d)
	if err != nil {
		return err
	}
	now := time.Now()
	next := now.Add(12 * time.Hour).Unix()
	if !d.Summary.Active && task.Status != TaskStatusFailure && !strings.HasPrefix(task.InvoiceExpenseSource, "task-refund:") {
		next = now.Add(5 * time.Minute).Unix()
	}
	state := SeedanceUsagePublication{
		ExecutionID: executionID, Revision: prev.Revision, Delivered: prev.Delivered, Payload: string(payload),
		SourceUpdated: execution.UpdatedAt, RetailVersion: retailVersion, ConfirmedAt: task.InvoiceExpenseConfirmedAt,
		Confirmation: task.InvoiceExpenseSource, NextCheck: next,
	}
	publish := prev.Payload != state.Payload && (d.Summary.Active || prev.Revision > 0)
	if publish {
		state.Revision = max(now.UnixMicro(), prev.Revision+1)
	}
	var write *gorm.DB
	if prev.ExecutionID == 0 {
		write = db.Clauses(clause.OnConflict{DoNothing: true}).Create(&state)
	} else {
		write = db.Model(&SeedanceUsagePublication{}).Where("execution_id = ? AND revision = ? AND delivered = ?", executionID, prev.Revision, prev.Delivered).
			Select("revision", "payload", "source_updated", "retail_version", "confirmed_at", "confirmation", "next_check").Updates(&state)
	}
	if write.Error != nil {
		return write.Error
	}
	if publish && write.RowsAffected == 1 {
		return deliverSeedanceUsageRevision(ctx, state)
	}
	return nil
}

// A settled task and its execution are the durable sources for backfill,
// including zero-delta confirmations without an additional consume log.
func SyncSeedanceUsageBatch(ctx context.Context, after uint, limit int) (uint, error) {
	if limit < 1 {
		return after, errors.New("invalid Seedance usage batch size")
	}
	var ids []uint
	err := DB.WithContext(ctx).Table("seedance_enhance_executions e").
		Joins("JOIN tasks t ON t.task_id=e.task_id").
		Joins("LEFT JOIN seedance_usage_publications p ON p.execution_id=e.id").
		Where("e.id > ? AND (t.invoice_expense_applied = ? OR p.revision > 0)", after, true).
		Where(`p.execution_id IS NULL OR p.delivered < p.revision OR p.next_check <= ? OR
			p.confirmed_at <> t.invoice_expense_confirmed_at OR p.confirmation <> t.invoice_expense_source OR
			p.source_updated <> e.updated_at OR COALESCE(p.retail_version,0) <> COALESCE(
				(SELECT SUM(r.version) FROM reseller_requests r WHERE r.entity_type = ? AND r.entity_id = t.id AND r.customer_user_id = t.user_id),0)`,
			time.Now().Unix(), TaskSettlementEntityTask).
		Order("e.id").Limit(limit).Pluck("e.id", &ids).Error
	if err != nil {
		return after, err
	}
	var result error
	for _, id := range ids {
		if err := syncSeedanceUsage(ctx, id); err != nil {
			result = errors.Join(result, fmt.Errorf("execution %d: %w", id, err))
		}
	}
	if len(ids) < limit {
		return 0, result
	}
	return ids[len(ids)-1], result
}
