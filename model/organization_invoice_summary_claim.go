package model

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/QuantumNous/new-api/common"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Resumable build stages persisted on the summary row. The worker advances
// pending -> baseline -> usage -> financials -> publish; each transition also
// refreshes updated_at, which doubles as the progress heartbeat while the
// SystemTask lease keeps process-level exclusivity.
const (
	OrganizationInvoiceStagePending    = "pending"
	OrganizationInvoiceStageSource     = "source"
	OrganizationInvoiceStageBaseline   = "baseline"
	OrganizationInvoiceStageUsage      = "usage"
	OrganizationInvoiceStageFinancials = "financials"
	OrganizationInvoiceStagePublish    = "publish"
)

// OrganizationInvoiceDataError marks deterministic accounting-gap failures:
// retrying on a backoff without new facts reproduces the same error, so the
// registration path only rebuilds them on explicit refresh.
type OrganizationInvoiceDataError struct {
	Err error
}

func (e *OrganizationInvoiceDataError) Error() string { return e.Err.Error() }
func (e *OrganizationInvoiceDataError) Unwrap() error { return e.Err }

func NewOrganizationInvoiceDataError(err error) error {
	if err == nil {
		return nil
	}
	return &OrganizationInvoiceDataError{Err: err}
}

func organizationInvoiceFailureKind(err error) string {
	var dataErr *OrganizationInvoiceDataError
	if errors.As(err, &dataErr) {
		return OrganizationInvoiceFailureKindData
	}
	return OrganizationInvoiceFailureKindTransient
}

// LookupOrganizationInvoiceSummary reads one exact period for the scheduler
// and builder without locking it. Online queries use ReadOrganizationInvoiceDays.
func LookupOrganizationInvoiceSummary(
	organizationId int,
	period OrganizationInvoicePeriod,
	includePayload bool,
) (*OrganizationInvoicePeriodSummary, error) {
	var summary OrganizationInvoicePeriodSummary
	query := DB.Omit("rule_recalc_payload", "legacy_rule_publication", "funding_evidence")
	if !includePayload {
		query = query.Omit("payload", "metrics", "wallet_payload", "rule_recalc_payload", "legacy_rule_publication", "funding_evidence")
	}
	err := query.
		Where(
			"organization_id = ? AND period_start = ? AND period_end = ? AND calculation_version = ?",
			organizationId,
			period.StartTimestamp,
			period.EndTimestamp,
			OrganizationInvoiceSummaryCalculationVersion,
		).
		First(&summary).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &summary, nil
}

