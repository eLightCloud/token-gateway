package model

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/QuantumNous/new-api/common"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const organizationInvoiceTaskAssociationScope = "task-source-associations"

// Commit normalized task associations and the inspected page together.
func scanOrganizationInvoiceMemberLogs(ctx context.Context, source *organizationInvoiceSource, cursor OrganizationInvoiceSourceCursor, readUntil int64, bounds organizationInvoiceSourceBounds) error {
	org, userId := cursor.OrganizationId, cursor.UserId
	if cursor.LogId > source.headLogId {
		if source.clearedBefore == 0 {
			return NewOrganizationInvoiceDataError(errors.New("log source was replaced; explicitly reset its invoice cache cursor"))
		}
		if err := DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			if err := tx.Where("organization_id = ? AND scope_hash LIKE ?", org, fmt.Sprintf("%s:%d:%%", organizationInvoiceTaskAssociationScope, userId)).Delete(&OrganizationInvoiceDayCache{}).Error; err != nil {
				return err
			}
			return tx.Model(&OrganizationInvoiceSourceCursor{}).Where("organization_id = ? AND user_id = ?", org, userId).Updates(map[string]any{"prefix_until": 0, "prefix_head": 0, "prefix_log_id": 0, "log_id": 0, "revision": gorm.Expr("revision + 1")}).Error
		}); err != nil {
			return err
		}
		if err := DB.WithContext(ctx).Where("organization_id = ? AND user_id = ?", org, userId).First(&cursor).Error; err != nil {
			return err
		}
	}
	for cursor.LogId < readUntil {
		if err := organizationStatsCheckBoundary(ctx); err != nil {
			return err
		}
		headers, checkedThrough, err := readOrganizationInvoiceSourcePage(ctx, cursor, readUntil, bounds)
		if err != nil {
			return err
		}
		if len(headers) == 0 {
			if err := advanceOrganizationInvoiceSourceCursor(DB.WithContext(ctx), cursor, checkedThrough); err != nil {
				return err
			}
			recordOrganizationStatsProgress(ctx)
			cursor.LogId = checkedThrough
			continue
		}
		if source.metrics != nil {
			source.metrics.SourceHeaderRows += int64(len(headers))
		}
		var candidates []organizationInvoiceExpenseLog
		var keys []string
		lastByTask := make(map[string]int64)
		affected := make(organizationInvoiceChangedDays)
		for _, h := range headers {
			if h.UserId == userId && (h.Type == LogTypeConsume || h.Type == LogTypeRefund || h.Type == LogTypeManage || h.Type == LogTypeTopup) {
				affected.add(h.CreatedAt, int64(h.Id))
			}
			if h.TaskOther == nil || userId <= 0 {
				continue
			}
			if source.metrics != nil {
				source.metrics.SourceTaskRows++
				source.metrics.SourceOtherBytes += int64(len(*h.TaskOther))
			}
			var metadata organizationInvoiceTaskLogMetadata
			if common.UnmarshalJsonStr(*h.TaskOther, &metadata) != nil {
				metadata = organizationInvoiceTaskLogMetadata{IsTask: true}
			}
			b, err := common.Marshal(metadata)
			if err != nil {
				return err
			}
			candidates = append(candidates, organizationInvoiceExpenseLog{
				Id: h.Id, UserId: h.UserId, CreatedAt: h.CreatedAt, Type: h.Type,
				Quota: h.Quota, ModelName: h.ModelName, Other: string(b),
			})
			if metadata.TaskId != "" {
				if _, seen := lastByTask[metadata.TaskId]; !seen {
					keys = append(keys, metadata.TaskId)
				}
				lastByTask[metadata.TaskId] = int64(h.Id)
			}
		}
		// A newly arrived task adjustment changes its original expense day,
		// even if the cash adjustment itself belongs to a later month.
		for batch := range slices.Chunk(keys, 128) {
			var tasks []Task
			if err := DB.WithContext(ctx).Select("task_id,created_at,invoice_origin_at").Where("user_id = ? AND task_id IN ?", userId, batch).Find(&tasks).Error; err != nil {
				return err
			}
			origins := make(map[string]int64, len(tasks))
			for _, t := range tasks {
				origin := t.CreatedAt
				if t.InvoiceOriginAt > 0 {
					origin = t.InvoiceOriginAt
				}
				origins[t.TaskID] = origin
			}
			var mj []Midjourney
			if err := DB.WithContext(ctx).Select("mj_id,submit_time,invoice_origin_at").Where("user_id = ? AND mj_id IN ?", userId, batch).Find(&mj).Error; err != nil {
				return err
			}
			for _, t := range mj {
				origin := t.SubmitTime / 1000
				if t.InvoiceOriginAt > 0 {
					origin = t.InvoiceOriginAt
				}
				origins[t.MjId] = origin
			}
			for _, key := range batch {
				if origin := origins[key]; origin > 0 {
					affected.add(origin, lastByTask[key])
				}
			}
		}

		var checkpoint *OrganizationInvoiceDayCache
		if len(candidates) > 0 {
			last := int64(headers[len(headers)-1].Id)
			lo, hi := candidates[0].CreatedAt, candidates[0].CreatedAt
			for _, r := range candidates {
				lo = min(lo, r.CreatedAt)
				hi = max(hi, r.CreatedAt)
			}
			b, err := common.Marshal(candidates)
			if err != nil {
				return err
			}
			scopeHash := fmt.Sprintf("%s:%d:%d", organizationInvoiceTaskAssociationScope, userId, cursor.LogId)
			if cursor.prefix {
				scopeHash = fmt.Sprintf("%s:%d:prefix:%d:%d", organizationInvoiceTaskAssociationScope, userId, cursor.PrefixUntil, cursor.LogId)
			}
			checkpoint = &OrganizationInvoiceDayCache{SourceStartId: cursor.LogId, LogId: last, OrganizationId: org, StartAt: lo, EndAt: hi + 1, ScopeHash: scopeHash, Version: OrganizationInvoiceSummaryCalculationVersion, TaskEvidence: b}
		}
		err = DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			if source.owner != nil {
				var current OrganizationInvoicePeriodSummary
				// Serialize this checkpoint with owner invalidation. A delivery must
				// not be followed by an older page publishing over its repair;
				// the cursor revision also guards checkpoints without an owner.
				err := lockForUpdate(tx).Select("id").Where("id = ? AND revision = ? AND status = ?", source.owner.Id, source.owner.Revision, OrganizationInvoiceSummaryStatusBuilding).First(&current).Error
				if errors.Is(err, gorm.ErrRecordNotFound) {
					return ErrOrganizationInvoiceBuildSuperseded
				}
				if err != nil {
					return err
				}
			}
			if err := affected.invalidate(tx, org, source.owner); err != nil {
				return err
			}
			if checkpoint != nil {
				if err := tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "organization_id"}, {Name: "start_at"}, {Name: "end_at"}, {Name: "scope_hash"}, {Name: "version"}}, DoUpdates: clause.Assignments(map[string]any{"task_evidence": checkpoint.TaskEvidence, "source_start_id": cursor.LogId, "log_id": checkpoint.LogId, "updated_at": common.GetTimestamp()})}).Create(checkpoint).Error; err != nil {
					return err
				}
			}
			return advanceOrganizationInvoiceSourceCursor(tx, cursor, checkedThrough)
		})
		if err != nil {
			return err
		}
		recordOrganizationStatsProgress(ctx)
		cursor.LogId = checkedThrough
		if source.owner != nil {
			if err := TouchOrganizationInvoiceBuildStage(*source.owner, OrganizationInvoiceStageSource, common.GetTimestamp()); err != nil {
				return err
			}
		}
	}
	return nil
}