// RegisterOrganizationInvoiceSummary is the single persistent work entry shared
// by the daily scheduler. It creates the summary row when
// missing and re-claims invalidated rows, expired transient failures, and
// non-finalized rows whose period has closed. Ready cache hits and rows owned
// by a live builder are left untouched. The returned bool reports that a build
// is (or already was) pending for this period.
func RegisterOrganizationInvoiceSummary(
	organizationId int,
	period OrganizationInvoicePeriod,
	refresh bool,
	now int64,
) (OrganizationInvoicePeriodSummary, bool, error) {
	if organizationId <= 0 || period.StartTimestamp <= 0 || period.EndTimestamp < period.StartTimestamp {
		return OrganizationInvoicePeriodSummary{}, false, errors.New("invalid organization invoice summary scope")
	}
	sourceAsOf := period.EndTimestamp
	if now < sourceAsOf {
		sourceAsOf = now
	}
	summary, err := LookupOrganizationInvoiceSummary(organizationId, period, false)
	if err != nil {
		return OrganizationInvoicePeriodSummary{}, false, err
	}
	if summary == nil {
		candidate := OrganizationInvoicePeriodSummary{
			OrganizationId:     organizationId,
			PeriodStart:        period.StartTimestamp,
			PeriodEnd:          period.EndTimestamp,
			CalculationVersion: OrganizationInvoiceSummaryCalculationVersion,
			Revision:           1,
			Status:             OrganizationInvoiceSummaryStatusBuilding,
			Stage:              OrganizationInvoiceStagePending,
			SourceAsOf:         sourceAsOf,
			Finalized:          now > period.EndTimestamp,
			CreatedAt:          now,
			UpdatedAt:          now,
		}
		created := DB.Clauses(clause.OnConflict{DoNothing: true}).Create(&candidate)
		if created.Error != nil {
			return OrganizationInvoicePeriodSummary{}, false, created.Error
		}
		if created.RowsAffected == 1 {
			return candidate, true, nil
		}
		// A concurrent registration inserted the row first; adopt it.
		summary, err = LookupOrganizationInvoiceSummary(organizationId, period, false)
		if err != nil || summary == nil {
			return OrganizationInvoicePeriodSummary{}, false, err
		}
	}

	switch summary.Status {
	case OrganizationInvoiceSummaryStatusReady:
		mustFinalize := !summary.Finalized && now > period.EndTimestamp
		if !refresh && !mustFinalize {
			return *summary, false, nil
		}
	case OrganizationInvoiceSummaryStatusBuilding:
		return *summary, true, nil
	case OrganizationInvoiceSummaryStatusFailed:
		if !refresh && summary.StatsRetryRevision == summary.Revision && summary.StatsRetryBlocked {
			return *summary, false, nil
		}
		backoffElapsed := now-summary.UpdatedAt >= int64(organizationInvoiceSummaryFailureBackoff/time.Second)
		transient := summary.FailureKind != OrganizationInvoiceFailureKindData
		if !refresh && !(transient && backoffElapsed) {
			return *summary, false, nil
		}
		if !refresh {
			resumed, err := resumeOrganizationInvoiceSummary(*summary, now)
			if err != nil {
				return adoptOrganizationInvoiceRegistration(organizationId, period, err)
			}
			return resumed, true, nil
		}
	case OrganizationInvoiceSummaryStatusInvalidated, OrganizationInvoiceSummaryStatusUncovered:
		// Always start a new generation for invalidated caches.
	default:
		return *summary, false, fmt.Errorf("unknown organization invoice summary status %q", summary.Status)
	}

	claimed, err := reclaimOrganizationInvoiceSummary(DB, *summary, now)
	if err != nil {
		return adoptOrganizationInvoiceRegistration(organizationId, period, err)
	}
	return claimed, true, nil
}

// reclaimOrganizationInvoiceSummary bumps the revision and resets the build
// state with a conditional update, so a concurrent invalidation or another
// claimant can never be overwritten by a stale reclaimer. The worker also
// uses this to replace building rows carrying the retired recalc input.
func reclaimOrganizationInvoiceSummary(
	db *gorm.DB,
	summary OrganizationInvoicePeriodSummary,
	now int64,
) (OrganizationInvoicePeriodSummary, error) {
	sourceAsOf := summary.PeriodEnd
	if now < sourceAsOf {
		sourceAsOf = now
	}
	finalized := now > summary.PeriodEnd
	updates := map[string]any{
		"revision":           summary.Revision + 1,
		"status":             OrganizationInvoiceSummaryStatusBuilding,
		"stage":              OrganizationInvoiceStagePending,
		"failure_kind":       "",
		"source_as_of":       sourceAsOf,
		"evidence_as_of":     0,
		"log_high_watermark": nil,
		"finalized":          finalized,
		"payload":            nil,
		"wallet_payload":     nil,
		"metrics":            "",
		"error":              "",
		"updated_at":         now,
	}
	if len(summary.RuleRecalcPayload) > 0 {
		// Move the original bytes and fence the old generation atomically.
		updates["legacy_rule_publication"] = summary.RuleRecalcPayload
		updates["rule_recalc_payload"] = nil
	}
	result := db.Model(&OrganizationInvoicePeriodSummary{}).
		Where("id = ? AND revision = ? AND status = ?", summary.Id, summary.Revision, summary.Status).
		Updates(updates)
	if result.Error != nil {
		return OrganizationInvoicePeriodSummary{}, result.Error
	}
	if result.RowsAffected != 1 {
		return OrganizationInvoicePeriodSummary{}, ErrOrganizationInvoiceBuildSuperseded
	}
	reclaimed := summary
	reclaimed.Revision++
	reclaimed.Status = OrganizationInvoiceSummaryStatusBuilding
	reclaimed.Stage = OrganizationInvoiceStagePending
	reclaimed.FailureKind = ""
	reclaimed.SourceAsOf = sourceAsOf
	reclaimed.EvidenceAsOf = 0
	reclaimed.LogHighWatermark = nil
	reclaimed.Finalized = finalized
	reclaimed.Payload = nil
	reclaimed.WalletPayload = nil
	reclaimed.RuleRecalcPayload = nil
	reclaimed.Metrics = ""
	reclaimed.Error = ""
	reclaimed.UpdatedAt = now
	return reclaimed, nil
}

// TouchOrganizationInvoiceBuildStage advances the persisted stage of a running
// build. The revision-and-status guard makes it a no-op-safe heartbeat: once a
// build is superseded (invalidated, re-claimed, or finished), a stale worker
// cannot resurrect it.
func TouchOrganizationInvoiceBuildStage(
	summary OrganizationInvoicePeriodSummary,
	stage string,
	now int64,
) error {
	result := DB.Model(&OrganizationInvoicePeriodSummary{}).
		Where(
			"id = ? AND revision = ? AND status = ?",
			summary.Id,
			summary.Revision,
			OrganizationInvoiceSummaryStatusBuilding,
		).
		Updates(map[string]any{
			"stage":      stage,
			"updated_at": now,
		})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		// MySQL reports changed rows, so a second heartbeat within the same
		// second may legitimately affect zero rows. Verify ownership explicitly.
		var count int64
		if err := DB.Model(&OrganizationInvoicePeriodSummary{}).Where("id = ? AND revision = ? AND status = ?", summary.Id, summary.Revision, OrganizationInvoiceSummaryStatusBuilding).Count(&count).Error; err != nil {
			return err
		}
		if count == 0 {
			return ErrOrganizationInvoiceBuildSuperseded
		}
	}
	return nil
}

// OrganizationInvoiceBuildItem is one daily build claimed by the persistent
// worker.
type OrganizationInvoiceBuildItem struct {
	Summary OrganizationInvoicePeriodSummary
	Period  OrganizationInvoicePeriod
}