func organizationInvoiceEvidenceDay(at int64) int64 {
	d := time.Unix(at, 0).In(organizationInvoiceLocation)
	return time.Date(d.Year(), d.Month(), d.Day(), 0, 0, 0, 0, organizationInvoiceLocation).Unix()
}

func forEachOrganizationInvoiceTaskAssociation(ctx context.Context, org int, ids []int, scope organizationInvoiceTimeSlice, apply func([]organizationInvoiceExpenseLog) error) error {
	if source, ok := ctx.Value(organizationInvoiceSourceContextKey{}).(*organizationInvoiceSource); ok && !common.UsingLogDatabase(common.DatabaseTypeClickHouse) {
		var after int64
		for {
			var rows []OrganizationInvoiceDayCache
			if err := DB.WithContext(ctx).Select("id,task_evidence").Where("organization_id = ? AND scope_hash LIKE ? AND version = ? AND end_at > ? AND start_at < ? AND id > ?", org, organizationInvoiceTaskAssociationScope+":%", OrganizationInvoiceSummaryCalculationVersion, scope.start, scope.endExclusive, after).Order("id").Limit(1).Find(&rows).Error; err != nil {
				return err
			}
			if len(rows) == 0 {
				break
			}
			var associations []organizationInvoiceExpenseLog
			if err := common.Unmarshal(rows[0].TaskEvidence, &associations); err != nil {
				return err
			}
			kept := associations[:0]
			for _, a := range associations {
				if int64(a.Id) <= source.logId && a.CreatedAt >= source.clearedBefore && a.CreatedAt >= scope.start && a.CreatedAt < scope.endExclusive {
					kept = append(kept, a)
				}
			}
			if err := apply(kept); err != nil {
				return err
			}
			after = rows[0].Id
		}
		return nil
	}
	return forEachOrganizationInvoiceKeysetBatch[organizationInvoiceExpenseLog](ctx, []string{"id", "user_id", "created_at", "type", "quota", "model_name", "other"}, func(q *gorm.DB) *gorm.DB {
		return excludeLegacyBillingDiagnostics(q).Where("user_id IN ? AND created_at >= ? AND created_at < ? AND type IN ?", ids, scope.start, scope.endExclusive, []int{LogTypeConsume, LogTypeRefund}).Where("other LIKE ? OR other LIKE ? OR model_name LIKE ? OR model_name = ?", `%"task_id"%`, `%"is_task"%`, "mj_%", "swap_face")
	}, apply)
}