// ClaimNextOrganizationInvoiceBuild ranks today's and yesterday's daily work
// before taking a bounded candidate set, then rotates among organizations.
// Rows stuck in a non-pending stage belong to a
// builder that died without the SystemTask lease; the lease guarantees no live
// builder exists while this scan runs, so they are resumed in place — shard
// progress stays valid and the revision is preserved.
func ClaimNextOrganizationInvoiceBuild(ctx context.Context, skipOrganizationId int) (*OrganizationInvoiceBuildItem, error) {
	if err := applyOrganizationInvoiceTaskChanges(ctx); err != nil {
		return nil, err
	}
	now := time.Now()
	today := BillingCalendarDay(now)
	yesterday := today.AddDate(0, 0, -1).Unix()
	var summaries []OrganizationInvoicePeriodSummary
	err := organizationStatsRetryDue(DB.WithContext(ctx), now.Unix()).
		Where("period_end = period_start + ?", billingDaySeconds-1).
		Where("calculation_version = ? AND (status IN ? OR (status = ? AND (failure_kind IS NULL OR failure_kind <> ?) AND updated_at <= ?))", OrganizationInvoiceSummaryCalculationVersion, []OrganizationInvoiceSummaryStatus{OrganizationInvoiceSummaryStatusBuilding, OrganizationInvoiceSummaryStatusInvalidated}, OrganizationInvoiceSummaryStatusFailed, OrganizationInvoiceFailureKindData, now.Unix()-int64(organizationInvoiceSummaryFailureBackoff/time.Second)).
		Omit("payload", "metrics", "wallet_payload", "legacy_rule_publication", "funding_evidence").
		Clauses(clause.OrderBy{Expression: clause.Expr{
			SQL:  "CASE WHEN period_start IN (?, ?) AND period_end = period_start + ? THEN ? WHEN priority >= ? THEN 0 ELSE COALESCE(priority, 0) END DESC, COALESCE(stats_attempted_at, 0), period_start, updated_at, id",
			Vars: []any{yesterday, today.Unix(), billingDaySeconds - 1, organizationInvoiceRecentPriority, organizationInvoiceRecentPriority},
		}}).
		Limit(64).
		Find(&summaries).Error
	if err != nil {
		return nil, err
	}
	// Choose a single owner before modifying any queued generations.
	for i, row := range summaries {
		if i > 0 && summaries[0].PeriodStart >= yesterday && row.PeriodStart < yesterday {
			break
		}
		if row.OrganizationId != skipOrganizationId {
			summaries[i], summaries[0] = summaries[0], summaries[i]
			break
		}
	}
	for _, candidate := range summaries {
		candidateId := candidate.Id
		var claimErr error
		switch {
		case len(candidate.RuleRecalcPayload) > 0:
			// A pre-cutover claim may hold the previous publication's source
			// boundary. Start a new generation to capture facts and fence its writer.
			claimErr = DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
				if err := validateHeavyStatsPermitTx(tx, ctx); err != nil {
					return err
				}
				var err error
				candidate, err = reclaimOrganizationInvoiceSummary(tx, candidate, common.GetTimestamp())
				return err
			})
		case candidate.Status == OrganizationInvoiceSummaryStatusInvalidated || (!candidate.Finalized && common.GetTimestamp() > candidate.PeriodEnd):
			candidate, claimErr = reclaimOrganizationInvoiceSummary(DB.WithContext(ctx), candidate, common.GetTimestamp())
		case candidate.Status == OrganizationInvoiceSummaryStatusFailed:
			candidate, claimErr = resumeOrganizationInvoiceSummary(candidate, common.GetTimestamp())
		}
		if claimErr != nil {
			if !errors.Is(claimErr, ErrOrganizationInvoiceBuildSuperseded) {
				return nil, claimErr
			}
			// A concurrent request may have rearmed the same generation first.
			// Adopt its current building row instead of treating a CAS conflict
			// as a failed no-progress pass and backing off useful new work.
			var current OrganizationInvoicePeriodSummary
			if err := DB.WithContext(ctx).Omit("payload", "metrics", "wallet_payload", "legacy_rule_publication", "funding_evidence").Where("id = ? AND calculation_version = ? AND status = ?", candidateId, OrganizationInvoiceSummaryCalculationVersion, OrganizationInvoiceSummaryStatusBuilding).Limit(1).Find(&current).Error; err != nil {
				return nil, err
			}
			if current.Id == 0 || len(current.RuleRecalcPayload) > 0 {
				continue
			}
			candidate = current
		}
		return organizationInvoiceBuildItemFromSummary(&candidate), nil
	}
	return nil, nil
}

func organizationInvoiceBuildItemFromSummary(summary *OrganizationInvoicePeriodSummary) *OrganizationInvoiceBuildItem {
	period := OrganizationInvoicePeriod{
		Timezone:       OrganizationInvoiceTimezone,
		StartTimestamp: summary.PeriodStart,
		EndTimestamp:   summary.PeriodEnd,
	}
	period.StartDate = time.Unix(summary.PeriodStart, 0).In(organizationInvoiceLocation).Format("2006-01-02")
	period.EndDate = time.Unix(summary.PeriodEnd, 0).In(organizationInvoiceLocation).Format("2006-01-02")
	return &OrganizationInvoiceBuildItem{Summary: *summary, Period: period}
}

// OrganizationInvoiceBuildProgress computes a coarse progress percentage for a
// building summary from its persisted usage shards. Financials and publication
// have no measured percentage, so they report only their stage. Usage is capped
// below 100 until the summary is ready; this is never a time estimate.
func OrganizationInvoiceBuildProgress(summary OrganizationInvoicePeriodSummary) int {
	if summary.Status == OrganizationInvoiceSummaryStatusReady {
		return 100
	}
	if summary.Stage != OrganizationInvoiceStageUsage {
		return 0
	}
	end := summary.PeriodEnd
	if summary.SourceAsOf >= summary.PeriodStart && summary.SourceAsOf < end {
		end = summary.SourceAsOf
	}
	total := end + 1 - summary.PeriodStart
	if total <= 0 {
		return 0
	}
	var done int64
	err := DB.Model(&OrganizationInvoiceUsageShard{}).
		Where("summary_id = ? AND revision = ? AND status = ? AND shard_start >= ? AND shard_end <= ?", summary.Id, summary.Revision, organizationInvoiceShardStatusDone, summary.PeriodStart, end+1).
		Select("COALESCE(SUM(shard_end - shard_start), 0)").Scan(&done).Error
	if err != nil {
		return 0
	}
	return min(99, int(min(done, total)*100/total))
}

// HasOrganizationInvoiceBuildWork is the scheduler's restart-safe work signal.
// It does not register new periods or automatically retry deterministic gaps.
func HasOrganizationInvoiceBuildWork(ctx context.Context) (bool, error) {
	if pending, err := hasOrganizationInvoiceTaskChanges(DB.WithContext(ctx), 0, 0); pending || err != nil {
		return pending, err
	}
	var ids []int64
	err := organizationStatsRetryDue(DB.WithContext(ctx), common.GetTimestamp()).Model(&OrganizationInvoicePeriodSummary{}).
		Where("period_end = period_start + ?", billingDaySeconds-1).
		Where("calculation_version = ? AND (status IN ? OR (status = ? AND (failure_kind IS NULL OR failure_kind <> ?) AND updated_at <= ?))", OrganizationInvoiceSummaryCalculationVersion, []OrganizationInvoiceSummaryStatus{OrganizationInvoiceSummaryStatusBuilding, OrganizationInvoiceSummaryStatusInvalidated}, OrganizationInvoiceSummaryStatusFailed, OrganizationInvoiceFailureKindData, common.GetTimestamp()-int64(organizationInvoiceSummaryFailureBackoff/time.Second)).
		Limit(1).Pluck("id", &ids).Error
	return len(ids) > 0, err
}

// A transient retry continues the same frozen generation and its saved shards.
// Explicit invalidation/refresh still starts a new revision via reclaim.
func resumeOrganizationInvoiceSummary(summary OrganizationInvoicePeriodSummary, now int64) (OrganizationInvoicePeriodSummary, error) {
	result := DB.Model(&OrganizationInvoicePeriodSummary{}).
		Where("id = ? AND revision = ? AND status = ? AND updated_at = ?", summary.Id, summary.Revision, OrganizationInvoiceSummaryStatusFailed, summary.UpdatedAt).
		Updates(map[string]any{"status": OrganizationInvoiceSummaryStatusBuilding, "failure_kind": "", "error": "", "updated_at": now})
	if result.Error != nil {
		return summary, result.Error
	}
	if result.RowsAffected != 1 {
		return summary, ErrOrganizationInvoiceBuildSuperseded
	}
	summary.Status = OrganizationInvoiceSummaryStatusBuilding
	summary.FailureKind, summary.Error = "", ""
	summary.UpdatedAt = now
	return summary, nil
}
