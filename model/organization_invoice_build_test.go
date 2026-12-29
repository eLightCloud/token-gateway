package model

import (
	"context"
	"errors"
	"fmt"
	"github.com/glebarez/sqlite"
	"gorm.io/driver/clickhouse"
	"gorm.io/driver/mysql"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/operation_setting"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// normalizeOrganizationInvoiceAggregates folds an aggregate slice into a
// comparable map keyed by (user, model, month).
func normalizeOrganizationInvoiceAggregates(items []organizationInvoiceAggregate) map[string]int64 {
	result := make(map[string]int64, len(items))
	for _, item := range items {
		key := fmt.Sprintf("%d|%s|%d", item.UserId, item.ModelName, item.PeriodMonth)
		result[key] += item.TotalQuota
	}
	return result
}

// organizationInvoiceShardTestFixture builds an organization whose membership
// windows span mid-month joins and leaves, with consume facts inside and
// outside every window, plus non-consume rows that must be ignored.
func organizationInvoiceShardTestFixture(t *testing.T) (int, OrganizationInvoicePeriod) {
	t.Helper()
	setupOrganizationTestState(t)
	const organizationId = 100
	for _, userId := range []int{10, 11, 12, 13} {
		insertOrganizationTestUser(t, userId, fmt.Sprintf("member-%d", userId))
	}
	monthStart := time.Date(2026, 8, 1, 0, 0, 0, 0, organizationInvoiceLocation)
	period, err := NewOrganizationInvoicePeriod("2026-08-01", "2026-08-31", time.Now())
	require.NoError(t, err)
	require.NoError(t, DB.Create(&Organization{Id: organizationId, Name: "shard org", Status: OrganizationStatusEnabled}).Error)
	require.NoError(t, DB.Create(&Organization{Id: 777, Name: "other org", Status: OrganizationStatusEnabled}).Error)
	require.NoError(t, DB.Create(&[]OrganizationMember{
		{OrganizationId: organizationId, UserId: 10, Role: OrganizationRoleMember, JoinedAt: 1, BillingStartAt: 1},
		// Joins mid-month: facts before Aug 10 belong to another owner.
		{OrganizationId: organizationId, UserId: 11, Role: OrganizationRoleMember,
			JoinedAt: monthStart.AddDate(0, 0, 9).Unix(), BillingStartAt: monthStart.AddDate(0, 0, 9).Unix()},
		// Leaves mid-month: facts from Aug 20 on are excluded.
		{OrganizationId: organizationId, UserId: 12, Role: OrganizationRoleMember,
			JoinedAt: 1, BillingStartAt: 1, LeftAt: monthStart.AddDate(0, 0, 19).Unix()},
		{OrganizationId: organizationId, UserId: 13, Role: OrganizationRoleMember, JoinedAt: 1, BillingStartAt: 1},
		// Same user in another organization: never part of this org's members.
		{OrganizationId: 777, UserId: 13, Role: OrganizationRoleMember, JoinedAt: 1, BillingStartAt: 1},
	}).Error)
	day := func(dayOfMonth, hour int) int64 {
		return time.Date(2026, 8, dayOfMonth, hour, 0, 0, 0, organizationInvoiceLocation).Unix()
	}
	require.NoError(t, LOG_DB.Create(&[]Log{
		// user 10: two days, two models.
		{Id: 1, UserId: 10, CreatedAt: day(5, 3), Type: LogTypeConsume, ModelName: "model-a", Quota: 100},
		{Id: 2, UserId: 10, CreatedAt: day(20, 21), Type: LogTypeConsume, ModelName: "model-b", Quota: 50},
		// user 11: one fact before the billing start (excluded), one inside.
		{Id: 3, UserId: 11, CreatedAt: day(3, 1), Type: LogTypeConsume, ModelName: "model-a", Quota: 7},
		{Id: 4, UserId: 11, CreatedAt: day(12, 6), Type: LogTypeConsume, ModelName: "model-a", Quota: 30},
		// user 12: inside the window and after leaving (excluded).
		{Id: 5, UserId: 12, CreatedAt: day(19, 23), Type: LogTypeConsume, ModelName: "model-c", Quota: 40},
		{Id: 6, UserId: 12, CreatedAt: day(25, 2), Type: LogTypeConsume, ModelName: "model-c", Quota: 60},
		// Non-consume rows must not enter usage aggregation.
		{Id: 7, UserId: 10, CreatedAt: day(6, 2), Type: LogTypeTopup, ModelName: "model-a", Quota: 500},
		{Id: 8, UserId: 10, CreatedAt: day(6, 3), Type: LogTypeRefund, ModelName: "model-a", Quota: -10},
		// Hotspot shape: many rows on one day for one user.
		{Id: 9, UserId: 13, CreatedAt: day(7, 1), Type: LogTypeConsume, ModelName: "model-a", Quota: 1},
		{Id: 10, UserId: 13, CreatedAt: day(7, 2), Type: LogTypeConsume, ModelName: "model-a", Quota: 2},
		{Id: 11, UserId: 13, CreatedAt: day(7, 23), Type: LogTypeConsume, ModelName: "model-a", Quota: 3},
	}).Error)
	return organizationId, period
}

// The day/hour shard aggregation must reproduce the single-shot member-batch
// aggregation exactly: same membership windows, same consume-type filter, same
// negative detection inputs, integer-identical quota sums.
func TestOrganizationInvoiceSliceAggregationMatchesSingleShot(t *testing.T) {
	organizationId, period := organizationInvoiceShardTestFixture(t)
	ctx := context.Background()

	singleShot, err := getOrganizationInvoiceAggregatesBatch(ctx, organizationId, period)
	require.NoError(t, err)

	wantRequests := make(map[string]int64)
	for _, row := range singleShot {
		wantRequests[fmt.Sprintf("%d|%s|%d", row.UserId, row.ModelName, row.PeriodMonth)] += row.RequestCount
	}
	shardRequests := make(map[string]int64)
	shardTotals := make(map[string]int64)
	for _, slice := range organizationInvoiceDaySlices(period) {
		items, err := aggregateOrganizationInvoiceSlice(ctx, organizationId, slice)
		require.NoError(t, err)
		for key, quota := range normalizeOrganizationInvoiceAggregates(items) {
			shardTotals[key] += quota
		}
		for _, row := range items {
			shardRequests[fmt.Sprintf("%d|%s|%d", row.UserId, row.ModelName, row.PeriodMonth)] += row.RequestCount
		}
	}
	assert.Equal(t, wantRequests, shardRequests)
	assert.Equal(t, normalizeOrganizationInvoiceAggregates(singleShot), shardTotals)
	assert.Contains(t, shardTotals, "10|model-a|202608")
	assert.EqualValues(t, map[string]int64{
		"10|model-a|202608": 100,
		"10|model-b|202608": 50,
		"11|model-a|202608": 30,
		"12|model-c|202608": 40,
		"13|model-a|202608": 6,
	}, shardTotals)

	// Hour sub-shards of one day sum to the day slice.
	day := time.Date(2026, 8, 7, 0, 0, 0, 0, organizationInvoiceLocation)
	daySlice := organizationInvoiceTimeSlice{start: day.Unix(), endExclusive: day.AddDate(0, 0, 1).Unix()}
	dayItems, err := aggregateOrganizationInvoiceSlice(ctx, organizationId, daySlice)
	require.NoError(t, err)
	var hourTotals int64
	for _, hourSlice := range organizationInvoiceHourSlices(daySlice) {
		items, err := aggregateOrganizationInvoiceSlice(ctx, organizationId, hourSlice)
		require.NoError(t, err)
		for _, quota := range normalizeOrganizationInvoiceAggregates(items) {
			hourTotals += quota
		}
	}
	assert.EqualValues(t, 6, hourTotals)
	assert.EqualValues(t, 6, normalizeOrganizationInvoiceAggregates(dayItems)["13|model-a|202608"])
}

// Done shard markers are reused on resume: deleting one day's marker rebuilds
// only that slice and never double counts the rest.
func TestOrganizationInvoiceUsageShardsResumeWithoutDoubleCount(t *testing.T) {
	organizationId, period := organizationInvoiceShardTestFixture(t)
	ctx := context.Background()
	summary, needsBuild, err := RegisterOrganizationInvoiceSummary(organizationId, period, false, period.EndTimestamp+1)
	require.NoError(t, err)
	require.True(t, needsBuild)

	first, err := buildOrganizationInvoiceUsageWithShards(ctx, summary, period)
	require.NoError(t, err)
	shards, err := LoadOrganizationInvoiceUsageShards(summary)
	require.NoError(t, err)
	assert.Len(t, shards, 31)

	// Simulate an interruption after five days: keep only the first five
	// markers and re-run; the result must be identical.
	require.NoError(t, DB.Where("shard_start > ?", shards[4].ShardStart).Delete(&OrganizationInvoiceUsageShard{}).Error)
	resumed, err := buildOrganizationInvoiceUsageWithShards(ctx, summary, period)
	require.NoError(t, err)
	assert.Equal(t, normalizeOrganizationInvoiceAggregates(first), normalizeOrganizationInvoiceAggregates(resumed))

	// A split parent with completed hour children is merged exactly once.
	splitDay := time.Date(2026, 8, 7, 0, 0, 0, 0, organizationInvoiceLocation)
	daySlice := organizationInvoiceTimeSlice{start: splitDay.Unix(), endExclusive: splitDay.AddDate(0, 0, 1).Unix()}
	require.NoError(t, DB.Where("shard_start = ?", daySlice.start).Delete(&OrganizationInvoiceUsageShard{}).Error)
	require.NoError(t, PersistOrganizationInvoiceUsageShard(summary, daySlice, organizationInvoiceShardStatusSplit, nil))
	firstHour := organizationInvoiceHourSlices(daySlice)[0]
	firstHourItems, err := aggregateOrganizationInvoiceSlice(ctx, organizationId, firstHour)
	require.NoError(t, err)
	require.NoError(t, PersistOrganizationInvoiceUsageShard(summary, firstHour, organizationInvoiceShardStatusDone, firstHourItems))
	partial, err := LoadOrganizationInvoiceUsageShards(summary)
	require.NoError(t, err)
	_, err = organizationInvoiceCoveredShards(organizationInvoiceDaySlices(period), partial)
	require.ErrorContains(t, err, "incomplete usage coverage")
	resumedSplit, err := buildOrganizationInvoiceUsageWithShards(ctx, summary, period)
	require.NoError(t, err)
	assert.Equal(t, normalizeOrganizationInvoiceAggregates(first), normalizeOrganizationInvoiceAggregates(resumedSplit))
	for _, hourSlice := range organizationInvoiceHourSlices(daySlice) {
		items, err := aggregateOrganizationInvoiceSlice(ctx, organizationId, hourSlice)
		require.NoError(t, err)
		require.NoError(t, PersistOrganizationInvoiceUsageShard(summary, hourSlice, organizationInvoiceShardStatusDone, items))
	}
	// An expensive hour can itself be split. Missing one half must remain
	// unpublished, and recovery must reuse the completed half exactly once.
	require.NoError(t, PersistOrganizationInvoiceUsageShard(summary, firstHour, organizationInvoiceShardStatusSplit, nil))
	halves := organizationInvoiceSubSlices(firstHour, false)
	items, err := aggregateOrganizationInvoiceSlice(ctx, organizationId, halves[0])
	require.NoError(t, err)
	require.NoError(t, PersistOrganizationInvoiceUsageShard(summary, halves[0], organizationInvoiceShardStatusDone, items))
	nested, err := LoadOrganizationInvoiceUsageShards(summary)
	require.NoError(t, err)
	_, err = organizationInvoiceCoveredShards(organizationInvoiceDaySlices(period), nested)
	require.ErrorContains(t, err, "incomplete usage coverage")
	nestedResult, err := buildOrganizationInvoiceUsageWithShards(ctx, summary, period)
	require.NoError(t, err)
	assert.Equal(t, normalizeOrganizationInvoiceAggregates(first), normalizeOrganizationInvoiceAggregates(nestedResult))

	split, err := buildOrganizationInvoiceUsageWithShards(ctx, summary, period)
	require.NoError(t, err)
	assert.Equal(t, normalizeOrganizationInvoiceAggregates(first), normalizeOrganizationInvoiceAggregates(split))
}

// The three bounded keyset passes partition the old whole-period Find exactly:
// structured sources, legacy candidates with a billing_source marker in
// `other`, and plain wallet rows — with NULL columns and ownership windows
// preserved, and coverage metrics counting only in-scope rows.
func TestOrganizationInvoiceBoundedWalletReadMatchesLegacyTreatment(t *testing.T) {
	t.Setenv("ORGANIZATION_INVOICE_READ_BATCH_SIZE", "2")
	setupOrganizationTestState(t)
	const organizationId = 300
	const userId = 301
	const foreignUserId = 302
	insertOrganizationTestUser(t, userId, "wallet-owner")
	insertOrganizationTestUser(t, foreignUserId, "wallet-foreign")
	require.NoError(t, DB.Create(&Organization{Id: organizationId, Name: "wallet org", Status: OrganizationStatusEnabled}).Error)
	period, err := NewOrganizationInvoicePeriod("2026-08-01", "2026-08-31", time.Now())
	require.NoError(t, err)
	require.NoError(t, DB.Create(&OrganizationMember{
		OrganizationId: organizationId,
		UserId:         userId,
		Role:           OrganizationRoleMember,
		JoinedAt:       1,
		BillingStartAt: 1,
	}).Error)
	day := func(dayOfMonth int) int64 {
		return time.Date(2026, 8, dayOfMonth, 12, 0, 0, 0, organizationInvoiceLocation).Unix()
	}
	require.NoError(t, LOG_DB.Create(&[]Log{
		{Id: 1, UserId: userId, CreatedAt: day(2), Type: LogTypeConsume, Quota: 100, BillingSource: "wallet"},
		{Id: 2, UserId: userId, CreatedAt: day(3), Type: LogTypeRefund, Quota: -30, BillingSource: "wallet"},
		{Id: 3, UserId: userId, CreatedAt: day(4), Type: LogTypeConsume, Quota: 50, BillingSource: "subscription"},
		{Id: 4, UserId: userId, CreatedAt: day(5), Type: LogTypeConsume, Quota: 10, BillingSource: "gift"},
		{Id: 5, UserId: userId, CreatedAt: day(6), Type: LogTypeConsume, Quota: 20,
			Other: `{"billing_source":"wallet","extra":"payload"}`},
		{Id: 6, UserId: userId, CreatedAt: day(7), Type: LogTypeConsume, Quota: 30},
		// Outside the period.
		{Id: 7, UserId: userId, CreatedAt: time.Date(2026, 9, 2, 12, 0, 0, 0, organizationInvoiceLocation).Unix(),
			Type: LogTypeConsume, Quota: 999, BillingSource: "wallet"},
		// In period but owned by another organization.
		{Id: 8, UserId: foreignUserId, CreatedAt: day(8), Type: LogTypeConsume, Quota: 400, BillingSource: "wallet"},
	}).Error)
	// A pre-column row: NULL billing_source with the legacy marker.
	require.NoError(t, LOG_DB.Create(&Log{
		Id: 9, UserId: userId, CreatedAt: day(9), Type: LogTypeConsume, Quota: 40,
		Other: `{"billing_source":"wallet"}`,
	}).Error)
	require.NoError(t, LOG_DB.Exec("UPDATE logs SET billing_source = NULL WHERE id = 9").Error)
	require.NoError(t, DB.Model(&User{}).Where("id = ?", userId).Update("quota", int64(500_000)).Error)

	previousQuotaPerUnit := common.QuotaPerUnit
	common.QuotaPerUnit = 500_000
	t.Cleanup(func() { common.QuotaPerUnit = previousQuotaPerUnit })

	scopes, err := getOrganizationInvoiceAccountScopes(organizationId, period)
	require.NoError(t, err)
	require.Len(t, scopes, 1)
	metrics := &OrganizationInvoiceCoverageMetrics{}
	financials, err := getOrganizationInvoiceAccountFinancials(context.Background(), organizationId, scopes, period, metrics)
	require.NoError(t, err)

	account := financials[userId]
	// wallet consume: structured 100 + legacy-marker 20 + plain 30 + NULL-source legacy 40
	assert.Equal(t, "0.0003800000", account.AIWalletDeductionAmountUSD)
	// refund counted as inflow
	assert.Equal(t, "0.0000600000", account.OtherIdentifiedInflowAmountUSD)
	assert.False(t, account.SourceFactsComplete, "unknown source must keep the account incomplete")
	assert.Equal(t, "incomplete", account.ReconciliationStatus)

	foreign, exists := financials[foreignUserId]
	assert.False(t, exists && (foreign.NetDeltaQuota != 0 || foreign.TotalInflowAmountUSD != ""), "foreign user must not appear in this organization's financials")
	assert.EqualValues(t, 7, metrics.WalletCandidateRows)
	assert.EqualValues(t, 4, metrics.StructuredSourceRows)
	assert.EqualValues(t, 3, metrics.EmptySourceRows)
	assert.EqualValues(t, 2, metrics.LegacyFallbackRows)
	assert.EqualValues(t, 1, metrics.UnknownSourceRows)
	assert.EqualValues(t, int64(len(`{"billing_source":"wallet","extra":"payload"}`)+len(`{"billing_source":"wallet"}`)), metrics.LegacyOtherBytes)
}

func TestOrganizationInvoiceDaysCalendar(t *testing.T) {
	for _, tc := range []struct {
		start, end string
		days       int
	}{
		{"2024-02-28", "2024-03-01", 3}, {"2025-12-31", "2026-01-01", 2}, {"2024-01-01", "2025-12-31", 731}, {"2026-11-01", "2026-11-30", 30},
	} {
		period, err := NewOrganizationInvoicePeriod(tc.start, tc.end, time.Now())
		require.NoError(t, err)
		days, err := OrganizationInvoiceDays(period)
		require.NoError(t, err)
		require.Len(t, days, tc.days)
		assert.Equal(t, tc.start, days[0].StartDate)
		assert.Equal(t, tc.end, days[len(days)-1].EndDate)
		for i := 1; i < len(days); i++ {
			require.Equal(t, days[i-1].EndTimestamp+1, days[i].StartTimestamp)
		}
	}
}

func TestCleanupOrganizationInvoiceUsageShardsProtectsActiveGeneration(t *testing.T) {
	require.NoError(t, DB.AutoMigrate(&OrganizationInvoiceUsageShard{}))
	setupOrganizationTestState(t)
	require.NoError(t, DB.Where("1 = 1").Delete(&OrganizationInvoiceUsageShard{}).Error)
	const organizationId = 500
	period, err := NewOrganizationInvoicePeriod("2026-08-01", "2026-08-31", time.Now())
	require.NoError(t, err)
	now := common.GetTimestamp()
	retentionCutoff := now - 8*24*3600

	active, needsBuild, err := RegisterOrganizationInvoiceSummary(organizationId, period, false, now)
	require.NoError(t, err)
	require.True(t, needsBuild)
	superseded, needsBuild, err := RegisterOrganizationInvoiceSummary(organizationId+1, period, false, now)
	require.NoError(t, err)
	require.True(t, needsBuild)
	require.NoError(t, DB.Model(&OrganizationInvoicePeriodSummary{}).Where("id = ?", superseded.Id).
		Update("revision", superseded.Revision+1).Error)

	day := time.Date(2026, 8, 5, 0, 0, 0, 0, organizationInvoiceLocation)
	nextDay := day.AddDate(0, 0, 1)
	slice := organizationInvoiceTimeSlice{start: day.Unix(), endExclusive: nextDay.Unix()}
	activeShard := OrganizationInvoiceUsageShard{
		SummaryId: active.Id, ShardStart: slice.start, ShardEnd: slice.endExclusive,
		Revision: active.Revision, Status: organizationInvoiceShardStatusDone,
		Payload: []byte("[]"), CreatedAt: retentionCutoff - 1, UpdatedAt: retentionCutoff - 1,
	}
	// Same summary, older revision on a different day: orphaned by the re-claim.
	orphanRevisionShard := activeShard
	orphanRevisionShard.ShardStart = nextDay.Unix()
	orphanRevisionShard.ShardEnd = nextDay.AddDate(0, 0, 1).Unix()
	orphanRevisionShard.Revision = active.Revision - 1
	// Superseded summary's shard: its summary is still building, but at a new revision.
	orphanCrossShard := activeShard
	orphanCrossShard.SummaryId = superseded.Id
	orphanCrossShard.Revision = superseded.Revision
	require.NoError(t, DB.Create(&[]OrganizationInvoiceUsageShard{activeShard, orphanRevisionShard, orphanCrossShard}).Error)

	deleted, err := CleanupOrganizationInvoiceUsageShards(now)
	require.NoError(t, err)
	assert.EqualValues(t, 2, deleted)

	var remaining OrganizationInvoiceUsageShard
	require.NoError(t, DB.Where("summary_id = ?", active.Id).
		Order("shard_start asc").First(&remaining).Error)
	assert.EqualValues(t, active.Revision, remaining.Revision)

	// Shards referenced by a building summary at the same revision survive
	// even when their updated_at is far past the retention cutoff.
	require.NoError(t, DB.Create(&OrganizationInvoicePeriodSummary{
		OrganizationId: organizationId + 1000, PeriodStart: period.StartTimestamp, PeriodEnd: period.EndTimestamp,
		CalculationVersion: OrganizationInvoiceSummaryCalculationVersion, Revision: 1,
		Status: OrganizationInvoiceSummaryStatusBuilding, Stage: OrganizationInvoiceStageUsage,
		SourceAsOf: period.EndTimestamp, Finalized: true, CreatedAt: retentionCutoff - 1, UpdatedAt: retentionCutoff - 1,
	}).Error)
	var freshSummary OrganizationInvoicePeriodSummary
	require.NoError(t, DB.Where("organization_id = ?", organizationId+1000).First(&freshSummary).Error)
	fresh := activeShard
	fresh.SummaryId = freshSummary.Id
	fresh.ShardStart = nextDay.AddDate(0, 0, 8).Unix()
	fresh.ShardEnd = fresh.ShardStart + 86400
	fresh.Revision = freshSummary.Revision
	require.NoError(t, DB.Create(&fresh).Error)
	deleted, err = CleanupOrganizationInvoiceUsageShards(now)
	require.NoError(t, err)
	assert.EqualValues(t, 0, deleted)
}

func TestCheckOrganizationLogIndexDriftDetectsReversedColumnOrder(t *testing.T) {
	require.NoError(t, DB.AutoMigrate(&Log{}))
	t.Cleanup(func() {
		if DB.Migrator().HasIndex(&Log{}, "idx_created_at_id") {
			require.NoError(t, DB.Migrator().DropIndex(&Log{}, "idx_created_at_id"))
		}
		require.NoError(t, DB.AutoMigrate(&Log{}))
	})

	assert.Empty(t, CheckOrganizationLogIndexDrift())

	require.NoError(t, DB.Migrator().DropIndex(&Log{}, "idx_created_at_id"))
	require.Len(t, CheckOrganizationLogIndexDrift(), 1)
	require.NoError(t, DB.Exec("CREATE INDEX idx_created_at_id ON logs (id, created_at)").Error)
	warnings := CheckOrganizationLogIndexDrift()
	require.Len(t, warnings, 1)
	assert.Contains(t, warnings[0], "idx_created_at_id")
	assert.Contains(t, warnings[0], "id, created_at")
	assert.Contains(t, warnings[0], "created_at, id")

	require.NoError(t, DB.Migrator().DropIndex(&Log{}, "idx_created_at_id"))
	require.NoError(t, DB.Exec("CREATE INDEX idx_created_at_id ON logs (created_at, id)").Error)
	assert.Empty(t, CheckOrganizationLogIndexDrift())
}

func TestOrganizationInvoiceFrozenCutoffAndShardRevision(t *testing.T) {
	organizationId, period := organizationInvoiceShardTestFixture(t)
	cutoff := time.Date(2026, 8, 7, 1, 30, 0, 0, organizationInvoiceLocation).Unix()
	summary, _, err := RegisterOrganizationInvoiceSummary(organizationId, period, false, cutoff)
	require.NoError(t, err)
	aggregates, err := buildOrganizationInvoiceUsageWithShards(context.Background(), summary, period)
	require.NoError(t, err)
	assert.Equal(t, map[string]int64{"10|model-a|202608": 100, "13|model-a|202608": 1}, normalizeOrganizationInvoiceAggregates(aggregates))
	shards, err := LoadOrganizationInvoiceUsageShards(summary)
	require.NoError(t, err)
	assert.Equal(t, cutoff+1, shards[len(shards)-1].ShardEnd)
	require.NoError(t, FailOrganizationInvoiceSummary(summary, fmt.Errorf("temporary read error")))
	require.NoError(t, DB.Model(&OrganizationInvoicePeriodSummary{}).Where("id = ?", summary.Id).Update("updated_at", cutoff).Error)
	retried, needsBuild, err := RegisterOrganizationInvoiceSummary(organizationId, period, false, cutoff+61)
	require.NoError(t, err)
	require.True(t, needsBuild)
	assert.Equal(t, summary.SourceAsOf, retried.SourceAsOf)
	assert.Equal(t, summary.Revision, retried.Revision)

	require.NoError(t, DB.Model(&OrganizationInvoicePeriodSummary{}).Where("id = ?", summary.Id).Update("revision", summary.Revision+1).Error)
	day := organizationInvoiceDaySlices(period)[0]
	require.ErrorIs(t, PersistOrganizationInvoiceUsageShard(summary, day, organizationInvoiceShardStatusDone, nil), ErrOrganizationInvoiceBuildSuperseded)
	summary.Revision++
	require.NoError(t, PersistOrganizationInvoiceUsageShard(summary, day, organizationInvoiceShardStatusDone, nil))
	current, err := LoadOrganizationInvoiceUsageShards(summary)
	require.NoError(t, err)
	require.Len(t, current, 1)
	old, err := LoadOrganizationInvoiceUsageShards(OrganizationInvoicePeriodSummary{Id: summary.Id, Revision: summary.Revision - 1})
	require.NoError(t, err)
	assert.Len(t, old, 7)
}

// Explicit DSNs must point to disposable databases: the existing invoice
// fixtures own their tables. Never load the application's SQL_DSN here.
func TestOrganizationInvoiceDatabaseMatrix(t *testing.T) {
	for _, kind := range []string{"sqlite", "mysql", "postgres"} {
		t.Run(kind, func(t *testing.T) {
			var driver gorm.Dialector
			switch kind {
			case "sqlite":
				driver = sqlite.Open(filepath.Join(t.TempDir(), "invoice.db"))
			case "mysql":
				dsn := os.Getenv("TEST_INVOICE_MYSQL_DSN")
				if dsn == "" {
					t.Skip("TEST_INVOICE_MYSQL_DSN not set")
				}
				driver = mysql.Open(dsn)
			case "postgres":
				dsn := os.Getenv("TEST_INVOICE_POSTGRES_DSN")
				if dsn == "" {
					t.Skip("TEST_INVOICE_POSTGRES_DSN not set")
				}
				driver = postgres.New(postgres.Config{DSN: dsn, PreferSimpleProtocol: true})
			}
			db, err := gorm.Open(driver, &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
			require.NoError(t, err)
			sqlDB, err := db.DB()
			require.NoError(t, err)
			sqlDB.SetMaxOpenConns(1)
			previousDB, previousLogDB := DB, LOG_DB
			previousMain, previousLog := common.MainDatabaseType(), common.LogDatabaseType()
			DB, LOG_DB = db, db
			common.SetDatabaseTypes(common.DatabaseType(kind), common.DatabaseType(kind))
			initCol()
			t.Cleanup(func() {
				DB, LOG_DB = previousDB, previousLogDB
				common.SetDatabaseTypes(previousMain, previousLog)
				initCol()
				require.NoError(t, sqlDB.Close())
			})
			versionQuery := "SELECT version()"
			if kind == "sqlite" {
				versionQuery = "SELECT sqlite_version()"
			}
			var version string
			require.NoError(t, db.Raw(versionQuery).Scan(&version).Error)
			t.Logf("database version: %s", version)
			require.NoError(t, db.AutoMigrate(&Task{}, &TaskSettlementJournal{}, &WalletMovement{}, &Midjourney{}, &User{}, &Organization{}, &OrganizationMember{}, &OrganizationBillingSettlementRule{}, &UserQuotaAdjustment{}, &UserQuotaAdjustmentLegacyFact{}, &Checkin{}, &Redemption{}, &TopUp{}, &SubscriptionOrder{}, &Log{}))
			require.NoError(t, EnsureOrganizationInvoiceSummaryTables())
			require.NoError(t, EnsureOrganizationInvoiceSummaryTables())
			t.Run("archive_lifecycle", TestOrganizationInvoiceArchiveLifecycle)
			t.Run("recent_priority", TestOrganizationInvoiceClaimsRecentDaysAheadOfHistoricalBacklog)
			t.Run("late_funding", TestOrganizationInvoiceRebuildsClosedDayAfterLateFunding)
			if kind == "postgres" {
				t.Run("foreground_settlement", testOrganizationInvoiceSettlementDuringCacheCommit)
				t.Run("bounded_discount_resume", testPostgresOrganizationInvoiceDiscountResumesSparsePage)
				t.Run("shared_prefix_window", testPostgresOrganizationInvoiceSharesPrefixBounds)
				t.Run("discount_checkpoint_generations", testPostgresOrganizationInvoiceDiscountCheckpointGenerations)
			}
			t.Run("partial_month_opening", TestOrganizationInvoiceDailyOpeningRequiresPublishedPreviousDay)
			t.Run("split_publication_upgrade", TestOrganizationInvoiceSplitPublicationUpgrade)
			t.Run("funding_batch", TestOrganizationInvoiceFundingBatchAndClassifications)
			t.Run("bounded_prefix_gap", TestOrganizationInvoiceSparsePrefix)
			t.Run("prefix_preservation", TestOrganizationInvoiceEarlierRangePreservesSuffix)
			t.Run("retry_and_migration_guard", TestOrganizationInvoiceTargetRetryAndMigrationGuard)
			t.Run("day_cache_upgrade", TestOrganizationInvoiceDayCacheUpgradePreservesFacts)
			t.Run("task_confirmation_upgrade", TestOrganizationInvoiceConfirmationMigrationPreservesUnknownAndZero)
			t.Run("final_task_expense", TestOrganizationInvoiceFinalTaskExpenseAndPartition)
			t.Run("settlement_contracts", TestOrganizationInvoiceTaskSettlementContracts)
			t.Run("unknown_expense", TestOrganizationInvoiceUnknownTaskIsVisibleAndNeverBilledAsReservation)
			t.Run("both_day_caches", TestOrganizationInvoiceReusesBothSourceDaysAcrossSnapshots)
			t.Run("empty_refund_cache", TestOrganizationInvoiceEmptyRefundCacheDetectsLateCrossPeriodRefund)
			t.Run("cleared_history", TestOrganizationInvoiceClearedHistoryNeverBecomesCompleteZero)
			t.Run("current_day_delivery", TestOrganizationInvoiceCurrentDayPendingDeliveryConverges)
			t.Run("late_lower_id", TestOrganizationInvoiceLateLowerIDRepairsSourcePartition)
			t.Run("task_change_without_log", TestOrganizationInvoiceTaskReceiptChangeWithoutLog)
			t.Run("frozen_cursor_resume", TestOrganizationInvoiceFrozenBuildResumesAfterNewerSnapshot)
			t.Run("missing_and_pending", TestOrganizationInvoiceMissingChargeAndPendingLogAreSeparate)
			t.Run("confirmed_origin_missing", TestOrganizationInvoiceConfirmedExpenseRequiresOriginalAttribution)
			t.Run("slice_equivalence", TestOrganizationInvoiceSliceAggregationMatchesSingleShot)
			t.Run("recalculation", TestOrganizationInvoiceRecalculationPreservesCachesAndDeduplicates)
			t.Run("partial_hour_resume", TestOrganizationInvoiceUsageShardsResumeWithoutDoubleCount)
			t.Run("cutoff_and_revision", TestOrganizationInvoiceFrozenCutoffAndShardRevision)
			t.Run("wallet_sources", TestOrganizationInvoiceBoundedWalletReadMatchesLegacyTreatment)
			t.Run("wallet_budget_resume", TestOrganizationInvoiceWalletBudgetResumesSplitWithoutPublishingPartialFunds)
			t.Run("opening_yield_resume", TestOrganizationInvoiceOpeningYieldRemainsResumable)
			t.Run("legacy_signed_deltas", TestPreviewAndApplyLegacyUserQuotaAdjustmentsIsScopedAndIdempotent)
			t.Run("legacy_override_opening", TestOrganizationInvoiceLegacyOverrideRepairsOpeningBaseline)
			t.Run("legacy_invalid_fact", TestLegacyQuotaAuditRejectsInvalidOwnedFacts)
			t.Run("numeric_audit_live_reconciliation", TestOrganizationInvoiceNumericAuditReconcilesLivePeriod)
			t.Run("legacy_recreated_account", TestLegacyQuotaAuditExcludesFundingBeforeAccountRecreation)
			t.Run("retention", TestCleanupOrganizationInvoiceUsageShardsProtectsActiveGeneration)
			t.Run("cache_retention_and_progress", TestOrganizationInvoiceMaintenanceAndWeightedProgress)
			t.Run("separate_log_wallet_resume", func(t *testing.T) {
				var logDriver gorm.Dialector
				switch kind {
				case "sqlite":
					logDriver = sqlite.Open(filepath.Join(t.TempDir(), "invoice-logs.db"))
				case "mysql":
					dsn := os.Getenv("TEST_INVOICE_MYSQL_LOG_DSN")
					if dsn == "" {
						t.Skip("TEST_INVOICE_MYSQL_LOG_DSN not set")
					}
					logDriver = mysql.Open(dsn)
				case "postgres":
					dsn := os.Getenv("TEST_INVOICE_POSTGRES_LOG_DSN")
					if dsn == "" {
						t.Skip("TEST_INVOICE_POSTGRES_LOG_DSN not set")
					}
					logDriver = postgres.New(postgres.Config{DSN: dsn, PreferSimpleProtocol: true})
				}
				logDB, err := gorm.Open(logDriver, &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
				require.NoError(t, err)
				pool, err := logDB.DB()
				require.NoError(t, err)
				pool.SetMaxOpenConns(1)
				previous := LOG_DB
				LOG_DB = logDB
				t.Cleanup(func() {
					LOG_DB = previous
					require.NoError(t, pool.Close())
				})
				require.NoError(t, logDB.AutoMigrate(&Log{}))
				require.NoError(t, logDB.AutoMigrate(&Log{}))
				if kind == "postgres" {
					t.Run("bounded_discount_resume", testPostgresOrganizationInvoiceDiscountResumesSparsePage)
				}
				require.NoError(t, logDB.Where("1 = 1").Delete(&Log{}).Error)
				t.Run("member_windows", TestOrganizationInvoiceSliceAggregationMatchesSingleShot)
				require.NoError(t, logDB.Where("1 = 1").Delete(&Log{}).Error)
				t.Run("wallet", TestOrganizationInvoiceWalletBudgetResumesSplitWithoutPublishingPartialFunds)
				require.NoError(t, logDB.Exec("DELETE FROM logs").Error)
				t.Run("opening", TestOrganizationInvoiceOpeningYieldRemainsResumable)
			})
			t.Run("split_topology", TestOrganizationInvoiceRecalculationReusesSplitTopology)
			t.Run("legacy_recalc_uses_fresh_facts", TestOrganizationInvoiceLegacyRecalcReclaimsEvidence)
			t.Run("claim_request_race", TestOrganizationInvoiceClaimAdoptsRequestRearmedGeneration)
			t.Run("index_order_and_missing", TestCheckOrganizationLogIndexDriftDetectsReversedColumnOrder)
			t.Run("optional_invoice_discount", func(t *testing.T) {
				assert.False(t, db.Migrator().HasIndex(&Log{}, organizationLogDiscountIndex))
				if kind != "postgres" {
					require.ErrorContains(t, MaintainOrganizationLogDiscountIndex(t.Context(), db, common.DatabaseType(kind), "prepare"), "PostgreSQL")
					assert.False(t, db.Migrator().HasIndex(&Log{}, organizationLogDiscountIndex))
					return
				}

				const userID = 982747
				logs := []Log{
					{UserId: userID, CreatedAt: 10, Type: LogTypeConsume, Other: `{"base_quota":100,"pricing_version":2}`},
					{UserId: userID, CreatedAt: 10, Type: LogTypeConsume, Other: `{"base_quota":100}`},
					{UserId: userID, CreatedAt: 10, Type: LogTypeRefund, Other: `{"base_quota":100,"pricing_version":2}`},
				}
				require.NoError(t, db.Create(&logs).Error)
				t.Cleanup(func() { require.NoError(t, db.Where("user_id = ?", userID).Delete(&Log{}).Error) })
				require.ErrorContains(t, MaintainOrganizationLogDiscountIndex(t.Context(), db, common.DatabaseTypePostgreSQL, "verify"), "prepare")
				for _, phase := range []string{"prepare", "prepare", "verify", "recover"} {
					require.NoError(t, MaintainOrganizationLogDiscountIndex(t.Context(), db, common.DatabaseTypePostgreSQL, phase))
				}
				for range 2 {
					require.NoError(t, db.AutoMigrate(&Log{}))
				}
				require.NoError(t, MaintainOrganizationLogDiscountIndex(t.Context(), db, common.DatabaseTypePostgreSQL, "verify"))
				var ids []int
				require.NoError(t, db.Model(&Log{}).Where("user_id = ? AND type = ?", userID, LogTypeConsume).
					Where("other LIKE ? AND other LIKE ?", organizationInvoiceDiscountBaseQuotaPattern, organizationInvoiceDiscountPricingVersionPattern).
					Pluck("id", &ids).Error)
				assert.Equal(t, []int{logs[0].Id}, ids)
				for range 2 {
					require.NoError(t, MaintainOrganizationLogDiscountIndex(t.Context(), db, common.DatabaseTypePostgreSQL, "drop"))
				}
				assert.False(t, db.Migrator().HasIndex(&Log{}, organizationLogDiscountIndex))
				assert.True(t, db.Migrator().HasIndex(&Log{}, "idx_created_at_id"))
				require.NoError(t, db.Exec("CREATE INDEX "+organizationLogDiscountIndex+" ON logs (created_at, id) WHERE type = 2").Error)
				require.ErrorContains(t, MaintainOrganizationLogDiscountIndex(t.Context(), db, common.DatabaseTypePostgreSQL, "drop"), "predicate")
				assert.True(t, db.Migrator().HasIndex(&Log{}, organizationLogDiscountIndex))
				require.NoError(t, db.Migrator().DropIndex(&Log{}, organizationLogDiscountIndex))
			})
			t.Run("upgrade", func(t *testing.T) {
				require.NoError(t, db.Migrator().DropTable(&OrganizationInvoiceUsageShard{}, &OrganizationInvoicePeriodSummary{}))
				require.NoError(t, db.AutoMigrate(&organizationInvoiceV4Summary{}, &organizationInvoiceV5Shard{}))
				require.NoError(t, db.Create(&organizationInvoiceV4Summary{OrganizationId: 9901, PeriodStart: 1, PeriodEnd: 2, CalculationVersion: 4, Revision: 1, Status: "ready", Payload: []byte(`{"saved":true}`)}).Error)
				require.NoError(t, db.Create(&organizationInvoiceV5Shard{SummaryId: 1, ShardStart: 10, ShardEnd: 86410, Revision: 1, Status: "split"}).Error)
				require.NoError(t, EnsureOrganizationInvoiceSummaryTables())
				require.NoError(t, EnsureOrganizationInvoiceSummaryTables())
				var preserved OrganizationInvoicePeriodSummary
				require.NoError(t, db.Where("organization_id = ?", 9901).First(&preserved).Error)
				assert.Equal(t, `{"saved":true}`, string(preserved.Payload))
				assert.False(t, db.Migrator().HasIndex(&OrganizationInvoiceUsageShard{}, "idx_org_invoice_shard"))
				require.NoError(t, db.Create(&OrganizationInvoiceUsageShard{SummaryId: 1, ShardStart: 10, ShardEnd: 3610, Revision: 1, Status: "done", Payload: []byte("[]")}).Error)
				require.NoError(t, db.Create(&OrganizationInvoiceUsageShard{SummaryId: 1, ShardStart: 10, ShardEnd: 3610, Revision: 2, Status: "done", Payload: []byte("[]")}).Error)
				var count int64
				require.NoError(t, db.Model(&OrganizationInvoiceUsageShard{}).Count(&count).Error)
				assert.EqualValues(t, 3, count)
			})
			if kind == "mysql" {
				t.Run("batch_deadline", func(t *testing.T) {
					t.Setenv("ORGANIZATION_INVOICE_SLICE_BUDGET_SECONDS", "1")
					err := withOrganizationInvoiceHeavyLogQuery(context.Background(), func(tx *gorm.DB) error { return tx.Exec("SELECT SLEEP(2)").Error })
					require.ErrorIs(t, err, context.DeadlineExceeded)
					var one int
					require.NoError(t, db.Raw("SELECT 1").Scan(&one).Error)
					assert.Equal(t, 1, one)
				})
			}
			if kind == "postgres" && os.Getenv("TEST_INVOICE_CLICKHOUSE_DSN") != "" {
				t.Run("native_clickhouse_duplicate_cursors", func(t *testing.T) {
					logDB, err := gorm.Open(clickhouse.Open(os.Getenv("TEST_INVOICE_CLICKHOUSE_DSN")), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
					require.NoError(t, err)
					LOG_DB = logDB
					common.SetDatabaseTypes(common.DatabaseTypePostgreSQL, common.DatabaseTypeClickHouse)
					t.Cleanup(func() {
						LOG_DB = db
						common.SetDatabaseTypes(common.DatabaseTypePostgreSQL, common.DatabaseTypePostgreSQL)
						conn, err := logDB.DB()
						require.NoError(t, err)
						require.NoError(t, conn.Close())
					})
					t.Setenv("LOG_SQL_CLICKHOUSE_TTL_DAYS", "0")
					t.Setenv("ORGANIZATION_INVOICE_READ_BATCH_SIZE", "2")
					require.NoError(t, migrateClickHouseLogDB())
					require.NoError(t, migrateClickHouseLogDB())
					require.NoError(t, logDB.Exec("TRUNCATE TABLE logs").Error)
					require.NoError(t, logDB.Create(&[]Log{
						{CreatedAt: 100, Type: LogTypeConsume, UserId: 10, Quota: 1, BillingSource: "wallet"},
						{CreatedAt: 100, Type: LogTypeConsume, UserId: 10, Quota: 2, BillingSource: "wallet"},
						{CreatedAt: 100, Type: LogTypeConsume, UserId: 10, Quota: 3, BillingSource: "wallet"},
					}).Error)
					var total int64
					err = forEachOrganizationInvoiceKeysetBatch[walletLogFact](context.Background(), []string{"id", "user_id", "created_at", "type", "quota", "billing_source"}, func(query *gorm.DB) *gorm.DB { return query.Where("user_id = ?", 10) }, func(rows []walletLogFact) error {
						for _, row := range rows {
							total += row.Quota
						}
						return nil
					})
					require.NoError(t, err)
					assert.EqualValues(t, 6, total)
					scopes := []organizationInvoiceAccountScope{{userId: 10, organizationId: 100, financialOwnership: []organizationInvoiceFinancialOwnership{{organizationId: 100, start: 1}}}}
					var aggregated int64
					_, err = aggregateOrganizationInvoiceWalletSource(context.Background(), scopes, OrganizationInvoicePeriod{StartTimestamp: 1, EndTimestamp: 100}, nil, func(f walletLogFact, source string) error {
						assert.Equal(t, "wallet", source)
						aggregated += f.Quota
						return nil
					})
					require.NoError(t, err)
					assert.EqualValues(t, 6, aggregated, "native aggregation must preserve every duplicate-cursor row")

					// Native ClickHouse has id=0 for historical rows; all three
					// movements at the same timestamp must survive batched reads.
					require.NoError(t, logDB.Create(&[]Log{
						{CreatedAt: 100, Type: LogTypeManage, UserId: 1, Other: `{"op":{"action":"user.quota_override","params":{"target_user_id":10,"from":"＄0 额度","to":"＄10 额度"}}}`},
						{CreatedAt: 100, Type: LogTypeManage, UserId: 1, Other: `{"op":{"action":"user.quota_subtract","params":{"target_user_id":10,"quota":"＄2 额度"}}}`},
						{CreatedAt: 100, Type: LogTypeManage, UserId: 1, Other: `{"op":{"action":"user.quota_override","params":{"target_user_id":10,"from":"＄8 额度","to":"＄5 额度"}}}`},
						{CreatedAt: 100, Type: LogTypeTopup, UserId: 10, Other: `{"admin_info":{"admin_id":1},"op":{"action":"user.quota_add","params":{"target_user_id":10,"mode":"add","from":0,"to":500000,"quota":500000,"requested_quota":500000}}}`},
					}).Error)
					candidates, err := previewLegacyUserQuotaAdjustmentsWithContext(context.Background(),
						[]organizationInvoiceAccountScope{{userId: 10, organizationId: 100,
							financialOwnership: []organizationInvoiceFinancialOwnership{{organizationId: 100, start: 1}}}},
						OrganizationInvoicePeriod{StartTimestamp: 1, EndTimestamp: 100})
					require.NoError(t, err)
					require.Len(t, candidates, 4)
					var legacyNet int64
					for _, candidate := range candidates {
						legacyNet += candidate.DeltaQuota
					}
					assert.EqualValues(t, 3_000_000, legacyNet)

					cancelCtx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
					defer cancel()
					err = withOrganizationLogQuery(cancelCtx, func(tx *gorm.DB) error { return tx.Exec("SELECT sleep(1)").Error })
					require.ErrorIs(t, err, context.DeadlineExceeded)
					var one uint8
					require.NoError(t, logDB.Raw("SELECT 1").Scan(&one).Error)
					assert.EqualValues(t, 1, one)
				})
			}
			if kind == "mysql" {
				t.Run("select_hint_timeout", func(t *testing.T) {
					t.Setenv("ORGANIZATION_INVOICE_STATEMENT_TIMEOUT_MS", "20")
					row := Log{UserId: 1, CreatedAt: 1, Type: LogTypeConsume}
					require.NoError(t, LOG_DB.Create(&row).Error)
					defer func() { require.NoError(t, LOG_DB.Delete(&row).Error) }()
					var interrupted int
					err := withOrganizationLogQuery(context.Background(), func(tx *gorm.DB) error {
						return tx.Model(&Log{}).Select("SLEEP(1)").Where("id = ?", row.Id).Limit(1).Scan(&interrupted).Error
					})
					// SLEEP is an unusual MySQL contract: an interrupted sole
					// expression may succeed with value 1 instead of error 3024.
					if err == nil {
						assert.Equal(t, 1, interrupted)
					} else {
						assert.Contains(t, err.Error(), "3024")
					}
					var one int
					require.NoError(t, LOG_DB.Raw("SELECT 1").Scan(&one).Error)
					assert.Equal(t, 1, one)
				})
			}

			if kind == "postgres" {
				t.Run("optional_source_header", func(t *testing.T) {
					var version int
					require.NoError(t, db.Raw("SELECT current_setting('server_version_num')::integer").Scan(&version).Error)
					if version < 110000 {
						require.ErrorContains(t, MaintainOrganizationLogSourceIndex(context.Background(), db, common.DatabaseTypePostgreSQL, "prepare"), "11+")
						require.ErrorContains(t, MaintainOrganizationLogWalletIndex(context.Background(), db, common.DatabaseTypePostgreSQL, "prepare", "wallet-unmarked"), "11+")
						return
					}
					for _, phase := range []string{"prepare", "prepare", "verify", "activate", "drop", "drop"} {
						require.NoError(t, MaintainOrganizationLogSourceIndex(context.Background(), db, common.DatabaseTypePostgreSQL, phase))
					}
					assert.True(t, db.Migrator().HasIndex(&Log{}, "idx_user_id_id"), "the baseline index survives rollback")
					require.NoError(t, db.Exec("CREATE INDEX idx_org_source_header ON logs(user_id,id,created_at,type)").Error)
					require.ErrorContains(t, MaintainOrganizationLogSourceIndex(context.Background(), db, common.DatabaseTypePostgreSQL, "drop"), "INCLUDE")
					require.NoError(t, db.Migrator().DropIndex(&Log{}, organizationLogSourceHeaderIndex))
					for _, candidate := range []string{"wallet-structured", "wallet-unmarked", "wallet-legacy"} {
						for _, phase := range []string{"prepare", "prepare", "verify", "activate", "recover", "drop", "drop"} {
							require.NoError(t, MaintainOrganizationLogWalletIndex(context.Background(), db, common.DatabaseTypePostgreSQL, phase, candidate), candidate+":"+phase)
						}
					}
					require.NoError(t, db.Exec(`CREATE INDEX idx_org_wallet_unmarked ON logs(user_id,type,created_at,id) INCLUDE(quota,billing_source) WHERE billing_source IS NULL`).Error)
					require.ErrorContains(t, MaintainOrganizationLogWalletIndex(context.Background(), db, common.DatabaseTypePostgreSQL, "drop", "wallet-unmarked"), "predicate")
					assert.True(t, db.Migrator().HasIndex(&Log{}, "idx_org_wallet_unmarked"), "unexpected predicates are preserved")
					require.NoError(t, db.Migrator().DropIndex(&Log{}, "idx_org_wallet_unmarked"))

				})
				t.Run("invalid_index", func(t *testing.T) {
					require.NoError(t, db.Create(&[]Log{{Id: 90001, CreatedAt: 1}, {Id: 90002, CreatedAt: 1}}).Error)
					require.Error(t, db.Exec("CREATE UNIQUE INDEX CONCURRENTLY invoice_invalid_index ON logs (created_at)").Error)
					require.NoError(t, db.Migrator().DropIndex(&Log{}, "idx_created_at_id"))
					require.NoError(t, db.Exec("ALTER INDEX invoice_invalid_index RENAME TO idx_created_at_id").Error)
					warnings := CheckOrganizationLogIndexDrift()
					require.Len(t, warnings, 1)
					assert.Contains(t, warnings[0], "invalid")
					require.NoError(t, db.Migrator().DropIndex(&Log{}, "idx_created_at_id"))
					require.NoError(t, db.AutoMigrate(&Log{}))
					require.NoError(t, db.Where("id IN ?", []int{90001, 90002}).Delete(&Log{}).Error)
				})
				t.Run("statement_timeout_isolation", func(t *testing.T) {
					t.Setenv("ORGANIZATION_INVOICE_STATEMENT_TIMEOUT_MS", "20")
					var before, after string
					require.NoError(t, db.Raw("SHOW statement_timeout").Scan(&before).Error)
					err := withOrganizationInvoiceHeavyLogQuery(context.Background(), func(tx *gorm.DB) error { return tx.Exec("SELECT pg_sleep(1)").Error })
					require.ErrorContains(t, err, "statement timeout")
					require.NoError(t, db.Raw("SHOW statement_timeout").Scan(&after).Error)
					assert.Equal(t, before, after)
				})
			}
		})
	}
}

type organizationInvoiceV4Summary struct {
	Id                 int64  `gorm:"primaryKey"`
	OrganizationId     int    `gorm:"not null;uniqueIndex:idx_org_invoice_summary_period,priority:1"`
	PeriodStart        int64  `gorm:"not null;uniqueIndex:idx_org_invoice_summary_period,priority:2"`
	PeriodEnd          int64  `gorm:"not null;uniqueIndex:idx_org_invoice_summary_period,priority:3"`
	CalculationVersion int    `gorm:"not null;uniqueIndex:idx_org_invoice_summary_period,priority:4"`
	Revision           int    `gorm:"not null"`
	Status             string `gorm:"type:varchar(16);not null;index"`
	SourceAsOf         int64  `gorm:"not null"`
	Finalized          bool   `gorm:"not null"`
	Payload            []byte
	Error              string `gorm:"type:text"`
	CreatedAt          int64
	UpdatedAt          int64
}

func (organizationInvoiceV4Summary) TableName() string {
	return "organization_invoice_period_summaries"
}

type organizationInvoiceV5Shard struct {
	Id         int64  `gorm:"primaryKey"`
	SummaryId  int64  `gorm:"not null;uniqueIndex:idx_org_invoice_shard,priority:1"`
	ShardStart int64  `gorm:"not null;uniqueIndex:idx_org_invoice_shard,priority:2"`
	ShardEnd   int64  `gorm:"not null"`
	Revision   int    `gorm:"not null"`
	Status     string `gorm:"type:varchar(16);not null"`
	Payload    []byte
	CreatedAt  int64
	UpdatedAt  int64
}

func (organizationInvoiceV5Shard) TableName() string { return "organization_invoice_usage_shards" }

// The legacy settlement operation identifies a committed task quota. Its
// later refund belongs to the wallet in October, never a second expense.
func TestOrganizationInvoiceFinalTaskExpenseAndPartition(t *testing.T) {
	setupOrganizationTestState(t)
	org := createOrganizationBillingTestFixture(t)
	configureOrganizationInvoiceTestZeroBaseline(t, org, 202609, 10, 11)
	at := beijingInvoiceTimestamp(t, "2026-09-14 20:05:47")
	require.NoError(t, DB.Create(&Task{ID: 2820, TaskID: "task-2820", UserId: 10, CreatedAt: at, Quota: 173809, Status: TaskStatusSuccess, Properties: Properties{OriginModelName: "seedance-2-5-s"}}).Error)
	operation := "task-recalculate:2820"
	require.NoError(t, LOG_DB.Create(&[]Log{
		{UserId: 10, CreatedAt: at, Type: LogTypeConsume, ModelName: "seedance-2-5-s", Quota: 4118058, Other: `{"is_task":true,"task_id":"task-2820"}`},
		{UserId: 10, CreatedAt: beijingInvoiceTimestamp(t, "2026-10-02 20:08:06"), Type: LogTypeRefund, ModelName: "seedance-2-5-s", Quota: 3944249, BillingOperationId: &operation, Other: `{"task_id":"task-2820"}`},
		{UserId: 11, CreatedAt: at, Type: LogTypeConsume, ModelName: "ordinary", Quota: 100},
	}).Error)
	period, err := NewOrganizationInvoicePeriod("2026-09-14", "2026-09-14", time.Now())
	require.NoError(t, err)
	summary, _, err := RegisterOrganizationInvoiceSummary(org, period, false, common.GetTimestamp())
	require.NoError(t, err)
	require.NoError(t, RunOrganizationInvoiceMonthlyBuild(context.Background(), &OrganizationInvoiceBuildItem{Summary: summary, Period: period}))
	stored, err := LookupOrganizationInvoiceSummary(org, period, true)
	require.NoError(t, err)
	invoice, err := DecodeOrganizationInvoiceSummary(*stored)
	require.NoError(t, err)
	assert.EqualValues(t, 173909, invoice.GrossTotalQuota)
	assert.Equal(t, "complete", invoice.ExpenseCoverage.Status)
	assert.EqualValues(t, 2, invoice.ExpenseCoverage.TotalRows)
	assert.EqualValues(t, 4118158, invoice.ExpenseCoverage.TotalQuota)
	assert.EqualValues(t, 4118058, invoice.ExpenseCoverage.TaskQuota)
	assert.EqualValues(t, 100, invoice.ExpenseCoverage.OrdinaryQuota)
	assert.EqualValues(t, invoice.ExpenseCoverage.TotalRows, invoice.ExpenseCoverage.OrdinaryRows+invoice.ExpenseCoverage.TaskRows+invoice.ExpenseCoverage.UnknownRows)
	assert.EqualValues(t, invoice.ExpenseCoverage.TotalQuota, invoice.ExpenseCoverage.OrdinaryQuota+invoice.ExpenseCoverage.TaskQuota+invoice.ExpenseCoverage.UnknownQuota)
	require.Len(t, invoice.Accounts, 2)
	assert.EqualValues(t, -4118058, invoice.Accounts[0].Financials.NetDeltaQuota, "cash reservation remains separate from final expense")
}

func TestOrganizationInvoiceTaskSettlementContracts(t *testing.T) {
	setupOrganizationTestState(t)
	org := createOrganizationBillingTestFixture(t)
	configureOrganizationInvoiceTestZeroBaseline(t, org, 202609, 10, 11)
	at := beijingInvoiceTimestamp(t, "2026-09-14 12:00:00")
	final, zero := int64(73), int64(0)
	require.NoError(t, DB.Create(&[]Task{
		{TaskID: "pending-funding", UserId: 10, CreatedAt: at, Status: TaskStatusSuccess, Quota: 1200, TaskInvoiceExpense: TaskInvoiceExpense{InvoiceOriginAt: at, InvoiceExpenseQuota: &final, InvoiceExpenseConfirmedAt: at + 5, InvoiceExpenseSource: "confirmed"}},
		{TaskID: "zero", UserId: 10, CreatedAt: at, Status: TaskStatusFailure, Quota: 800, TaskInvoiceExpense: TaskInvoiceExpense{InvoiceOriginAt: at, InvoiceExpenseQuota: &zero, InvoiceExpenseConfirmedAt: at + 5, InvoiceExpenseSource: "refunded", InvoiceExpenseApplied: true}},
		{TaskID: "fixed", UserId: 10, CreatedAt: at, Status: TaskStatusSuccess, Quota: 51, PrivateData: TaskPrivateData{BillingContext: &TaskBillingContext{PerCallBilling: true}}},
		{TaskID: "settled", UserId: 10, CreatedAt: at, Status: TaskStatusSuccess, Quota: 23, PrivateData: TaskPrivateData{BillingSource: "wallet", UsageReconciliation: &TaskUsageReconciliation{SettledAt: at + 12}}},
	}).Error)
	require.NoError(t, DB.Create(&Midjourney{MjId: "fixed", UserId: 10, SubmitTime: at * 1000, Status: "SUCCESS", Quota: 11, Action: "IMAGINE"}).Error)
	require.NoError(t, LOG_DB.Create(&[]Log{
		{UserId: 10, CreatedAt: at, Type: LogTypeConsume, ModelName: "video", Quota: 1200, Other: `{"task_id":"pending-funding","billing_stage":"reservation"}`},
		{UserId: 10, CreatedAt: at, Type: LogTypeConsume, ModelName: "video", Quota: 800, Other: `{"task_id":"zero","billing_stage":"reservation"}`},
		{UserId: 10, CreatedAt: at, Type: LogTypeConsume, ModelName: "fixed", Quota: 51, Other: `{"task_id":"fixed"}`},
		{UserId: 10, CreatedAt: at, Type: LogTypeConsume, ModelName: "mj_imagine", Quota: 11, Other: `{"task_id":"fixed"}`},
		{UserId: 10, CreatedAt: at, Type: LogTypeConsume, ModelName: "video", Quota: 20, Other: `{"task_id":"settled"}`},
		{UserId: 10, CreatedAt: at + 12, Type: LogTypeConsume, ModelName: "video", Quota: 3, Other: `{"task_id":"settled","actual_quota":23,"pre_consumed_quota":20}`},
	}).Error)
	period, err := NewOrganizationInvoicePeriod("2026-09-14", "2026-09-14", time.Now())
	require.NoError(t, err)
	summary, _, err := RegisterOrganizationInvoiceSummary(org, period, false, common.GetTimestamp())
	require.NoError(t, err)
	require.NoError(t, RunOrganizationInvoiceMonthlyBuild(t.Context(), &OrganizationInvoiceBuildItem{Summary: summary, Period: period}))
	stored, err := LookupOrganizationInvoiceSummary(org, period, true)
	require.NoError(t, err)
	invoice, err := DecodeOrganizationInvoiceSummary(*stored)
	require.NoError(t, err)
	assert.EqualValues(t, 73+51+23+11, invoice.GrossTotalQuota)
	assert.Equal(t, "complete", invoice.ExpenseCoverage.Status)
	assert.Zero(t, invoice.ExpenseCoverage.PendingTasks)
	assert.EqualValues(t, 1, invoice.PendingSettlementCount)
	assert.EqualValues(t, 1, invoice.ExpenseCoverage.PendingSettlementCount)
	assert.Zero(t, invoice.ExpenseCoverage.OrdinaryRows)
	require.NotEmpty(t, invoice.Accounts)
	assert.EqualValues(t, -(1200 + 800 + 51 + 23 + 11), invoice.Accounts[0].Financials.NetDeltaQuota)
}

func TestOrganizationInvoiceUnknownTaskIsVisibleAndNeverBilledAsReservation(t *testing.T) {
	setupOrganizationTestState(t)
	org := createOrganizationBillingTestFixture(t)
	at := beijingInvoiceTimestamp(t, "2026-09-14 20:05:47")
	require.NoError(t, DB.Create(&[]Task{
		{TaskID: "pending", UserId: 10, CreatedAt: at, Quota: 1000, Status: TaskStatusSuccess, Properties: Properties{OriginModelName: "video"}},
		{TaskID: "modern", UserId: 10, CreatedAt: at, Quota: 900, Status: TaskStatusSuccess, TaskInvoiceExpense: TaskInvoiceExpense{InvoiceOriginAt: at}, PrivateData: TaskPrivateData{BillingContext: &TaskBillingContext{PerCallBilling: true}}},
		{TaskID: "reserved", UserId: 10, CreatedAt: at, Quota: 700, Status: TaskStatusSuccess, UsagePending: true, PrivateData: TaskPrivateData{BillingContext: &TaskBillingContext{PerCallBilling: true}}},
	}).Error)
	require.NoError(t, LOG_DB.Create(&[]Log{
		{UserId: 10, CreatedAt: at, Type: LogTypeConsume, ModelName: "video", Quota: 1000, Other: `{"task_id":"pending","task_sync":true}`},
		{UserId: 10, CreatedAt: at, Type: LogTypeConsume, ModelName: "video", Quota: 900, Other: `{"task_id":"modern","billing_stage":"reservation"}`},
		{UserId: 10, CreatedAt: at, Type: LogTypeConsume, ModelName: "video", Quota: 700, Other: `{"task_id":"reserved"}`},
		{UserId: 11, CreatedAt: at, Type: LogTypeConsume, ModelName: "ordinary", Quota: 25},
		{UserId: 10, CreatedAt: at, Type: LogTypeConsume, ModelName: "orphan", Quota: 77, Other: `{"is_task":true}`},
	}).Error)
	require.NoError(t, LOG_DB.Create(&Log{UserId: 10, CreatedAt: beijingInvoiceTimestamp(t, "2026-08-01 12:00:00"), Type: LogTypeConsume, ModelName: "legacy", Quota: 100}).Error)
	period, err := NewOrganizationInvoicePeriod("2026-09-14", "2026-09-14", time.Now())
	require.NoError(t, err)
	summary, _, err := RegisterOrganizationInvoiceSummary(org, period, false, common.GetTimestamp())
	require.NoError(t, err)
	require.NoError(t, RunOrganizationInvoiceMonthlyBuild(context.Background(), &OrganizationInvoiceBuildItem{Summary: summary, Period: period}))
	stored, err := LookupOrganizationInvoiceSummary(org, period, true)
	require.NoError(t, err)
	invoice, err := DecodeOrganizationInvoiceSummary(*stored)
	require.NoError(t, err)
	assert.EqualValues(t, 25, invoice.GrossTotalQuota)
	assert.Equal(t, "incomplete", invoice.ExpenseCoverage.Status)
	assert.EqualValues(t, 1, invoice.ExpenseCoverage.UnknownRows)
	assert.EqualValues(t, 77, invoice.ExpenseCoverage.UnknownQuota)
	assert.EqualValues(t, 4, invoice.ExpenseCoverage.PendingTasks)
	assert.Zero(t, invoice.PendingSettlementCount)
	assert.NotEmpty(t, invoice.WalletWarning, "a broken historical opening must remain visible without suppressing known consumption")
}

func TestOrganizationInvoiceEmptyRefundCacheDetectsLateCrossPeriodRefund(t *testing.T) {
	setupOrganizationTestState(t)
	org := createOrganizationBillingTestFixture(t)
	period, err := NewOrganizationInvoicePeriod("2026-09-02", "2026-09-02", time.Now())
	require.NoError(t, err)
	prior := beijingInvoiceTimestamp(t, "2026-08-31 23:00:00")
	refundAt := beijingInvoiceTimestamp(t, "2026-09-02 12:00:00")
	require.NoError(t, LOG_DB.Create(&[]Log{
		{Id: 100, UserId: 10, CreatedAt: prior, Type: LogTypeConsume, Quota: 75, RequestId: "earlier-charge",
			Other: `{"base_quota":100,"personal_ratio":0.75,"pricing_version":2,"pricing_source":"organization"}`},
		{Id: 102, UserId: 10, CreatedAt: refundAt, Type: LogTypeConsume, Quota: 50},
	}).Error)
	owner, _, err := RegisterOrganizationInvoiceSummary(org, period, false, common.GetTimestamp())
	require.NoError(t, err)
	ctx, err := prepareOrganizationInvoiceSources(t.Context(), org, period, owner)
	require.NoError(t, err)
	source := ctx.Value(organizationInvoiceSourceContextKey{}).(*organizationInvoiceSource)
	require.EqualValues(t, 102, source.logId)
	scopes, err := getOrganizationInvoiceAccountScopes(org, period)
	require.NoError(t, err)
	ids, err := GetOrganizationInvoiceAccountUserIds(org, period)
	require.NoError(t, err)
	var cold, warm OrganizationInvoiceDiscounts
	require.NoError(t, buildOrganizationInvoiceRefundEvidenceCached(ctx, org, period, scopes, ids, source, &cold))
	assert.True(t, cold.RefundsAvailable)
	assert.Empty(t, cold.Refunds)
	assert.Zero(t, source.metrics.RefundEmptyCacheHits)
	require.NoError(t, buildOrganizationInvoiceRefundEvidenceCached(ctx, org, period, scopes, ids, source, &warm))
	assert.Equal(t, cold, warm)
	assert.EqualValues(t, 1, source.metrics.RefundEmptyCacheHits)

	// The refund arrives behind the captured high watermark and links to a
	// charge from a previous period. A delivery must clear the empty evidence.
	money, err := (BillingMoneySnapshot{QuotaPerUnit: "500000", ExchangeRate: "7"}).WithQuota(-25)
	require.NoError(t, err)
	payload, err := common.Marshal(map[string]any{"money_snapshot": money})
	require.NoError(t, err)
	refund := &Log{Id: 101, UserId: 10, CreatedAt: refundAt, Type: LogTypeRefund, Quota: -25, RequestId: "earlier-charge", Other: string(payload)}
	require.NoError(t, LOG_DB.Create(refund).Error)
	require.NoError(t, RefreshOrganizationInvoiceChanges(t.Context(), org, time.Now()))
	var late OrganizationInvoiceDiscounts
	require.NoError(t, buildOrganizationInvoiceRefundEvidenceCached(ctx, org, period, scopes, ids, source, &late))
	assert.True(t, late.RefundsAvailable)
	require.Len(t, late.Refunds, 1)
	assert.Equal(t, "settled", late.Refunds[0].Kind)
	assert.EqualValues(t, -25, late.Refunds[0].Quota)
	assert.Equal(t, money.Amount, late.Refunds[0].HistoricalCNY)
	assert.EqualValues(t, 1, source.metrics.RefundEmptyCacheHits)
}

func TestOrganizationInvoiceSparsePrefix(t *testing.T) {
	setupOrganizationTestState(t)
	org := createOrganizationBillingTestFixture(t)
	at := beijingInvoiceTimestamp(t, "2026-09-02 12:00:00")
	period, err := NewOrganizationInvoicePeriod("2026-09-02", "2026-09-02", time.Now())
	require.NoError(t, err)
	row := Log{Id: 900001, UserId: 10, CreatedAt: at, Type: LogTypeConsume, ModelName: "task", Quota: 30,
		Other: `{"task_id":"after-empty-prefix-pages","is_task":true}`}
	// A resumed scan must skip the large gaps on both sides of this member's
	// only matching task, even when other users widen the date's ID range.
	through := int64(21000000)
	require.NoError(t, LOG_DB.Create(&[]Log{
		{Id: 10, UserId: 11, CreatedAt: at, Type: LogTypeConsume},
		row,
		{Id: 900002, UserId: 10, CreatedAt: at + 86400, Type: LogTypeConsume, Other: `{"is_task":true}`},
		{Id: 1500000, UserId: 11, CreatedAt: at, Type: LogTypeConsume},
		{Id: int(through), UserId: 10, CreatedAt: at + 86400, Type: LogTypeConsume},
	}).Error)
	cursor := OrganizationInvoiceSourceCursor{
		OrganizationId: org, UserId: 10, Version: OrganizationInvoiceSummaryCalculationVersion,
		FromAt: period.StartTimestamp, LogId: through, PrefixUntil: period.EndTimestamp + 1,
		PrefixHead: through, PrefixLogId: 1, ReadHead: through,
	}
	require.NoError(t, DB.Create(&cursor).Error)
	source := &organizationInvoiceSource{headLogId: through, logId: through}
	ctx := context.WithValue(t.Context(), organizationInvoiceSourceContextKey{}, source)
	ctx = WithOrganizationStatsRetry(ctx, OrganizationStatsRetryState{StatsRetryRevision: 1, StatsNoProgress: 3}, 1)
	ctx, progress := WithOrganizationStatsProgress(ctx)
	require.NoError(t, prepareOrganizationInvoiceLogEvidence(ctx, source, org, []int{10}))
	assert.EqualValues(t, 1, progress.Units(), "a sparse historical page should finish without scanning the later month")
	var associated []organizationInvoiceExpenseLog
	require.NoError(t, forEachOrganizationInvoiceTaskAssociation(ctx, org, []int{10}, organizationInvoiceTimeSlice{period.StartTimestamp, at + 2}, func(rows []organizationInvoiceExpenseLog) error {
		associated = append(associated, rows...)
		return nil
	}))
	require.Len(t, associated, 1)
	assert.Equal(t, row.Id, associated[0].Id)
	require.NoError(t, DB.Where("organization_id = ? AND user_id = ?", org, 10).First(&cursor).Error)
	assert.Zero(t, cursor.PrefixUntil)
}

func testPostgresOrganizationInvoiceSharesPrefixBounds(t *testing.T) {
	setupOrganizationTestState(t)
	org := createOrganizationBillingTestFixture(t)
	at := beijingInvoiceTimestamp(t, "2026-09-02 12:00:00")
	head := int64(900102)
	for _, id := range []int{10, 11} {
		log := Log{Id: int(head) - id, UserId: id, CreatedAt: at, Type: LogTypeConsume, ModelName: "task", Quota: 30,
			Other: `{"task_id":"accounting-prefix","is_task":true}`}
		require.NoError(t, LOG_DB.Create(&log).Error)
		cursor := OrganizationInvoiceSourceCursor{
			OrganizationId: org, UserId: id, Version: OrganizationInvoiceSummaryCalculationVersion,
			FromAt: at - 3600, PrefixUntil: at + 3600, LogId: head, PrefixHead: head, ReadHead: head,
		}
		require.NoError(t, DB.Create(&cursor).Error)
	}
	const callback = "test:count_invoice_prefix_bounds"
	var boundsReads int
	require.NoError(t, LOG_DB.Callback().Row().Before("gorm:row").Register(callback, func(tx *gorm.DB) {
		if tx.Statement.Table == "logs" && strings.Contains(strings.Join(tx.Statement.Selects, " "), "COUNT(*) AS rows") {
			boundsReads++
		}
	}))
	t.Cleanup(func() { LOG_DB.Callback().Row().Remove(callback) })
	source := &organizationInvoiceSource{headLogId: head, logId: head}
	require.NoError(t, prepareOrganizationInvoiceLogEvidence(t.Context(), source, org, []int{10, 11}))
	assert.Equal(t, 1, boundsReads)
	var finished []OrganizationInvoiceSourceCursor
	require.NoError(t, DB.Where("organization_id = ?", org).Find(&finished).Error)
	require.Len(t, finished, 2)
	for _, cursor := range finished {
		assert.Zero(t, cursor.PrefixUntil)
	}
	period, err := NewOrganizationInvoicePeriod("2026-09-02", "2026-09-02", time.Now())
	require.NoError(t, err)
	var associated []organizationInvoiceExpenseLog
	require.NoError(t, forEachOrganizationInvoiceTaskAssociation(t.Context(), org, []int{10, 11}, organizationInvoiceTimeSlice{period.StartTimestamp, at + 2}, func(rows []organizationInvoiceExpenseLog) error {
		associated = append(associated, rows...)
		return nil
	}))
	require.Len(t, associated, 2)
	assert.ElementsMatch(t, []int{10, 11}, []int{associated[0].UserId, associated[1].UserId})
}

func testPostgresOrganizationInvoiceDiscountCheckpointGenerations(t *testing.T) {
	setupOrganizationTestState(t)
	org := createOrganizationBillingTestFixture(t)
	first, err := NewOrganizationInvoicePeriod("2026-09-02", "2026-09-02", time.Now())
	require.NoError(t, err)
	second, err := NewOrganizationInvoicePeriod("2026-09-02", "2026-09-03", time.Now())
	require.NoError(t, err)
	a, _, err := RegisterOrganizationInvoiceSummary(org, first, false, second.EndTimestamp+1)
	require.NoError(t, err)
	b, _, err := RegisterOrganizationInvoiceSummary(org, second, false, second.EndTimestamp+1)
	require.NoError(t, err)
	const total = 9000
	var logs []Log
	for i := range total {
		logs = append(logs, Log{UserId: 10, CreatedAt: first.StartTimestamp + 1, Type: LogTypeConsume,
			ModelName: fmt.Sprintf("discount-checkpoint-model-%04d", i), Quota: 75,
			Other: `{"base_quota":100,"personal_ratio":0.75,"pricing_version":2,"pricing_source":"organization"}`})
	}
	require.NoError(t, LOG_DB.CreateInBatches(&logs, 100).Error)
	sources := []*organizationInvoiceSource{
		{owner: &a, logId: int64(logs[total-1].Id), evidenceAt: second.EndTimestamp + 1, scopeHash: "overlapping-discount-days"},
		{owner: &b, logId: int64(logs[total-1].Id), evidenceAt: second.EndTimestamp + 1, scopeHash: "overlapping-discount-days"},
	}
	periods := []OrganizationInvoicePeriod{first, second}
	members := map[int][]OrganizationMember{10: {{UserId: 10, JoinedAt: 1}}}
	shared, err := loadOrganizationInvoiceDayCache(t.Context(), org, organizationInvoiceDaySlices(first)[0], sources[0], organizationInvoiceDiscountCacheScope+sources[0].scopeHash)
	require.NoError(t, err)
	runPages := func(i, pages, expected int) {
		t.Helper()
		source := sources[i]
		checks := 0
		ctx := context.WithValue(t.Context(), organizationInvoiceSourceContextKey{}, source)
		ctx = WithOrganizationStatsAdmission(ctx, func() bool { checks++; return checks <= pages+2 })
		ctx, progress := WithOrganizationStatsProgress(WithOrganizationStatsRetry(ctx, OrganizationStatsRetryState{
			StatsRetryRevision: source.owner.Revision, StatsNoProgress: 1,
		}, source.owner.Revision))
		_, err := collectOrganizationInvoiceChargeDiscounts(ctx, org, periods[i], []int{10}, members, source)
		require.ErrorIs(t, err, ErrOrganizationStatsResourceBusy)
		require.EqualValues(t, 1, progress.Units())
		saved, err := loadOrganizationInvoiceDiscountCheckpoint(ctx, shared, source)
		require.NoError(t, err)
		require.EqualValues(t, logs[expected-1].Id, saved.LogId)
		require.Len(t, saved.Day.Rows, expected)
	}
	runPages(0, 1, 1000)
	runPages(1, 1, 1000)
	runPages(0, 7, 8000)
	runPages(1, 1, 2000)
	var chunks []OrganizationInvoiceDayCache
	require.NoError(t, organizationInvoiceDiscountCheckpointParts(DB, shared, organizationInvoiceDiscountCheckpointKey(sources[0])).Find(&chunks).Error)
	require.Greater(t, len(chunks), 1)
	for _, chunk := range chunks {
		assert.LessOrEqual(t, len(chunk.Usage), organizationInvoiceDiscountCacheMaxBytes)
	}
	ctx := context.WithValue(t.Context(), organizationInvoiceSourceContextKey{}, sources[0])
	before, err := loadOrganizationInvoiceDiscountCheckpoint(ctx, shared, sources[0])
	require.NoError(t, err)
	const callback = "test:fail_discount_checkpoint_second_fragment"
	writeFailure := errors.New("checkpoint fragment was interrupted")
	require.NoError(t, DB.Callback().Create().Before("gorm:create").Register(callback, func(tx *gorm.DB) {
		row, ok := tx.Statement.Dest.(*OrganizationInvoiceDayCache)
		if ok && row.ScopeHash == organizationInvoiceDiscountCheckpointKey(sources[0])+"0000000001" {
			_ = tx.AddError(writeFailure)
		}
	}))
	writeErr := saveOrganizationInvoiceDiscountCheckpoint(ctx, shared, sources[0], organizationInvoiceDiscountCheckpoint{
		CreatedAt: before.CreatedAt, LogId: before.LogId + 1, Day: before.Day,
	})
	require.NoError(t, DB.Callback().Create().Remove(callback))
	require.ErrorIs(t, writeErr, writeFailure)
	after, err := loadOrganizationInvoiceDiscountCheckpoint(ctx, shared, sources[0])
	require.NoError(t, err)
	assert.Equal(t, before, after)

	result, err := collectOrganizationInvoiceChargeDiscounts(ctx, org, first, []int{10}, members, sources[0])
	require.NoError(t, err)
	require.Len(t, result, total)
	var base, charged int64
	for _, row := range result {
		base += row.Base
		charged += row.Charged
	}
	assert.EqualValues(t, 900000, base)
	assert.EqualValues(t, 675000, charged)
	checks := 0
	resumed, err := collectOrganizationInvoiceChargeDiscounts(WithOrganizationStatsAdmission(ctx, func() bool {
		checks++
		return checks <= 2 // Loading a complete day requires no log scan.
	}), org, first, []int{10}, members, sources[0])
	require.NoError(t, err)
	assert.Equal(t, result, resumed)
}

func testPostgresOrganizationInvoiceDiscountResumesSparsePage(t *testing.T) {
	setupOrganizationTestState(t)
	t.Setenv("ORGANIZATION_INVOICE_READ_BATCH_SIZE", "1")
	org := createOrganizationBillingTestFixture(t)
	day := beijingInvoiceTimestamp(t, "2026-09-02 00:00:00")
	period, err := NewOrganizationInvoicePeriod("2026-09-02", "2026-09-02", time.Now())
	require.NoError(t, err)
	summary, _, err := RegisterOrganizationInvoiceSummary(org, period, false, day+86400)
	require.NoError(t, err)
	logs := []Log{
		{UserId: 10, CreatedAt: day + 1, Type: LogTypeConsume, ModelName: "discounted", Quota: 75,
			Other: `{"base_quota":100,"personal_ratio":0.75,"pricing_version":2,"pricing_source":"organization"}`},
		{UserId: 10, CreatedAt: day + 1, Type: LogTypeConsume, ModelName: "unmarked", Quota: 10},
		{UserId: 10, CreatedAt: day + 1, Type: LogTypeConsume, ModelName: "discounted", Quota: 150,
			Other: `{"base_quota":200,"personal_ratio":0.75,"pricing_version":2,"pricing_source":"organization"}`},
	}
	require.NoError(t, LOG_DB.Create(&logs).Error)
	source := &organizationInvoiceSource{owner: &summary, logId: int64(logs[2].Id), evidenceAt: day + 86400, scopeHash: "discount-resume"}
	ctx := context.WithValue(t.Context(), organizationInvoiceSourceContextKey{}, source)
	yields := 0
	interrupted, progress := WithOrganizationStatsProgress(WithOrganizationStatsAdmission(ctx, func() bool {
		yields++
		return yields <= 4 // enter range and read two raw pages
	}))
	interrupted = WithOrganizationStatsRetry(interrupted, OrganizationStatsRetryState{
		StatsRetryRevision: summary.Revision, StatsNoProgress: 1,
	}, summary.Revision)
	var members []OrganizationMember
	require.NoError(t, DB.Where("organization_id = ? AND user_id = ?", org, 10).Find(&members).Error)
	require.NotEmpty(t, members)
	memberByID := map[int][]OrganizationMember{10: members}
	_, err = collectOrganizationInvoiceChargeDiscounts(interrupted, org, period, []int{10}, memberByID, source)
	require.ErrorIs(t, err, ErrOrganizationStatsResourceBusy)
	require.Positive(t, progress.Units(), "even a page with no candidate advances a persisted scan")
	cache, err := loadOrganizationInvoiceDayCache(ctx, org, organizationInvoiceDaySlices(period)[0], source, organizationInvoiceDiscountCacheScope+source.scopeHash)
	require.NoError(t, err)
	require.Empty(t, cache.Usage, "unfinished work is never a shared result")
	partial, err := loadOrganizationInvoiceDiscountCheckpoint(ctx, cache, source)
	require.NoError(t, err)
	require.EqualValues(t, logs[1].Id, partial.LogId)
	require.NoError(t, LOG_DB.Create(&Log{UserId: 10, CreatedAt: day + 1, Type: LogTypeConsume, ModelName: "discounted", Quota: 75,
		Other: logs[0].Other}).Error)
	result, err := collectOrganizationInvoiceChargeDiscounts(ctx, org, period, []int{10}, memberByID, source)
	require.NoError(t, err)
	require.Len(t, result, 1)
	for _, row := range result {
		assert.EqualValues(t, 300, row.Base)
		assert.EqualValues(t, 225, row.Charged)
		assert.EqualValues(t, 2, row.Records)
	}
	require.NoError(t, DB.Where("organization_id = ? AND scope_hash = ?", org, cache.ScopeHash).First(cache).Error)
	var completed organizationInvoiceDiscountDay
	require.NoError(t, common.Unmarshal(cache.Usage, &completed))
	require.Len(t, completed.Rows, 1)
}

func TestOrganizationInvoiceReusesBothSourceDaysAcrossSnapshots(t *testing.T) {
	setupOrganizationTestState(t)
	t.Setenv("ORGANIZATION_INVOICE_READ_BATCH_SIZE", "1")
	org := createOrganizationBillingTestFixture(t)
	configureOrganizationInvoiceTestZeroBaseline(t, org, 202609, 10, 11)
	firstAt := beijingInvoiceTimestamp(t, "2026-09-01 12:00:00")
	require.NoError(t, LOG_DB.Create(&Log{UserId: 10, CreatedAt: firstAt, Type: LogTypeConsume, ModelName: "ordinary", Quota: 50}).Error)
	first, err := NewOrganizationInvoicePeriod("2026-09-01", "2026-09-01", time.Now())
	require.NoError(t, err)
	s, _, err := RegisterOrganizationInvoiceSummary(org, first, false, common.GetTimestamp())
	require.NoError(t, err)
	require.NoError(t, RunOrganizationInvoiceMonthlyBuild(context.Background(), &OrganizationInvoiceBuildItem{Summary: s, Period: first}))
	require.NoError(t, LOG_DB.Create(&[]Log{
		{UserId: 10, CreatedAt: beijingInvoiceTimestamp(t, "2026-09-02 12:00:00"), Type: LogTypeConsume, ModelName: "ordinary", Quota: 75,
			Other: `{"base_quota":100,"personal_ratio":0.75,"pricing_version":2,"pricing_source":"organization"}`},
		{UserId: 10, CreatedAt: beijingInvoiceTimestamp(t, "2026-09-04 12:00:00"), Type: LogTypeConsume, ModelName: "ordinary", Quota: 150,
			Other: `{"base_quota":200,"personal_ratio":0.75,"pricing_version":2,"pricing_source":"organization"}`},
	}).Error)
	second, err := NewOrganizationInvoicePeriod("2026-09-01", "2026-09-04", time.Now())
	require.NoError(t, err)
	s, _, err = RegisterOrganizationInvoiceSummary(org, second, false, common.GetTimestamp())
	require.NoError(t, err)
	require.NoError(t, RunOrganizationInvoiceMonthlyBuild(context.Background(), &OrganizationInvoiceBuildItem{Summary: s, Period: second}))
	var stored OrganizationInvoicePeriodSummary
	require.NoError(t, DB.First(&stored, s.Id).Error)
	var metrics OrganizationInvoiceCoverageMetrics
	require.NoError(t, common.UnmarshalJsonStr(stored.Metrics, &metrics))
	if common.UsingLogDatabase(common.DatabaseTypePostgreSQL) {
		assert.Zero(t, metrics.DiscountDayCacheHits)
		assert.EqualValues(t, 2, metrics.DiscountDaysScanned, "usage proves days one and three contain no discount candidates")
	} else {
		assert.EqualValues(t, 1, metrics.DiscountDayCacheHits, "the first day was checked and had no matching evidence")
		assert.EqualValues(t, 3, metrics.DiscountDaysScanned)
	}
	assert.EqualValues(t, 1, metrics.DiscountScanRanges)
	assert.EqualValues(t, 1, metrics.UsageDayCacheHits)
	assert.EqualValues(t, 3, metrics.UsageDaysComputed)
	assert.EqualValues(t, 1, metrics.WalletDayCacheHits)
	assert.EqualValues(t, 3, metrics.WalletDaysComputed)
	invoice, err := DecodeOrganizationInvoiceSummary(stored)
	require.NoError(t, err)
	assert.EqualValues(t, 275, invoice.GrossTotalQuota)
	assert.EqualValues(t, -275, invoice.Accounts[0].Financials.NetDeltaQuota)
	require.NotNil(t, invoice.Discounts)
	assert.Equal(t, "partial", invoice.Discounts.Status)
	assert.EqualValues(t, 3, invoice.Discounts.RawRows)
	require.Len(t, invoice.Discounts.Rows, 1)
	assert.EqualValues(t, 75, invoice.Discounts.CustomerCoverage().Discount)

	token, err := OrganizationInvoiceRecalculationToken(org, []OrganizationInvoicePeriod{second})
	require.NoError(t, err)
	require.NoError(t, RecalculateOrganizationInvoicePeriods(t.Context(), org, []OrganizationInvoicePeriod{second}, token))
	current, err := LookupOrganizationInvoiceSummary(org, second, false)
	require.NoError(t, err)
	require.NoError(t, RunOrganizationInvoiceMonthlyBuild(t.Context(), &OrganizationInvoiceBuildItem{Summary: *current, Period: second}))
	require.NoError(t, DB.First(&stored, s.Id).Error)
	require.NoError(t, common.UnmarshalJsonStr(stored.Metrics, &metrics))
	if common.UsingLogDatabase(common.DatabaseTypePostgreSQL) {
		assert.EqualValues(t, 2, metrics.DiscountDayCacheHits, "only days with candidates need a separate discount cache")
	} else {
		assert.EqualValues(t, 4, metrics.DiscountDayCacheHits)
	}
	assert.Zero(t, metrics.DiscountDaysScanned)
	assert.Zero(t, metrics.DiscountScanRanges)
	cached, err := DecodeOrganizationInvoiceSummary(stored)
	require.NoError(t, err)
	assert.Equal(t, invoice.Discounts, cached.Discounts)

	fourth, err := NewOrganizationInvoicePeriod("2026-09-04", "2026-09-04", time.Now())
	require.NoError(t, err)
	oneDay, _, err := RegisterOrganizationInvoiceSummary(org, fourth, false, common.GetTimestamp())
	require.NoError(t, err)
	require.NoError(t, RunOrganizationInvoiceMonthlyBuild(t.Context(), &OrganizationInvoiceBuildItem{Summary: oneDay, Period: fourth}))
	require.NoError(t, DB.First(&oneDay, oneDay.Id).Error)
	require.NoError(t, common.UnmarshalJsonStr(oneDay.Metrics, &metrics))
	assert.EqualValues(t, 1, metrics.DiscountDayCacheHits)
	assert.Zero(t, metrics.DiscountScanRanges)
	dayInvoice, err := DecodeOrganizationInvoiceSummary(oneDay)
	require.NoError(t, err)
	require.Len(t, dayInvoice.Discounts.Rows, 1)
	assert.EqualValues(t, 50, dayInvoice.Discounts.CustomerCoverage().Discount)

	// Late rows dirty their own dates. The cached day between them keeps the two reads separate.
	require.NoError(t, LOG_DB.Create(&[]Log{
		{UserId: 10, CreatedAt: firstAt, Type: LogTypeConsume, ModelName: "ordinary", Quota: 5,
			Other: `{"base_quota":10,"personal_ratio":0.5,"pricing_version":2,"pricing_source":"user"}`},
		{UserId: 10, CreatedAt: beijingInvoiceTimestamp(t, "2026-09-03 12:00:00"), Type: LogTypeConsume, ModelName: "ordinary", Quota: 5,
			Other: `{"base_quota":10,"personal_ratio":0.5,"pricing_version":2,"pricing_source":"user"}`},
	}).Error)
	require.NoError(t, InvalidateOrganizationInvoiceSummaries(org, 202609))
	s, _, err = RegisterOrganizationInvoiceSummary(org, second, false, common.GetTimestamp())
	require.NoError(t, err)
	require.NoError(t, RunOrganizationInvoiceMonthlyBuild(context.Background(), &OrganizationInvoiceBuildItem{Summary: s, Period: second}))
	require.NoError(t, DB.First(&stored, s.Id).Error)
	invoice, err = DecodeOrganizationInvoiceSummary(stored)
	require.NoError(t, err)
	assert.EqualValues(t, 285, invoice.GrossTotalQuota)
	require.NoError(t, common.UnmarshalJsonStr(stored.Metrics, &metrics))
	assert.EqualValues(t, 2, metrics.DiscountDayCacheHits)
	assert.EqualValues(t, 2, metrics.DiscountDaysScanned)
	assert.EqualValues(t, 2, metrics.DiscountScanRanges)
	require.Len(t, invoice.Discounts.Rows, 2)
	assert.EqualValues(t, 85, invoice.Discounts.CustomerCoverage().Discount)
	assert.EqualValues(t, 2, metrics.UsageDayCacheHits)
	assert.EqualValues(t, 2, metrics.WalletDayCacheHits)
}

type organizationInvoiceLegacyTaskRow struct {
	ID        int64 `gorm:"primaryKey"`
	UserId    int
	TaskID    string
	CreatedAt int64
	Quota     int
	Status    string
}

func (organizationInvoiceLegacyTaskRow) TableName() string { return "tasks" }

type organizationInvoiceV9Cursor struct {
	OrganizationId int `gorm:"primaryKey;autoIncrement:false"`
	UserId         int `gorm:"primaryKey;autoIncrement:false"`
	Version        int
	FromAt         int64
	LogId          int64
}

func (organizationInvoiceV9Cursor) TableName() string { return "organization_invoice_source_cursors" }

func TestOrganizationInvoiceConfirmationMigrationPreservesUnknownAndZero(t *testing.T) {
	setupOrganizationTestState(t)
	require.NoError(t, DB.Migrator().DropTable(&Task{}))
	require.NoError(t, DB.AutoMigrate(&organizationInvoiceLegacyTaskRow{}))
	require.NoError(t, DB.Create(&organizationInvoiceLegacyTaskRow{ID: 1, UserId: 10, TaskID: "legacy-receipt", CreatedAt: 1, Quota: 100, Status: "SUCCESS"}).Error)
	require.NoError(t, DB.AutoMigrate(&Task{}, &Midjourney{}, &TaskSettlementJournal{}, &WalletMovement{}))
	require.NoError(t, DB.Migrator().DropTable(&OrganizationInvoiceSourceCursor{}))
	require.NoError(t, DB.AutoMigrate(&organizationInvoiceV9Cursor{}))
	require.NoError(t, DB.Create(&organizationInvoiceV9Cursor{OrganizationId: 100, UserId: 10, Version: 9, FromAt: 1, LogId: 123}).Error)
	require.NoError(t, EnsureOrganizationInvoiceSummaryTables())
	var upgraded OrganizationInvoiceSourceCursor
	require.NoError(t, DB.Where("organization_id = ? AND user_id = ?", 100, 10).First(&upgraded).Error)
	assert.EqualValues(t, 123, upgraded.LogId)
	assert.True(t, DB.Migrator().HasIndex(&OrganizationInvoiceSourceCursor{}, "idx_org_invoice_source_user"))
	require.NoError(t, DB.AutoMigrate(&Task{}, &Midjourney{}, &TaskSettlementJournal{}, &WalletMovement{}))
	require.NoError(t, EnsureOrganizationInvoiceSummaryTables())
	var task Task
	require.NoError(t, DB.First(&task, 1).Error)
	assert.EqualValues(t, 100, task.Quota)
	assert.Nil(t, task.InvoiceExpenseQuota, "migration must not turn unknown historical fees into confirmed zero")
	require.NoError(t, ConfirmTaskInvoiceExpense(TaskSettlementEntityTask, task.ID, 0, "task-refund:1"))
	require.NoError(t, DB.First(&task, 1).Error)
	require.NotNil(t, task.InvoiceExpenseQuota)
	assert.Zero(t, *task.InvoiceExpenseQuota)
	assert.EqualValues(t, 100, task.Quota, "confirming a result never moves funds or rewrites the task quota")
	require.NoError(t, registerOrganizationInvoiceSourceCoverage(context.Background(), 100, []int{10}, 1, 20))
	require.NoError(t, DB.Where("organization_id = ? AND user_id = ?", 100, 10).First(&upgraded).Error)
	assert.Zero(t, upgraded.LogId, "an old source cursor cannot skip the new delivery guarantees")
	assert.Equal(t, OrganizationInvoiceSummaryCalculationVersion, upgraded.Version)
	assert.EqualValues(t, 20, upgraded.CoveredThrough)

}

// A confirmed free task can still lack its cash charge. The subtotal remains
// reliable, while the wallet diagnosis names the missing evidence. A pending
// ordinary outbox is coverage-only, never invented consumption.
func TestOrganizationInvoiceMissingChargeAndPendingLogAreSeparate(t *testing.T) {
	setupOrganizationTestState(t)
	org := createOrganizationBillingTestFixture(t)
	configureOrganizationInvoiceTestZeroBaseline(t, org, 202609, 10, 11)
	at := beijingInvoiceTimestamp(t, "2026-09-14 12:00:00")
	zero := int64(0)
	require.NoError(t, DB.Create(&Task{ID: 140, TaskID: "missing-charge", UserId: 10, CreatedAt: at, Quota: 0, Status: TaskStatusFailure, Properties: Properties{OriginModelName: "video"}, TaskInvoiceExpense: TaskInvoiceExpense{InvoiceOriginAt: at, InvoiceExpenseQuota: &zero, InvoiceExpenseApplied: true, InvoiceExpenseConfirmedAt: at + 10, InvoiceExpenseSource: "task-refund:140"}}).Error)
	require.NoError(t, LOG_DB.Create(&[]Log{{UserId: 10, CreatedAt: at + 10, Type: LogTypeRefund, Quota: 5387, ModelName: "video", Other: `{"task_id":"missing-charge"}`}, {UserId: 11, CreatedAt: at, Type: LogTypeConsume, Quota: 25, ModelName: "ordinary"}, {UserId: 10, CreatedAt: at, Type: LogTypeConsume, Quota: 5387, ModelName: "video"}}).Error)
	payload, err := common.Marshal(RecordTaskBillingLogParams{UserId: 11, CreatedAt: at, LogType: LogTypeConsume, Quota: 75, ModelName: "ordinary"})
	require.NoError(t, err)
	require.NoError(t, DB.Create(&TaskSettlementJournal{RequestId: "ordinary-awaiting-delivery", UserId: 11, Operation: TaskSettlementOperationSettle, BillingSource: "wallet", CreatedAt: at, Applied: true, LogDone: false, LogPayload: string(payload)}).Error)
	p, err := NewOrganizationInvoicePeriod("2026-09-14", "2026-09-14", time.Now())
	require.NoError(t, err)
	s, _, err := RegisterOrganizationInvoiceSummary(org, p, false, common.GetTimestamp())
	require.NoError(t, err)
	require.NoError(t, RunOrganizationInvoiceMonthlyBuild(context.Background(), &OrganizationInvoiceBuildItem{Summary: s, Period: p}))
	stored, err := LookupOrganizationInvoiceSummary(org, p, true)
	require.NoError(t, err)
	invoice, err := DecodeOrganizationInvoiceSummary(*stored)
	require.NoError(t, err)
	assert.EqualValues(t, 25, invoice.GrossTotalQuota)
	assert.Zero(t, invoice.ExpenseCoverage.PendingTasks)
	assert.EqualValues(t, 1, invoice.ExpenseCoverage.PendingSourceRows)
	assert.EqualValues(t, 1, invoice.ExpenseCoverage.UnknownRows, "an unlinked precharge must not become ordinary final consumption")
	assert.Equal(t, "incomplete", invoice.ExpenseCoverage.Status)
	require.Len(t, invoice.ExpenseCoverage.WalletIssues, 1)
	assert.Equal(t, "original_task_charge_missing", invoice.ExpenseCoverage.WalletIssues[0].Reason)
	assert.Equal(t, "incomplete", invoice.Accounts[0].Financials.ReconciliationStatus)
}

// A confirmed amount without its consumption attribution is not enough to
// choose a billing month or factor. Keep other reliable consumption visible.
func TestOrganizationInvoiceConfirmedExpenseRequiresOriginalAttribution(t *testing.T) {
	setupOrganizationTestState(t)
	org := createOrganizationBillingTestFixture(t)
	configureOrganizationInvoiceTestZeroBaseline(t, org, 202609, 10, 11)
	at := beijingInvoiceTimestamp(t, "2026-09-14 12:00:00")
	final := int64(99)
	require.NoError(t, DB.Create(&Task{TaskID: "missing-attribution", UserId: 10, CreatedAt: at, Quota: 99, Status: TaskStatusSuccess, Properties: Properties{OriginModelName: "video"}, TaskInvoiceExpense: TaskInvoiceExpense{InvoiceExpenseQuota: &final, InvoiceExpenseApplied: true, InvoiceExpenseConfirmedAt: at, InvoiceExpenseSource: "task-fixed:legacy"}}).Error)
	require.NoError(t, LOG_DB.Create(&Log{UserId: 11, CreatedAt: at, Type: LogTypeConsume, Quota: 25, ModelName: "ordinary"}).Error)
	p, err := NewOrganizationInvoicePeriod("2026-09-14", "2026-09-14", time.Now())
	require.NoError(t, err)
	s, _, err := RegisterOrganizationInvoiceSummary(org, p, false, common.GetTimestamp())
	require.NoError(t, err)
	require.NoError(t, RunOrganizationInvoiceMonthlyBuild(context.Background(), &OrganizationInvoiceBuildItem{Summary: s, Period: p}))
	stored, err := LookupOrganizationInvoiceSummary(org, p, true)
	require.NoError(t, err)
	invoice, err := DecodeOrganizationInvoiceSummary(*stored)
	require.NoError(t, err)
	assert.EqualValues(t, 25, invoice.GrossTotalQuota)
	assert.Equal(t, "incomplete", invoice.ExpenseCoverage.Status)
	assert.EqualValues(t, 1, invoice.ExpenseCoverage.PendingTasks)
	require.Len(t, invoice.ExpenseCoverage.Issues, 1)
	assert.Equal(t, "expense_origin_missing", invoice.ExpenseCoverage.Issues[0].Reason)
}

func TestOrganizationInvoiceClearedHistoryNeverBecomesCompleteZero(t *testing.T) {
	t.Setenv("LOG_ALLOW_DELETION", "true")
	setupOrganizationTestState(t)
	require.NoError(t, DB.Migrator().DropTable(&OrganizationInvoiceModelSet{}))
	org := createOrganizationBillingTestFixture(t)
	configureOrganizationInvoiceTestZeroBaseline(t, org, 202609, 10, 11)
	at := beijingInvoiceTimestamp(t, "2026-09-01 12:00:00")
	deleted, err := DeleteOldLogBatch(context.Background(), at+1, 100)
	require.NoError(t, err)
	assert.Zero(t, deleted)
	retainedBefore, err := organizationInvoiceClearedBefore(context.Background())
	require.NoError(t, err)
	assert.Zero(t, retainedBefore, "an empty cleanup must not invent a loss of source evidence")
	require.NoError(t, LOG_DB.Create(&[]Log{{UserId: 10, CreatedAt: at, Type: LogTypeConsume, Quota: 50, ModelName: "ordinary"}, {UserId: 11, CreatedAt: at + 86400, Type: LogTypeConsume, Quota: 75, ModelName: "ordinary"}}).Error)
	period, err := NewOrganizationInvoicePeriod("2026-09-01", "2026-09-01", time.Now())
	require.NoError(t, err)
	summary, _, err := RegisterOrganizationInvoiceSummary(org, period, false, common.GetTimestamp())
	require.NoError(t, err)
	require.NoError(t, RunOrganizationInvoiceMonthlyBuild(context.Background(), &OrganizationInvoiceBuildItem{Summary: summary, Period: period}))
	before, err := LookupOrganizationInvoiceSummary(org, period, true)
	require.NoError(t, err)
	invoice, err := DecodeOrganizationInvoiceSummary(*before)
	require.NoError(t, err)
	assert.EqualValues(t, 50, invoice.GrossTotalQuota)
	assert.Equal(t, "complete", invoice.ExpenseCoverage.Status)
	rows, err := DeleteOldLogBatch(context.Background(), at+1, 100)
	require.NoError(t, err)
	assert.EqualValues(t, 1, rows)
	require.NoError(t, InvalidateOrganizationInvoicePeriods(org, []OrganizationInvoicePeriod{period}))
	summary, _, err = RegisterOrganizationInvoiceSummary(org, period, false, common.GetTimestamp())
	require.NoError(t, err)
	require.NoError(t, RunOrganizationInvoiceMonthlyBuild(context.Background(), &OrganizationInvoiceBuildItem{Summary: summary, Period: period}))
	after, err := LookupOrganizationInvoiceSummary(org, period, true)
	require.NoError(t, err)
	invoice, err = DecodeOrganizationInvoiceSummary(*after)
	require.NoError(t, err)
	assert.Zero(t, invoice.GrossTotalQuota)
	assert.Equal(t, "incomplete", invoice.ExpenseCoverage.Status)
	assert.Contains(t, invoice.ExpenseCoverage.Issues, OrganizationInvoiceExpenseIssue{Reason: "consume_history_cleared"})
	assert.Equal(t, "incomplete", invoice.Accounts[0].Financials.ReconciliationStatus)
	assert.Empty(t, invoice.Accounts[0].Financials.ClosingBalanceAmountUSD)
	// The retention boundary is durable and migration/restart cannot erase it.
	require.NoError(t, EnsureOrganizationInvoiceSummaryTables())
	require.NoError(t, EnsureOrganizationInvoiceSummaryTables())
	retained, err := organizationInvoiceClearedBefore(context.Background())
	require.NoError(t, err)
	assert.Equal(t, at+1, retained)
	// Removing the final old row can lower MAX(id); this is known cleanup,
	// not an unexplained replacement of the source database.
	_, err = DeleteOldLogBatch(context.Background(), at+86401, 100)
	require.NoError(t, err)
	// A genuinely empty, retained day remains distinguishable from cleared data.
	next, err := NewOrganizationInvoicePeriod("2026-09-03", "2026-09-03", time.Now())
	require.NoError(t, err)
	summary, _, err = RegisterOrganizationInvoiceSummary(org, next, false, common.GetTimestamp())
	require.NoError(t, err)
	require.NoError(t, RunOrganizationInvoiceMonthlyBuild(context.Background(), &OrganizationInvoiceBuildItem{Summary: summary, Period: next}))
	clean, err := LookupOrganizationInvoiceSummary(org, next, true)
	require.NoError(t, err)
	invoice, err = DecodeOrganizationInvoiceSummary(*clean)
	require.NoError(t, err)
	assert.Zero(t, invoice.GrossTotalQuota)
	assert.Equal(t, "complete", invoice.ExpenseCoverage.Status)
}

func TestOrganizationInvoiceCurrentDayPendingDeliveryConverges(t *testing.T) {
	setupOrganizationTestState(t)
	org := createOrganizationBillingTestFixture(t)
	now := time.Now().In(organizationInvoiceLocation)
	configureOrganizationInvoiceTestZeroBaseline(t, org, now.Year()*100+int(now.Month()), 10, 11)
	at := now.Unix()
	params := RecordTaskBillingLogParams{UserId: 10, OperationId: "intraday-pending", CreatedAt: at, LogType: LogTypeConsume, Quota: 75, ModelName: "ordinary"}
	payload, err := common.Marshal(params)
	require.NoError(t, err)
	require.NoError(t, DB.Create(&TaskSettlementJournal{RequestId: params.OperationId, UserId: 10, Operation: TaskSettlementOperationSettle, Applied: true, LogPayload: string(payload), CreatedAt: at}).Error)
	period, err := NewOrganizationInvoicePeriod(now.Format(time.DateOnly), now.Format(time.DateOnly), now)
	require.NoError(t, err)
	summary, _, err := RegisterOrganizationInvoiceSummary(org, period, false, at)
	require.NoError(t, err)
	require.NoError(t, RunOrganizationInvoiceMonthlyBuild(context.Background(), &OrganizationInvoiceBuildItem{Summary: summary, Period: period}))
	stored, err := LookupOrganizationInvoiceSummary(org, period, true)
	require.NoError(t, err)
	invoice, err := DecodeOrganizationInvoiceSummary(*stored)
	require.NoError(t, err)
	assert.EqualValues(t, 1, invoice.ExpenseCoverage.PendingSourceRows)
	// Recovery writes its durable log without waiting on any invoice tables.
	require.NoError(t, RecordTaskBillingLog(params))
	stored, err = LookupOrganizationInvoiceSummary(org, period, false)
	require.NoError(t, err)
	assert.Equal(t, OrganizationInvoiceSummaryStatusReady, stored.Status)
	require.NoError(t, RefreshOrganizationInvoiceChanges(t.Context(), org, now))
	stored, err = LookupOrganizationInvoiceSummary(org, period, false)
	require.NoError(t, err)
	assert.Equal(t, OrganizationInvoiceSummaryStatusInvalidated, stored.Status)
	summary, _, err = RegisterOrganizationInvoiceSummary(org, period, false, at)
	require.NoError(t, err)
	require.NoError(t, RunOrganizationInvoiceMonthlyBuild(context.Background(), &OrganizationInvoiceBuildItem{Summary: summary, Period: period}))
	// A crash after log commit can leave an unacknowledged journal. Its
	// eventual cleanup must repair coverage without another log insertion.
	require.NoError(t, DB.Where("request_id = ?", params.OperationId).Delete(&TaskSettlementJournal{}).Error)
	require.NoError(t, RefreshOrganizationInvoiceChanges(t.Context(), org, now.Add(time.Minute)))
	stored, err = LookupOrganizationInvoiceSummary(org, period, false)
	require.NoError(t, err)
	require.Equal(t, OrganizationInvoiceSummaryStatusInvalidated, stored.Status)
	summary, _, err = RegisterOrganizationInvoiceSummary(org, period, false, at)
	require.NoError(t, err)
	require.NoError(t, RunOrganizationInvoiceMonthlyBuild(context.Background(), &OrganizationInvoiceBuildItem{Summary: summary, Period: period}))
	stored, err = LookupOrganizationInvoiceSummary(org, period, true)
	require.NoError(t, err)
	invoice, err = DecodeOrganizationInvoiceSummary(*stored)
	require.NoError(t, err)
	assert.EqualValues(t, 75, invoice.GrossTotalQuota)
	assert.Zero(t, invoice.ExpenseCoverage.PendingSourceRows)
	assert.Equal(t, "complete", invoice.ExpenseCoverage.Status)
	assert.Equal(t, at, invoice.SourceAsOf)
	// A new request after this cutoff does not invalidate this cached range.
	require.NoError(t, RecordTaskBillingLog(RecordTaskBillingLogParams{UserId: 10, CreatedAt: at + 1, LogType: LogTypeConsume, Quota: 5, ModelName: "ordinary"}))
	require.NoError(t, RefreshOrganizationInvoiceChanges(t.Context(), org, now.Add(time.Minute)))
	stored, err = LookupOrganizationInvoiceSummary(org, period, false)
	require.NoError(t, err)
	assert.Equal(t, OrganizationInvoiceSummaryStatusReady, stored.Status)
	// A later source scan must also respect the earlier exact cutoff.
	_, err = prepareOrganizationInvoiceSources(t.Context(), org, period)
	require.NoError(t, err)
	stored, err = LookupOrganizationInvoiceSummary(org, period, true)
	require.NoError(t, err)
	assert.Equal(t, OrganizationInvoiceSummaryStatusReady, stored.Status)
	invoice, err = DecodeOrganizationInvoiceSummary(*stored)
	require.NoError(t, err)
	assert.EqualValues(t, 75, invoice.GrossTotalQuota)
}

func TestOrganizationInvoiceLateLowerIDRepairsSourcePartition(t *testing.T) {
	setupOrganizationTestState(t)
	org := createOrganizationBillingTestFixture(t)
	configureOrganizationInvoiceTestZeroBaseline(t, org, 202609, 10, 11)
	at := beijingInvoiceTimestamp(t, "2026-09-01 12:00:00")
	final := int64(10)
	require.NoError(t, DB.Create(&Task{TaskID: "late-lower-id", UserId: 10, CreatedAt: at, Quota: 10, Status: TaskStatusSuccess, Properties: Properties{OriginModelName: "video"}, TaskInvoiceExpense: TaskInvoiceExpense{InvoiceOriginAt: at, InvoiceExpenseQuota: &final, InvoiceExpenseApplied: true, InvoiceExpenseConfirmedAt: at, InvoiceExpenseSource: "confirmed"}}).Error)
	operation := "late-source:" + t.Name()
	low := Log{UserId: 10, CreatedAt: at, Type: LogTypeConsume, ModelName: "video", Quota: 100, Other: `{"task_id":"late-lower-id","is_task":true}`, BillingOperationId: &operation}
	high := Log{UserId: 11, CreatedAt: at, Type: LogTypeConsume, ModelName: "ordinary", Quota: 7}
	sqlDB, err := LOG_DB.DB()
	require.NoError(t, err)
	limit := sqlDB.Stats().MaxOpenConnections
	sqlDB.SetMaxOpenConns(3)
	defer sqlDB.SetMaxOpenConns(limit)
	var pending *gorm.DB
	if common.UsingLogDatabase(common.DatabaseTypeSQLite) {
		// SQLite serializes writers. Explicit IDs reproduce the identical source gap.
		low.Id, high.Id = 1000, 1001
	} else {
		pending = LOG_DB.Begin()
		require.NoError(t, pending.Error)
		defer pending.Rollback()
		require.NoError(t, pending.Create(&low).Error)
	}
	require.NoError(t, LOG_DB.Create(&high).Error)
	if pending != nil {
		require.Greater(t, high.Id, low.Id)
	}
	period, err := NewOrganizationInvoicePeriod("2026-09-01", "2026-09-01", time.Now())
	require.NoError(t, err)
	summary, _, err := RegisterOrganizationInvoiceSummary(org, period, false, common.GetTimestamp())
	require.NoError(t, err)
	require.NoError(t, RunOrganizationInvoiceMonthlyBuild(context.Background(), &OrganizationInvoiceBuildItem{Summary: summary, Period: period}))
	var stale OrganizationInvoiceSourceCursor
	require.NoError(t, DB.Where("organization_id = ? AND user_id = ?", org, 10).First(&stale).Error)
	assert.EqualValues(t, high.Id, stale.LogId)
	if pending == nil {
		require.NoError(t, LOG_DB.Create(&low).Error)
	} else {
		require.NoError(t, pending.Commit().Error)
	}
	// The billing retry deduplicates. The worker independently discovers the
	// lower ID even though the log head has not moved.
	found, err := acknowledgeExistingBillingLog(operation)
	require.NoError(t, err)
	require.True(t, found)
	require.NoError(t, RefreshOrganizationInvoiceChanges(t.Context(), org, time.Now()))
	item, err := ClaimNextOrganizationInvoiceBuild(t.Context(), 0)
	require.NoError(t, err)
	require.NotNil(t, item)
	require.Equal(t, summary.Id, item.Summary.Id)
	require.ErrorIs(t, advanceOrganizationInvoiceSourceCursor(DB, stale, int64(high.Id)+1), ErrOrganizationInvoiceBuildSuperseded)
	require.NoError(t, RunOrganizationInvoiceMonthlyBuild(context.Background(), item))
	stored, err := LookupOrganizationInvoiceSummary(org, period, true)
	require.NoError(t, err)
	invoice, err := DecodeOrganizationInvoiceSummary(*stored)
	require.NoError(t, err)
	assert.EqualValues(t, 17, invoice.GrossTotalQuota)
	assert.EqualValues(t, 1, invoice.ExpenseCoverage.TaskRows)
	assert.EqualValues(t, 100, invoice.ExpenseCoverage.TaskQuota)
	assert.EqualValues(t, 7, invoice.ExpenseCoverage.OrdinaryQuota)
	assert.Zero(t, invoice.ExpenseCoverage.UnknownRows)
	assert.Equal(t, "complete", invoice.ExpenseCoverage.Status)
	// Repeated rebuilds neither duplicate associations nor bill the reservation.
	require.NoError(t, InvalidateOrganizationInvoicePeriods(org, []OrganizationInvoicePeriod{period}))
	summary, _, err = RegisterOrganizationInvoiceSummary(org, period, false, common.GetTimestamp())
	require.NoError(t, err)
	require.NoError(t, RunOrganizationInvoiceMonthlyBuild(context.Background(), &OrganizationInvoiceBuildItem{Summary: summary, Period: period}))
	stored, err = LookupOrganizationInvoiceSummary(org, period, true)
	require.NoError(t, err)
	invoice, err = DecodeOrganizationInvoiceSummary(*stored)
	require.NoError(t, err)
	assert.EqualValues(t, 17, invoice.GrossTotalQuota)
	assert.EqualValues(t, 1, invoice.ExpenseCoverage.TaskRows)
}

func TestOrganizationInvoiceTaskReceiptChangeWithoutLog(t *testing.T) {
	setupOrganizationTestState(t)
	org := createOrganizationBillingTestFixture(t)
	at := beijingInvoiceTimestamp(t, "2026-09-01 12:00:00")
	final := int64(10)
	task := Task{UserId: 10, TaskID: "confirmation", CreatedAt: at, Status: TaskStatusSuccess, TaskInvoiceExpense: TaskInvoiceExpense{InvoiceOriginAt: at, InvoiceExpenseQuota: &final, InvoiceExpenseConfirmedAt: at, InvoiceExpenseSource: "confirmation"}}
	require.NoError(t, DB.Create(&task).Error)
	period, err := NewOrganizationInvoicePeriod("2026-09-01", "2026-09-01", time.Now())
	require.NoError(t, err)
	summary, _, err := RegisterOrganizationInvoiceSummary(org, period, false, common.GetTimestamp())
	require.NoError(t, err)
	_, err = prepareOrganizationInvoiceSources(t.Context(), org, period, summary)
	require.NoError(t, err)
	next := OrganizationInvoicePeriodSummary{OrganizationId: org, CalculationVersion: OrganizationInvoiceSummaryCalculationVersion, PeriodStart: period.StartTimestamp + billingDaySeconds, PeriodEnd: period.EndTimestamp + billingDaySeconds, Status: OrganizationInvoiceSummaryStatusReady, Payload: []byte("unchanged")}
	require.NoError(t, DB.Create(&next).Error)
	require.NoError(t, RefreshOrganizationInvoiceChanges(t.Context(), org, time.Now()))
	before, err := LookupOrganizationInvoiceSummary(org, period, false)
	require.NoError(t, err)
	assert.Equal(t, OrganizationInvoiceSummaryStatusBuilding, before.Status)
	// Applying a previously confirmed amount creates neither a new task ID
	// nor a later confirmation timestamp. It must still fence the old worker.
	require.NoError(t, DB.Model(&task).Update("invoice_expense_applied", true).Error)
	require.NoError(t, RefreshOrganizationInvoiceChanges(t.Context(), org, time.Now()))
	after, err := LookupOrganizationInvoiceSummary(org, period, false)
	require.NoError(t, err)
	assert.Equal(t, OrganizationInvoiceSummaryStatusInvalidated, after.Status)
	var following OrganizationInvoicePeriodSummary
	require.NoError(t, DB.First(&following, next.Id).Error)
	assert.Equal(t, OrganizationInvoiceSummaryStatusReady, following.Status)
	assert.Equal(t, "unchanged", string(following.Payload))
}

func TestOrganizationInvoiceFrozenBuildResumesAfterNewerSnapshot(t *testing.T) {
	setupOrganizationTestState(t)
	org := createOrganizationBillingTestFixture(t)
	configureOrganizationInvoiceTestZeroBaseline(t, org, 202609, 10, 11)
	at := beijingInvoiceTimestamp(t, "2026-09-01 12:00:00")
	require.NoError(t, LOG_DB.Create(&Log{UserId: 10, CreatedAt: at, Type: LogTypeConsume, Quota: 50, ModelName: "ordinary"}).Error)
	first, err := NewOrganizationInvoicePeriod("2026-09-01", "2026-09-01", time.Now())
	require.NoError(t, err)
	frozen, _, err := RegisterOrganizationInvoiceSummary(org, first, false, common.GetTimestamp())
	require.NoError(t, err)
	_, err = prepareOrganizationInvoiceSources(context.Background(), org, first, frozen)
	require.NoError(t, err)
	require.NoError(t, DB.First(&frozen, frozen.Id).Error)
	require.NotNil(t, frozen.LogHighWatermark)
	require.NoError(t, RecordTaskBillingLog(RecordTaskBillingLogParams{UserId: 10, CreatedAt: at + 86400, LogType: LogTypeConsume, Quota: 75, ModelName: "ordinary"}))
	second, err := NewOrganizationInvoicePeriod("2026-09-01", "2026-09-02", time.Now())
	require.NoError(t, err)
	newer, _, err := RegisterOrganizationInvoiceSummary(org, second, false, common.GetTimestamp())
	require.NoError(t, err)
	require.NoError(t, RunOrganizationInvoiceMonthlyBuild(context.Background(), &OrganizationInvoiceBuildItem{Summary: newer, Period: second}))
	require.NoError(t, RunOrganizationInvoiceMonthlyBuild(context.Background(), &OrganizationInvoiceBuildItem{Summary: frozen, Period: first}))
	stored, err := LookupOrganizationInvoiceSummary(org, first, true)
	require.NoError(t, err)
	invoice, err := DecodeOrganizationInvoiceSummary(*stored)
	require.NoError(t, err)
	assert.EqualValues(t, 50, invoice.GrossTotalQuota)
	assert.Equal(t, frozen.LogHighWatermark, stored.LogHighWatermark)
}

func TestOrganizationInvoiceLegacyRecalcReclaimsEvidence(t *testing.T) {
	organizationId, _ := organizationInvoiceShardTestFixture(t)
	period, err := NewOrganizationInvoicePeriod("2026-08-05", "2026-08-05", time.Now())
	require.NoError(t, err)
	now := common.GetTimestamp()
	oldHighWatermark := int64(1)
	old := OrganizationInvoicePeriodSummary{
		OrganizationId: organizationId,
		PeriodStart:    period.StartTimestamp, PeriodEnd: period.EndTimestamp,
		CalculationVersion: OrganizationInvoiceSummaryCalculationVersion,
		Revision:           1, Status: OrganizationInvoiceSummaryStatusBuilding,
		Stage:      OrganizationInvoiceStagePublish,
		SourceAsOf: period.StartTimestamp, EvidenceAsOf: period.StartTimestamp,
		LogHighWatermark:  &oldHighWatermark,
		RuleRecalcPayload: []byte(`{"settled_total_amount_usd":"0.000001"}`),
	}
	require.NoError(t, DB.Create(&old).Error)

	item, err := ClaimNextOrganizationInvoiceBuild(t.Context(), 0)
	require.NoError(t, err)
	require.NotNil(t, item)
	assert.Equal(t, old.Revision+1, item.Summary.Revision)
	assert.Equal(t, min(now, period.EndTimestamp), item.Summary.SourceAsOf)
	assert.Zero(t, item.Summary.EvidenceAsOf)
	assert.Nil(t, item.Summary.LogHighWatermark)
	require.ErrorIs(t, CompleteOrganizationInvoiceSummaryWithMetrics(old, &OrganizationInvoice{}, ""), ErrOrganizationInvoiceBuildSuperseded)
	var archived OrganizationInvoicePeriodSummary
	require.NoError(t, DB.First(&archived, old.Id).Error)
	assert.Equal(t, old.RuleRecalcPayload, archived.LegacyRulePublication)
	assert.Empty(t, archived.RuleRecalcPayload)

	require.NoError(t, RunOrganizationInvoiceMonthlyBuild(t.Context(), item))
	ready, err := LookupOrganizationInvoiceSummary(organizationId, period, true)
	require.NoError(t, err)
	require.NotNil(t, ready)
	invoice, err := DecodeOrganizationInvoiceSummary(*ready)
	require.NoError(t, err)
	assert.Equal(t, int64(100), invoice.GrossTotalQuota)
	assert.Empty(t, ready.RuleRecalcPayload)
	require.NoError(t, InvalidateOrganizationInvoicePeriods(organizationId, []OrganizationInvoicePeriod{period}))
	require.NoError(t, DB.First(&archived, old.Id).Error)
	assert.Equal(t, old.RuleRecalcPayload, archived.LegacyRulePublication)
	assert.NotContains(t, string(ready.Payload), "settled_amount_usd")

	const previousPayload = `{
		"generation_status":"ready",
		"gross_total_quota":40000000,
		"settled_total_amount_usd":"72",
		"accounts":[{"user_id":10,"gross_quota":40000000,"financials":{"reconciliation_status":"unavailable"}}],
		"category_rows":[{"category_key":"gpt","models":["gpt-4o"],"gross_quota":40000000,
			"factor":"0.9000","settled_amount_usd":"72","account_amounts":[{"user_id":10,"gross_quota":40000000}]}],
		"model_rows":[{"model_name":"gpt-4o","category_key":"gpt","gross_quota":40000000,
			"account_amounts":[{"user_id":10,"gross_quota":40000000}]}]
	}`
	previous, err := DecodeOrganizationInvoiceSummary(OrganizationInvoicePeriodSummary{
		Status: OrganizationInvoiceSummaryStatusReady, Payload: []byte(previousPayload),
	})
	require.NoError(t, err)
	crossMonth, err := NewOrganizationInvoicePeriod("2026-07-01", period.EndDate, time.Now())
	require.NoError(t, err)
	combined, err := CombineOrganizationInvoiceSummaries(crossMonth, []*OrganizationInvoice{previous, invoice})
	require.NoError(t, err)
	assert.Equal(t, int64(40000100), combined.GrossTotalQuota)
	assert.Equal(t, organizationInvoiceAmountString(40000100), combined.GrossTotalAmountUSD)
	var accountTotal, categoryTotal, modelTotal int64
	for _, row := range combined.Accounts {
		accountTotal += row.GrossQuota
	}
	for _, row := range combined.CategoryRows {
		categoryTotal += row.GrossQuota
	}
	for _, row := range combined.ModelRows {
		modelTotal += row.GrossQuota
	}
	assert.Equal(t, combined.GrossTotalQuota, accountTotal)
	assert.Equal(t, combined.GrossTotalQuota, categoryTotal)
	assert.Equal(t, combined.GrossTotalQuota, modelTotal)
	_, err = DecodeOrganizationInvoiceSummary(OrganizationInvoicePeriodSummary{
		Status: OrganizationInvoiceSummaryStatusReady, Payload: []byte(`{"generation_status":"ready","settled_total_amount_usd":"72"}`),
	})
	require.ErrorContains(t, err, "missing confirmed consumption quota")
}

func TestOrganizationInvoiceClaimAdoptsRequestRearmedGeneration(t *testing.T) {
	setupOrganizationTestState(t)
	require.NoError(t, EnsureOrganizationInvoiceSummaryTables())
	row := OrganizationInvoicePeriodSummary{OrganizationId: 7018, PeriodStart: 1000, PeriodEnd: 87399, SourceAsOf: 87399, CalculationVersion: OrganizationInvoiceSummaryCalculationVersion, Revision: 1, Status: OrganizationInvoiceSummaryStatusInvalidated}
	require.NoError(t, DB.Create(&row).Error)
	raced := false
	const callback = "invoice_request_rearm_race"
	require.NoError(t, DB.Callback().Update().Before("gorm:update").Register(callback, func(tx *gorm.DB) {
		if raced || tx.Statement.Table != "organization_invoice_period_summaries" {
			return
		}
		raced = true
		require.NoError(t, tx.Session(&gorm.Session{NewDB: true}).Model(&OrganizationInvoicePeriodSummary{}).Where("id = ?", row.Id).Updates(map[string]any{"status": OrganizationInvoiceSummaryStatusBuilding, "revision": 2}).Error)
	}))
	t.Cleanup(func() { DB.Callback().Update().Remove(callback) })
	item, err := ClaimNextOrganizationInvoiceBuild(context.Background(), 0)
	require.NoError(t, err)
	require.NotNil(t, item)
	assert.True(t, raced)
	assert.Equal(t, row.Id, item.Summary.Id)
	assert.Equal(t, 2, item.Summary.Revision)
	require.NoError(t, DB.Callback().Update().Remove(callback))
	require.NoError(t, DB.Model(&OrganizationInvoicePeriodSummary{}).Where("id = ?", row.Id).Updates(map[string]any{"status": OrganizationInvoiceSummaryStatusInvalidated, "revision": 3}).Error)
	raced = false
	require.NoError(t, DB.Callback().Update().Before("gorm:update").Register(callback, func(tx *gorm.DB) {
		if raced || tx.Statement.Table != "organization_invoice_period_summaries" {
			return
		}
		raced = true
		require.NoError(t, tx.Session(&gorm.Session{NewDB: true}).Model(&OrganizationInvoicePeriodSummary{}).Where("id = ?", row.Id).Updates(map[string]any{"status": OrganizationInvoiceSummaryStatusBuilding, "revision": 4}).Error)
	}))
	adopted, pending, err := RegisterOrganizationInvoiceSummary(row.OrganizationId, OrganizationInvoicePeriod{StartTimestamp: row.PeriodStart, EndTimestamp: row.PeriodEnd}, false, common.GetTimestamp())
	require.NoError(t, err)
	assert.True(t, pending)
	assert.Equal(t, 4, adopted.Revision, "the query adopts a generation already rearmed by the worker")
	require.NoError(t, DB.Callback().Update().Remove(callback))

}

func TestOrganizationInvoiceMaintenanceAndWeightedProgress(t *testing.T) {
	setupOrganizationTestState(t)
	require.NoError(t, EnsureOrganizationInvoiceSummaryTables())
	now := common.GetTimestamp()
	old := now - 8*86400
	summary := OrganizationInvoicePeriodSummary{OrganizationId: 7017, PeriodStart: 1000, PeriodEnd: 30999, SourceAsOf: 10999, CalculationVersion: OrganizationInvoiceSummaryCalculationVersion, Revision: 1, Status: OrganizationInvoiceSummaryStatusBuilding, Stage: OrganizationInvoiceStageUsage}
	require.NoError(t, DB.Create(&summary).Error)
	for _, shard := range []OrganizationInvoiceUsageShard{
		{SummaryId: summary.Id, Revision: 1, ShardStart: 1000, ShardEnd: 11000, Status: organizationInvoiceShardStatusSplit},
		{SummaryId: summary.Id, Revision: 1, ShardStart: 1000, ShardEnd: 3000, Status: organizationInvoiceShardStatusDone},
		{SummaryId: summary.Id, Revision: 1, ShardStart: 3000, ShardEnd: 6000, Status: organizationInvoiceShardStatusDone},
	} {
		require.NoError(t, DB.Create(&shard).Error)
	}
	assert.Equal(t, 50, OrganizationInvoiceBuildProgress(summary))
	require.NoError(t, DB.Create(&OrganizationInvoiceUsageShard{SummaryId: summary.Id, Revision: 1, ShardStart: 6000, ShardEnd: 11000, Status: organizationInvoiceShardStatusDone}).Error)
	assert.Equal(t, 99, OrganizationInvoiceBuildProgress(summary), "completed usage still has financials and publication remaining")
	for _, stage := range []string{OrganizationInvoiceStageFinancials, OrganizationInvoiceStagePublish} {
		summary.Stage = stage
		assert.Zero(t, OrganizationInvoiceBuildProgress(summary), "stages without measured progress must omit the percentage")
	}
	summary.Status = OrganizationInvoiceSummaryStatusReady
	assert.Equal(t, 100, OrganizationInvoiceBuildProgress(summary))
	// An old-version failure beyond retention is an orphan, not live work.
	require.NoError(t, DB.Create(&OrganizationInvoicePeriodSummary{OrganizationId: 7018, PeriodStart: 1, PeriodEnd: 2, CalculationVersion: 1, Revision: 1, Status: OrganizationInvoiceSummaryStatusFailed, FailureKind: OrganizationInvoiceFailureKindTransient, UpdatedAt: old}).Error)
	var obsoleteSummary OrganizationInvoicePeriodSummary
	require.NoError(t, DB.Where("organization_id = ?", 7018).First(&obsoleteSummary).Error)
	oldActive := OrganizationInvoicePeriodSummary{OrganizationId: 7019, PeriodStart: 1, PeriodEnd: 2, CalculationVersion: 1, Revision: 1, Status: OrganizationInvoiceSummaryStatusBuilding, UpdatedAt: now}
	require.NoError(t, DB.Create(&oldActive).Error)
	finished := OrganizationInvoicePeriodSummary{OrganizationId: 7018, PeriodStart: 3, PeriodEnd: 4, CalculationVersion: OrganizationInvoiceSummaryCalculationVersion, Revision: 1, Status: OrganizationInvoiceSummaryStatusReady, UpdatedAt: old}
	require.NoError(t, DB.Create(&finished).Error)
	for _, owner := range []OrganizationInvoicePeriodSummary{obsoleteSummary, oldActive} {
		require.NoError(t, DB.Create(&OrganizationInvoiceUsageShard{SummaryId: owner.Id, Revision: 1, ShardStart: 1, ShardEnd: 2, Status: organizationInvoiceShardStatusDone, UpdatedAt: old}).Error)
	}
	removedShards, err := CleanupOrganizationInvoiceUsageShards(now)
	require.NoError(t, err)
	assert.Positive(t, removedShards)
	var orphanShards int64
	require.NoError(t, DB.Model(&OrganizationInvoiceUsageShard{}).Where("summary_id = ?", obsoleteSummary.Id).Count(&orphanShards).Error)
	assert.Zero(t, orphanShards, "stale old-version failures do not retain orphan shards")
	var activeShards int64
	require.NoError(t, DB.Model(&OrganizationInvoiceUsageShard{}).Where("summary_id = ?", oldActive.Id).Count(&activeShards).Error)
	assert.EqualValues(t, 1, activeShards)
	rows := []OrganizationInvoiceDayCache{
		{OrganizationId: 7017, StartAt: 1, EndAt: 2, ScopeHash: "active-old-version", Version: 1, UpdatedAt: old},
		{OrganizationId: 7018, StartAt: 1, EndAt: 2, ScopeHash: "obsolete-version", Version: 1, UpdatedAt: old},
		{OrganizationId: 7018, StartAt: 1, EndAt: 2, ScopeHash: organizationInvoiceTaskAssociationScope + ":99:1", Version: 1, UpdatedAt: old},
		{OrganizationId: 7018, StartAt: 1, EndAt: 2, ScopeHash: "old-members", Version: OrganizationInvoiceSummaryCalculationVersion, UpdatedAt: old},
		{OrganizationId: 7018, StartAt: 1, EndAt: 2, ScopeHash: "current-members", Version: OrganizationInvoiceSummaryCalculationVersion, UpdatedAt: old + 1},
		{OrganizationId: 7018, StartAt: 1, EndAt: 2, ScopeHash: organizationInvoiceDiscountCacheScope + "old-members", Version: OrganizationInvoiceSummaryCalculationVersion, UpdatedAt: old},
		{OrganizationId: 7018, StartAt: 1, EndAt: 2, ScopeHash: organizationInvoiceDiscountCacheScope + "current-members", Version: OrganizationInvoiceSummaryCalculationVersion, UpdatedAt: now},
		{OrganizationId: 7019, StartAt: 1, EndAt: 2, ScopeHash: organizationInvoiceDiscountCheckpointScope + "active:0000000000", Version: OrganizationInvoiceSummaryCalculationVersion, UpdatedAt: old, SourceStartId: oldActive.Id},
		{OrganizationId: 7018, StartAt: 1, EndAt: 2, ScopeHash: organizationInvoiceDiscountCheckpointScope + "finished:0000000000", Version: OrganizationInvoiceSummaryCalculationVersion, UpdatedAt: old + 2, SourceStartId: finished.Id},
	}
	require.NoError(t, DB.Create(&rows).Error)
	deleted, err := CleanupOrganizationInvoiceDayCaches(now)
	require.NoError(t, err)
	assert.EqualValues(t, 4, deleted)
	var remaining []OrganizationInvoiceDayCache
	require.NoError(t, DB.Where("organization_id IN ?", []int{7017, 7018}).Order("id").Find(&remaining).Error)
	require.Len(t, remaining, 4)
	assert.Equal(t, "active-old-version", remaining[0].ScopeHash)
	assert.Equal(t, organizationInvoiceTaskAssociationScope+":99:1", remaining[1].ScopeHash)
	assert.Equal(t, "current-members", remaining[2].ScopeHash)
	assert.Equal(t, organizationInvoiceDiscountCacheScope+"current-members", remaining[3].ScopeHash)
	var activeDiscountProgress int64
	require.NoError(t, DB.Model(&OrganizationInvoiceDayCache{}).Where("organization_id = ? AND scope_hash LIKE ?", 7019, organizationInvoiceDiscountCheckpointScope+"%").Count(&activeDiscountProgress).Error)
	assert.EqualValues(t, 1, activeDiscountProgress)
}

// A timed-out wallet day must split within the worker quantum, retain completed
// children, and yield rather than publish an invoice with missing fund flows.
func TestOrganizationInvoiceWalletBudgetResumesSplitWithoutPublishingPartialFunds(t *testing.T) {
	setupOrganizationTestState(t)
	org := createOrganizationBillingTestFixture(t)
	configureOrganizationInvoiceTestZeroBaseline(t, org, 202608, 10, 11)
	t.Setenv("ORGANIZATION_INVOICE_READ_BATCH_SIZE", "1")
	period, err := NewOrganizationInvoicePeriod("2026-08-01", "2026-08-01", time.Now())
	require.NoError(t, err)
	start, end := period.StartTimestamp, period.EndTimestamp+1
	middle := start + (end-start)/2
	logs := []Log{
		{UserId: 10, CreatedAt: start + 1, Type: LogTypeConsume, Quota: 100, Other: `{"billing_source":"wallet"}`},
		{UserId: 10, CreatedAt: middle + 1, Type: LogTypeRefund, Quota: -20, Other: `{"billing_source":"wallet"}`},
		{UserId: 11, CreatedAt: middle + 2, Type: LogTypeConsume, Quota: 900, Other: `{"billing_source":"subscription"}`},
	}
	require.NoError(t, LOG_DB.Create(&logs).Error)
	source := &organizationInvoiceSource{scopeHash: "wallet-budget-resume", evidenceAt: common.GetTimestamp(), logId: int64(logs[len(logs)-1].Id)}
	ctx := context.WithValue(context.Background(), organizationInvoiceSourceContextKey{}, source)
	ctx = WithOrganizationStatsUnitBudget(ctx, time.Second)
	firstAttempt, savedHalf, bounded := true, false, false
	const readCallback = "invoice_wallet_timeout_and_yield"
	const cacheCallback = "invoice_wallet_saved_half"
	require.NoError(t, DB.Callback().Create().After("gorm:create").Register(cacheCallback, func(tx *gorm.DB) {
		row, ok := tx.Statement.Dest.(*OrganizationInvoiceDayCache)
		if ok && row.StartAt == start && row.EndAt == middle && len(row.Wallet) > 0 {
			savedHalf = true
		}
	}))
	t.Cleanup(func() { DB.Callback().Create().Remove(cacheCallback) })
	require.NoError(t, LOG_DB.Callback().Row().Before("gorm:row").Register(readCallback, func(tx *gorm.DB) {
		if tx.Statement.Table != "logs" {
			return
		}
		if firstAttempt {
			firstAttempt = false
			deadline, ok := tx.Statement.Context.Deadline()
			bounded = ok && time.Until(deadline) <= time.Second
			tx.AddError(context.DeadlineExceeded)
		} else if savedHalf {
			tx.AddError(ErrOrganizationStatsYield)
		}
	}))
	t.Cleanup(func() { LOG_DB.Callback().Row().Remove(readCallback) })
	invoice, err := GetOrganizationInvoiceWithAggregates(ctx, org, period, nil, nil)
	assert.True(t, bounded, "wallet reads must use the worker's persistable-unit budget")
	require.ErrorIs(t, err, ErrOrganizationStatsYield)
	assert.Nil(t, invoice, "a resumable interruption must not become a ready invoice with unavailable financials")
	require.True(t, savedHalf)
	var parent OrganizationInvoiceDayCache
	require.NoError(t, DB.Where("organization_id = ? AND start_at = ? AND end_at = ? AND scope_hash = ?", org, start, end, source.scopeHash).First(&parent).Error)
	assert.Equal(t, organizationInvoiceShardStatusSplit, parent.WalletSourceHash)
	assert.Empty(t, parent.Wallet)
	require.NoError(t, LOG_DB.Callback().Row().Remove(readCallback))
	metrics := &OrganizationInvoiceCoverageMetrics{}
	invoice, err = GetOrganizationInvoiceWithAggregates(ctx, org, period, nil, metrics)
	require.NoError(t, err)
	require.NotNil(t, invoice)
	assert.Empty(t, invoice.WalletWarning)
	assert.EqualValues(t, 1, metrics.WalletDayCacheHits, "the completed half must survive continuation")
	require.Len(t, invoice.Accounts, 2)
	balances := make(map[int]int64)
	for _, account := range invoice.Accounts {
		balances[account.UserId] = account.Financials.NetDeltaQuota
	}
	assert.Equal(t, map[int]int64{10: -80, 11: 0}, balances, "count wallet charges and refunds once, excluding subscription consumption")

	reuseCtx, progress := WithOrganizationStatsProgress(ctx)
	reuseMetrics := &OrganizationInvoiceCoverageMetrics{}
	repeated, err := GetOrganizationInvoiceWithAggregates(reuseCtx, org, period, nil, reuseMetrics)
	require.NoError(t, err)
	require.NotNil(t, repeated)
	assert.Equal(t, invoice.Accounts, repeated.Accounts)
	assert.EqualValues(t, 1, reuseMetrics.WalletDayCacheHits, "a finished day should not reopen both halves")
	assert.Zero(t, progress.Units(), "re-saving identical split parents must not defeat zero-progress backoff")

	nextDay, err := NewOrganizationInvoicePeriod("2026-08-02", "2026-08-02", time.Now())
	require.NoError(t, err)
	short, cancelShort := context.WithTimeout(WithOrganizationStatsUnitBudget(ctx, 10*time.Second), time.Second)
	defer cancelShort()
	invoice, err = GetOrganizationInvoiceWithAggregates(short, org, nextDay, nil, nil)
	require.ErrorIs(t, err, ErrOrganizationStatsYield)
	assert.Nil(t, invoice, "do not start a wallet unit when the pass cannot finish and save it")

	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	_, err = GetOrganizationInvoiceWithAggregates(cancelled, org, period, nil, nil)
	require.ErrorIs(t, err, context.Canceled)
}

func TestOrganizationInvoiceOpeningYieldRemainsResumable(t *testing.T) {
	setupOrganizationTestState(t)
	org := createOrganizationBillingTestFixture(t)
	period, err := NewOrganizationInvoicePeriod("2026-08-01", "2026-08-01", time.Now())
	require.NoError(t, err)
	require.NoError(t, LOG_DB.Create(&Log{UserId: 10, CreatedAt: period.StartTimestamp - 1, Type: LogTypeRefund, Quota: -20, BillingSource: "wallet"}).Error)
	summary, _, err := RegisterOrganizationInvoiceSummary(org, period, false, common.GetTimestamp())
	require.NoError(t, err)
	const callback = "invoice_opening_wallet_yield"
	require.NoError(t, LOG_DB.Callback().Row().Before("gorm:row").Register(callback, func(tx *gorm.DB) {
		if wallet, _ := tx.Statement.Context.Value(organizationInvoiceWalletOnlyKey{}).(bool); wallet && tx.Statement.Table == "logs" {
			tx.AddError(ErrOrganizationStatsYield)
		}
	}))
	t.Cleanup(func() { LOG_DB.Callback().Row().Remove(callback) })
	ctx := WithOrganizationStatsUnitBudget(context.Background(), time.Second)
	err = RunOrganizationInvoiceMonthlyBuild(ctx, &OrganizationInvoiceBuildItem{Summary: summary, Period: period})
	require.ErrorIs(t, err, ErrOrganizationStatsYield)
	stored, err := LookupOrganizationInvoiceSummary(org, period, true)
	require.NoError(t, err)
	require.NotNil(t, stored)
	assert.Equal(t, OrganizationInvoiceSummaryStatusBuilding, stored.Status)
	assert.Empty(t, stored.Payload, "an interrupted opening must not publish an invoice missing its wallet baseline")
	require.NoError(t, LOG_DB.Callback().Row().Remove(callback))
	require.NoError(t, RunOrganizationInvoiceMonthlyBuild(ctx, &OrganizationInvoiceBuildItem{Summary: *stored, Period: period}))
	stored, err = LookupOrganizationInvoiceSummary(org, period, true)
	require.NoError(t, err)
	invoice, err := DecodeOrganizationInvoiceSummary(*stored)
	require.NoError(t, err)
	assert.Empty(t, invoice.WalletWarning)
	for _, account := range invoice.Accounts {
		if account.UserId == 10 {
			assert.Equal(t, organizationInvoiceAmountString(20), account.Financials.OpeningBalanceAmountUSD)
		}
	}
}

func TestOrganizationInvoiceRecalculationPreservesCachesAndDeduplicates(t *testing.T) {
	org, period := organizationInvoiceShardTestFixture(t)
	ctx := context.Background()
	summary, _, err := RegisterOrganizationInvoiceSummary(org, period, false, common.GetTimestamp())
	require.NoError(t, err)
	payload, err := common.Marshal(OrganizationInvoice{Period: period, Revision: 1, GrossTotalQuota: 226, GenerationStatus: OrganizationInvoiceGenerationStatusReady})
	require.NoError(t, err)
	require.NoError(t, DB.Model(&summary).Updates(map[string]any{"status": OrganizationInvoiceSummaryStatusReady, "payload": payload}).Error)
	cache := OrganizationInvoiceDayCache{OrganizationId: org, StartAt: period.StartTimestamp, EndAt: period.StartTimestamp + 86400, ScopeHash: "retained-source", Version: OrganizationInvoiceSummaryCalculationVersion, Usage: []byte("usage-evidence"), Wallet: []byte("wallet-evidence"), Coverage: []byte("coverage-evidence")}
	require.NoError(t, DB.Create(&cache).Error)
	periods := []OrganizationInvoicePeriod{period}
	token, err := OrganizationInvoiceRecalculationToken(org, periods)
	require.NoError(t, err)
	t.Setenv("ORGANIZATION_INVOICE_PAUSED", "true")
	require.ErrorIs(t, RecalculateOrganizationInvoicePeriods(ctx, org, periods, token), ErrOrganizationInvoicePaused)
	t.Setenv("ORGANIZATION_INVOICE_PAUSED", "false")
	// A token from another scope must never authorize this generation.
	require.ErrorIs(t, RecalculateOrganizationInvoicePeriods(ctx, org+1, periods, token), ErrOrganizationInvoiceBuildSuperseded)
	pool, err := DB.DB()
	require.NoError(t, err)
	previousMax := pool.Stats().MaxOpenConnections
	pool.SetMaxOpenConns(4)
	if common.UsingMainDatabase(common.DatabaseTypeSQLite) {
		pool.SetMaxOpenConns(1)
	}
	t.Cleanup(func() { pool.SetMaxOpenConns(previousMax) })
	start := make(chan struct{})
	failures := make(chan error, 3)
	var submissions sync.WaitGroup
	for range 3 {
		submissions.Go(func() {
			<-start
			failures <- RecalculateOrganizationInvoicePeriods(ctx, org, periods, token)
		})
	}
	close(start)
	submissions.Wait()
	close(failures)
	accepted := 0
	for err := range failures {
		if err == nil {
			accepted++
		} else {
			require.ErrorIs(t, err, ErrOrganizationInvoiceBuildSuperseded)
		}
	}
	require.Equal(t, 1, accepted)
	for range 3 {
		require.ErrorIs(t, RecalculateOrganizationInvoicePeriods(ctx, org, periods, token), ErrOrganizationInvoiceBuildSuperseded)
	}
	building, err := LookupOrganizationInvoiceSummary(org, period, true)
	require.NoError(t, err)
	require.Equal(t, 2, building.Revision)
	assert.Equal(t, OrganizationInvoiceSummaryStatusBuilding, building.Status)
	assert.Equal(t, payload, building.Payload)
	buildingToken, err := OrganizationInvoiceRecalculationToken(org, periods)
	require.NoError(t, err)
	require.NoError(t, RecalculateOrganizationInvoicePeriods(ctx, org, periods, buildingToken))
	// A retried POST remains a no-op even after its replacement publishes.
	require.NoError(t, DB.Model(building).Update("status", OrganizationInvoiceSummaryStatusReady).Error)
	require.ErrorIs(t, RecalculateOrganizationInvoicePeriods(ctx, org, periods, token), ErrOrganizationInvoiceBuildSuperseded)
	require.ErrorIs(t, RecalculateOrganizationInvoicePeriods(ctx, org, periods, buildingToken), ErrOrganizationInvoiceBuildSuperseded)
	ready, err := LookupOrganizationInvoiceSummary(org, period, true)
	require.NoError(t, err)
	assert.Equal(t, 2, ready.Revision)
	assert.Equal(t, OrganizationInvoiceSummaryStatusReady, ready.Status)
	var retained OrganizationInvoiceDayCache
	require.NoError(t, DB.First(&retained, cache.Id).Error)
	assert.Equal(t, cache.Usage, retained.Usage)
	assert.Equal(t, cache.Wallet, retained.Wallet)
	assert.Equal(t, cache.Coverage, retained.Coverage)
	var logs int64
	require.NoError(t, LOG_DB.Model(&Log{}).Count(&logs).Error)
	assert.EqualValues(t, 11, logs)
}

func TestOrganizationInvoiceFundingBatchAndClassifications(t *testing.T) {
	org, period := organizationInvoiceShardTestFixture(t)
	scopes, err := getOrganizationInvoiceAccountScopes(org, period)
	require.NoError(t, err)
	at := period.StartTimestamp + 86400 + 1
	topup := TopUp{UserId: 10, CompleteTime: at, CreditedQuota: 500, Money: 1, TradeNo: "funding-batch", PaymentProvider: PaymentProviderStripe, Status: common.TopUpStatusSuccess}
	require.NoError(t, DB.Create(&topup).Error)
	require.NoError(t, DB.Create(&UserQuotaAdjustment{UserId: 10, DeltaQuota: 20, CreatedAt: at}).Error)
	require.NoError(t, DB.Create(&Checkin{UserId: 10, CheckinDate: "2026-08-02", QuotaAwarded: 7, CreatedAt: at}).Error)
	require.NoError(t, DB.Create(&UserQuotaAdjustmentLegacyFact{SourceLogId: 900099, UserId: 10, OperatorUserId: 1, DeltaQuota: -3, CreatedAt: at, VerifiedBy: 1, VerifiedAt: at}).Error)
	require.NoError(t, DB.Create(&Redemption{Key: fmt.Sprintf("%032x", 4142), Status: common.RedemptionCodeStatusUsed, Quota: 11, RedeemedTime: at, UsedUserId: 10}).Error)
	require.NoError(t, DB.Create(&SubscriptionOrder{UserId: 10, TradeNo: "funding-batch-subscription", Money: 0.01, ChargedQuota: 17, CompleteTime: at, Status: common.TopUpStatusSuccess, PaymentProvider: PaymentProviderBalance, ProviderPayload: "charged_quota=17"}).Error)
	days := organizationInvoiceDaySlices(period)[:7]
	batch, err := withOrganizationInvoiceFundingBatch(context.Background(), scopes, days)
	require.NoError(t, err)
	for _, day := range days {
		want, err := organizationInvoiceWalletSourceHash(context.Background(), scopes, day)
		require.NoError(t, err)
		got, err := organizationInvoiceWalletSourceHash(batch, scopes, day)
		require.NoError(t, err)
		assert.Equal(t, want, got, "day %d", day.start)
		part := period
		part.StartTimestamp, part.EndTimestamp = day.start, day.endExclusive-1
		part.StartDate = time.Unix(day.start, 0).In(organizationInvoiceLocation).Format("2006-01-02")
		part.EndDate = part.StartDate
		wantFinancials, err := getOrganizationInvoiceAccountFinancialsUncached(context.Background(), org, scopes, part, nil)
		require.NoError(t, err)
		gotFinancials, err := getOrganizationInvoiceAccountFinancialsUncached(batch, org, scopes, part, nil)
		require.NoError(t, err)
		assert.Equal(t, wantFinancials, gotFinancials)
	}
	proofCtx := context.WithValue(context.Background(), organizationInvoiceFundingProofKey{}, make(organizationInvoiceFundingProofs))
	_, err = withOrganizationInvoiceFundingBatch(proofCtx, scopes, days)
	require.NoError(t, err)
	before, err := organizationInvoiceWalletSourceHash(batch, scopes, days[1])
	require.NoError(t, err)
	require.NoError(t, DB.Model(&TopUp{}).Where("id = ?", topup.Id).Update("credited_quota", 600).Error)
	evidence, err := encodeOrganizationInvoiceFundingEvidence(proofCtx)
	require.NoError(t, err)
	_, err = verifyOrganizationInvoiceFundingEvidence(DB, evidence)
	require.ErrorIs(t, err, ErrOrganizationInvoiceBuildSuperseded)
	fresh, err := withOrganizationInvoiceFundingBatch(context.Background(), scopes, days)
	require.NoError(t, err)
	after, err := organizationInvoiceWalletSourceHash(fresh, scopes, days[1])
	require.NoError(t, err)
	assert.NotEqual(t, before, after, "in-place edits invalidate the next pass")
	require.NoError(t, DB.Delete(&topup).Error)
	fresh, err = withOrganizationInvoiceFundingBatch(context.Background(), scopes, days)
	require.NoError(t, err)
	deleted, err := organizationInvoiceWalletSourceHash(fresh, scopes, days[1])
	require.NoError(t, err)
	assert.NotEqual(t, after, deleted, "deletions invalidate the next pass")
	t.Run("rebuilds_cached_wallet_when_a_used_code_was_soft_deleted", func(t *testing.T) {
		day := days[0]
		ctx, err := prepareOrganizationInvoiceSources(t.Context(), org, period)
		require.NoError(t, err)
		before, err := organizationInvoiceWalletRange(ctx, org, scopes, day, nil)
		require.NoError(t, err)
		// Before the upgrade, a cleaned-up code had the same cache hash and
		// wallet contribution as an absent code.
		code := Redemption{Key: fmt.Sprintf("%032x", 4149), Status: common.RedemptionCodeStatusUsed, Quota: 37, RedeemedTime: day.start + 1, UsedUserId: 10}
		require.NoError(t, DB.Create(&code).Error)
		require.NoError(t, DB.Delete(&code).Error)
		ctx, err = prepareOrganizationInvoiceSources(t.Context(), org, period)
		require.NoError(t, err)
		metrics := &OrganizationInvoiceCoverageMetrics{}
		rebuilt, err := organizationInvoiceWalletRange(ctx, org, scopes, day, metrics)
		require.NoError(t, err)
		assert.EqualValues(t, before[10].OtherInflow+37, rebuilt[10].OtherInflow)
		assert.Zero(t, metrics.WalletDayCacheHits)
		reused, err := organizationInvoiceWalletRange(ctx, org, scopes, day, metrics)
		require.NoError(t, err)
		assert.Equal(t, rebuilt, reused)
		assert.EqualValues(t, 1, metrics.WalletDayCacheHits)
	})

	ctx, err := prepareOrganizationInvoiceSources(context.Background(), org, period)
	require.NoError(t, err)
	first, err := getOrganizationInvoiceAccountFinancialsUncached(ctx, org, scopes, period, nil)
	require.NoError(t, err)
	if !common.UsingMainDatabase(common.DatabaseTypeSQLite) {
		pool, err := DB.DB()
		require.NoError(t, err)
		maxConnections := pool.Stats().MaxOpenConnections
		pool.SetMaxOpenConns(2)
		t.Run("one_repeatable_read_view", func(t *testing.T) {
			const callback = "change_funding_between_hash_and_amount"
			changed := false
			require.NoError(t, DB.Callback().Query().After("gorm:query").Register(callback, func(tx *gorm.DB) {
				if tx.Statement.Table == "top_ups" && !changed {
					changed = true
					require.NoError(t, DB.Model(&Checkin{}).Where("user_id = ?", 10).Update("quota_awarded", 9).Error)
				}
			}))
			captured, err := withOrganizationInvoiceFundingBatch(context.Background(), scopes, days)
			require.NoError(t, DB.Callback().Query().Remove(callback))
			require.NoError(t, err)
			require.True(t, changed)
			facts := captured.Value(organizationInvoiceFundingSnapshotKey{}).(*organizationInvoiceFundingSnapshot)
			require.Len(t, facts.checkins, 1)
			assert.Equal(t, 7, facts.checkins[0].QuotaAwarded, "typed amounts and earlier hash share the original view")
			fresh, err := withOrganizationInvoiceFundingBatch(context.Background(), scopes, days)
			require.NoError(t, err)
			latest := fresh.Value(organizationInvoiceFundingSnapshotKey{}).(*organizationInvoiceFundingSnapshot)
			require.Len(t, latest.checkins, 1)
			assert.Equal(t, 9, latest.checkins[0].QuotaAwarded)
		})
		pool.SetMaxOpenConns(maxConnections)
	}
	first, err = getOrganizationInvoiceAccountFinancialsUncached(ctx, org, scopes, period, nil)
	require.NoError(t, err)
	const hook = "reject_repeated_wallet_json"
	require.NoError(t, LOG_DB.Callback().Query().Before("gorm:query").Register(hook, func(tx *gorm.DB) {
		if tx.Statement.Table == "logs" {
			tx.AddError(fmt.Errorf("unexpected source replay"))
		}
	}))
	defer func() { require.NoError(t, LOG_DB.Callback().Query().Remove(hook)) }()
	second, err := getOrganizationInvoiceAccountFinancialsUncached(ctx, org, scopes, period, nil)
	require.NoError(t, err)
	assert.Equal(t, first, second, "same source proof reuses normalized wallet facts")
}

func TestOrganizationInvoiceEarlierRangePreservesSuffix(t *testing.T) {
	org, period := organizationInvoiceShardTestFixture(t)
	t.Setenv("ORGANIZATION_INVOICE_READ_BATCH_SIZE", "2")
	late := period
	late.StartTimestamp += 15 * 86400
	late.StartDate = "2026-08-16"
	// One entire physical page has no in-range rows. A late, higher-ID
	// refund belongs to the earlier period and must still be found once.
	require.NoError(t, LOG_DB.Create(&[]Log{
		{Id: 100, UserId: 10, CreatedAt: late.StartTimestamp, Type: LogTypeConsume},
		{Id: 101, UserId: 10, CreatedAt: late.StartTimestamp + 1, Type: LogTypeConsume},
		{Id: 102, UserId: 10, CreatedAt: late.StartTimestamp - 1, Type: LogTypeRefund, Other: `{"task_id":"prefix-refund"}`},
		{Id: 103, UserId: 10, CreatedAt: late.StartTimestamp - 1, Type: LogTypeConsume, TokenName: "Model test", Content: "Model test", Other: `{"is_task":true}`},
	}).Error)
	// Include task evidence on each side of the new boundary.
	require.NoError(t, LOG_DB.Model(&Log{}).Where("id IN ?", []int{1, 2}).Update("other", `{"is_task":true}`).Error)
	_, err := prepareOrganizationInvoiceSources(context.Background(), org, late)
	require.NoError(t, err)
	var before []OrganizationInvoiceDayCache
	require.NoError(t, DB.Where("organization_id = ? AND scope_hash LIKE ?", org, organizationInvoiceTaskAssociationScope+":%").Find(&before).Error)
	require.NotEmpty(t, before)
	ctx, err := prepareOrganizationInvoiceSources(context.Background(), org, period)
	require.NoError(t, err)
	for _, old := range before {
		var current OrganizationInvoiceDayCache
		require.NoError(t, DB.First(&current, old.Id).Error)
		assert.Equal(t, old.TaskEvidence, current.TaskEvidence)
	}
	var ids []int
	require.NoError(t, forEachOrganizationInvoiceTaskAssociation(ctx, org, []int{10}, organizationInvoiceTimeSlice{period.StartTimestamp, period.EndTimestamp + 1}, func(rows []organizationInvoiceExpenseLog) error {
		for _, row := range rows {
			ids = append(ids, row.Id)
		}
		return nil
	}))
	assert.ElementsMatch(t, []int{1, 2, 102}, ids, "prefix and suffix are disjoint and complete without diagnostics")
}

func TestOrganizationInvoiceTargetRetryAndMigrationGuard(t *testing.T) {
	org, period := organizationInvoiceShardTestFixture(t)
	period.EndTimestamp = period.StartTimestamp + billingDaySeconds - 1
	period.EndDate = period.StartDate
	summary, _, err := RegisterOrganizationInvoiceSummary(org, period, false, common.GetTimestamp())
	require.NoError(t, err)
	for attempt := range 8 {
		ctx, _ := WithOrganizationStatsProgress(context.Background())
		RecordOrganizationStatsYield(ctx, context.DeadlineExceeded)
		require.NoError(t, RecordOrganizationStatsAttempt(ctx, "invoice", summary.Id, summary.Revision, false, true))
		var row OrganizationInvoicePeriodSummary
		require.NoError(t, DB.First(&row, summary.Id).Error)
		assert.Equal(t, attempt+1, row.StatsNoProgress)
		assert.Equal(t, attempt == 7, row.StatsRetryBlocked)
	}
	pending, err := HasOrganizationInvoiceBuildWork(context.Background())
	require.NoError(t, err)
	assert.False(t, pending)
	stopped, needsBuild, err := RegisterOrganizationInvoiceSummary(org, period, false, common.GetTimestamp()+120)
	require.NoError(t, err)
	assert.False(t, needsBuild)
	assert.Equal(t, OrganizationInvoiceSummaryStatusFailed, stopped.Status, "polling cannot bypass a blocked target")
	token, err := OrganizationInvoiceRecalculationToken(org, []OrganizationInvoicePeriod{period})
	require.NoError(t, err)
	require.NoError(t, RecalculateOrganizationInvoicePeriods(context.Background(), org, []OrganizationInvoicePeriod{period}, token))
	pending, err = HasOrganizationInvoiceBuildWork(context.Background())
	require.NoError(t, err)
	assert.True(t, pending, "new generation resumes without inheriting old penalties")
	ctx, _ := WithOrganizationStatsProgress(context.Background())
	recordOrganizationStatsProgress(ctx)
	require.NoError(t, RecordOrganizationStatsAttempt(ctx, "invoice", summary.Id, summary.Revision+1, false, true))
	var current OrganizationInvoicePeriodSummary
	require.NoError(t, DB.First(&current, summary.Id).Error)
	assert.Zero(t, current.StatsNoProgress)
	assert.False(t, current.StatsRetryBlocked)
	require.NoError(t, guardOrganizationLogMigration(LOG_DB, common.LogDatabaseType()))
	require.NoError(t, LOG_DB.Migrator().DropIndex(&Log{}, "idx_created_at_id"))
	defer func() { require.NoError(t, LOG_DB.Migrator().CreateIndex(&Log{}, "idx_created_at_id")) }()
	require.ErrorContains(t, guardOrganizationLogMigration(LOG_DB, common.LogDatabaseType()), "before AutoMigrate")
	assert.False(t, LOG_DB.Migrator().HasIndex(&Log{}, "idx_created_at_id"), "preflight must remain read-only")
}

func TestOrganizationInvoiceDailyOpeningRequiresPublishedPreviousDay(t *testing.T) {
	org, period := organizationInvoiceShardTestFixture(t)
	configureOrganizationInvoiceTestZeroBaseline(t, org, 202608, 10)
	period.StartTimestamp += 10 * billingDaySeconds
	period.StartDate = "2026-08-11"
	scopes, err := getOrganizationInvoiceAccountScopes(org, period)
	require.NoError(t, err)
	_, known, err := organizationInvoiceDailyOpening(t.Context(), org, scopes, period)
	require.NoError(t, err)
	assert.False(t, known[10], "missing prior day cannot trigger a prefix replay")
	prior := OrganizationInvoicePeriodSummary{OrganizationId: org, PeriodStart: period.StartTimestamp - billingDaySeconds, PeriodEnd: period.StartTimestamp - 1, CalculationVersion: OrganizationInvoiceSummaryCalculationVersion, Status: OrganizationInvoiceSummaryStatusReady, Finalized: true}
	prior.Revision = 1
	prior.WalletBuildVersion = OrganizationInvoiceWalletBuildVersion
	prior.WalletPayload, prior.Payload, err = splitOrganizationInvoiceDay(prior, &OrganizationInvoice{Period: OrganizationInvoicePeriod{StartTimestamp: prior.PeriodStart, EndTimestamp: prior.PeriodEnd}, GenerationStatus: "ready", SourceAsOf: prior.PeriodEnd, CategoryRows: []OrganizationInvoiceCategoryRow{}, ModelRows: []OrganizationInvoiceModelRow{}, Accounts: []OrganizationInvoiceAccount{{UserId: 10, Financials: OrganizationInvoiceAccountFinancials{SourceFactsComplete: true, ReconciliationStatus: "derived", ClosingBalanceAmountUSD: "0.00182", Flow: &organizationInvoiceWalletFlow{Complete: true}, walletBalances: &organizationInvoiceWalletBalances{Closing: 910}}}}})
	require.NoError(t, err)
	require.NoError(t, DB.Create(&prior).Error)
	opening, known, err := organizationInvoiceDailyOpening(t.Context(), org, scopes, period)
	require.NoError(t, err)
	assert.True(t, known[10])
	assert.EqualValues(t, 910, opening[10])
	assert.False(t, known[11])
	period.EndTimestamp = period.StartTimestamp + billingDaySeconds - 1
	period.EndDate = period.StartDate
	next, _, err := RegisterOrganizationInvoiceSummary(org, period, false, common.GetTimestamp())
	require.NoError(t, err)
	next.WalletDependencyPending = true
	inv := &OrganizationInvoice{Period: period, CoveragePeriod: period, SourceAsOf: period.EndTimestamp, Revision: next.Revision, GenerationStatus: "ready", ExpenseCoverage: OrganizationInvoiceExpenseCoverage{Status: "complete"}, Accounts: []OrganizationInvoiceAccount{{UserId: 10, Financials: OrganizationInvoiceAccountFinancials{NetDeltaQuota: -7, SourceFactsComplete: true, ReconciliationStatus: "incomplete", Flow: &organizationInvoiceWalletFlow{Complete: true, Consume: 7}, walletBalances: &organizationInvoiceWalletBalances{}}}}, CategoryRows: []OrganizationInvoiceCategoryRow{}, ModelRows: []OrganizationInvoiceModelRow{}}
	require.NoError(t, CompleteOrganizationInvoiceSummaryWithMetrics(next, inv, ""))
	require.NoError(t, refreshOrganizationInvoiceWalletDependents(DB, prior))
	item, err := ClaimNextOrganizationInvoiceBuild(t.Context(), 0)
	require.NoError(t, err)
	require.NotNil(t, item)
	require.NoError(t, RunOrganizationInvoiceMonthlyBuild(t.Context(), item))
	stored, err := LookupOrganizationInvoiceSummary(org, period, true)
	require.NoError(t, err)
	require.NotNil(t, stored)
	published, err := PublishedOrganizationInvoiceDay(*stored, InvoiceFull)
	require.NoError(t, err)
	require.NotNil(t, published)
	require.Len(t, published.Accounts, 1)
	assert.Equal(t, organizationInvoiceAmountString(903), published.Accounts[0].Financials.ClosingBalanceAmountUSD)
	assert.Zero(t, published.GrossTotalQuota, "wallet movement must not be added to consumption")
}

func TestOrganizationInvoiceSplitPublicationUpgrade(t *testing.T) {
	org, month := organizationInvoiceShardTestFixture(t)
	days, err := OrganizationInvoiceDays(month)
	require.NoError(t, err)
	day := days[0]
	cell := []OrganizationInvoiceAccountAmount{{UserId: 10, GrossQuota: 123}, {UserId: 11, GrossQuota: 0}}
	old := OrganizationInvoice{GenerationStatus: "ready", Period: day, SourceAsOf: day.EndTimestamp, Revision: 7, GrossTotalQuota: 123,
		Accounts:     []OrganizationInvoiceAccount{{UserId: 10, GrossQuota: 123}, {UserId: 11}},
		CategoryRows: []OrganizationInvoiceCategoryRow{{CategoryKey: "gpt", Models: []string{"gpt-4o"}, GrossQuota: 123, AccountAmounts: cell}},
		ModelRows:    []OrganizationInvoiceModelRow{{CategoryKey: "gpt", ModelName: "gpt-4o", GrossQuota: 123, AccountAmounts: cell}},
		Discounts:    &OrganizationInvoiceDiscounts{Status: "complete", RawRows: 1, Rows: []OrganizationInvoiceDiscountRow{{UserID: 10, Model: "gpt-4o", Base: 127, Charged: 123, Records: 1}}}}
	raw, err := common.Marshal(old)
	require.NoError(t, err)
	row := OrganizationInvoicePeriodSummary{OrganizationId: org, PeriodStart: day.StartTimestamp, PeriodEnd: day.EndTimestamp, Revision: 7,
		Status: OrganizationInvoiceSummaryStatusReady, CalculationVersion: OrganizationInvoiceSummaryCalculationVersion, Finalized: true, SourceAsOf: day.EndTimestamp, WalletBuildVersion: 1, Payload: raw}
	require.NoError(t, DB.Create(&row).Error)
	for _, expected := range []int{1, 0} {
		count, err := MigrateOrganizationInvoiceDays(t.Context())
		require.NoError(t, err)
		assert.Equal(t, expected, count)
	}
	var version string
	for _, view := range []OrganizationInvoiceView{InvoiceOverview, InvoiceFull} {
		rows, token, err := ReadOrganizationInvoiceDays(t.Context(), org, month, days, view)
		require.NoError(t, err)
		require.Len(t, rows, 1)
		current := rows[0]
		assert.Equal(t, row.Id, current.Id)
		assert.Equal(t, row.Revision, current.Revision)
		got, err := PublishedOrganizationInvoiceDay(current, view)
		require.NoError(t, err)
		require.NotNil(t, got)
		assert.Equal(t, old.GrossTotalQuota, got.GrossTotalQuota)
		if view == InvoiceOverview {
			version = token
			assert.True(t, got.OverviewOnly)
			assert.Empty(t, got.ModelRows[0].AccountAmounts)
			combined, err := CombineOrganizationInvoiceSummaries(day, []*OrganizationInvoice{got})
			require.NoError(t, err)
			assert.Equal(t, old.Discounts.CustomerCoverage(), combined.OverviewDiscount)
			continue
		}
		assert.Equal(t, version, token)
		assert.Equal(t, cell, got.ModelRows[0].AccountAmounts)
		assert.Equal(t, cell, got.CategoryRows[0].AccountAmounts)
		assert.Equal(t, old.Discounts.CustomerCoverage(), got.Discounts.CustomerCoverage())
		current.OrganizationId++
		_, err = PublishedOrganizationInvoiceDay(current, view)
		require.Error(t, err, "cross-organization payload")
		current.OrganizationId = org
		current.Payload = current.Payload[:len(current.Payload)-1]
		_, err = PublishedOrganizationInvoiceDay(current, view)
		require.Error(t, err, "damaged details cannot be presented as zeroes")
		_, err = PublishedOrganizationInvoiceDay(current, InvoiceOverview)
		require.NoError(t, err, "independent overview must not decode details")
	}
}

// Exact affected log model from local release v1.0.0-rc.40.
type organizationInvoiceReleasedLog struct {
	Id                int    `json:"id" gorm:"index:idx_created_at_id,priority:2;index:idx_user_id_id,priority:2"`
	UserId            int    `json:"user_id" gorm:"index;index:idx_user_id_id,priority:1"`
	CreatedAt         int64  `json:"created_at" gorm:"bigint;index:idx_created_at_id,priority:1;index:idx_created_at_type"`
	Type              int    `json:"type" gorm:"index:idx_created_at_type"`
	Content           string `json:"content"`
	Username          string `json:"username" gorm:"index;index:index_username_model_name,priority:2;default:''"`
	TokenName         string `json:"token_name" gorm:"index;default:''"`
	ModelName         string `json:"model_name" gorm:"index;index:index_username_model_name,priority:1;default:''"`
	Quota             int    `json:"quota" gorm:"default:0"`
	PromptTokens      int    `json:"prompt_tokens" gorm:"default:0"`
	CompletionTokens  int    `json:"completion_tokens" gorm:"default:0"`
	UseTime           int    `json:"use_time" gorm:"default:0"`
	IsStream          bool   `json:"is_stream"`
	ChannelId         int    `json:"channel" gorm:"index"`
	ChannelName       string `json:"channel_name" gorm:"->"`
	TokenId           int    `json:"token_id" gorm:"default:0;index"`
	Group             string `json:"group" gorm:"index"`
	Ip                string `json:"ip" gorm:"index;default:''"`
	RequestId         string `json:"request_id,omitempty" gorm:"type:varchar(64);index:idx_logs_request_id;default:''"`
	UpstreamRequestId string `json:"upstream_request_id,omitempty" gorm:"type:varchar(128);index:idx_logs_upstream_request_id;default:''"`
	Other             string `json:"other"`
}

func (organizationInvoiceReleasedLog) TableName() string { return "logs" }

type organizationInvoicePriorPeriodSummary struct {
	OrganizationStatsRetryState `gorm:"embedded"`
	Priority                    int                              `json:"-"`
	WalletDependencyPending     bool                             `json:"wallet_dependency_pending"`
	Id                          int64                            `json:"id" gorm:"primaryKey"`
	OrganizationId              int                              `json:"organization_id" gorm:"not null;uniqueIndex:idx_org_invoice_summary_period,priority:1"`
	PeriodStart                 int64                            `json:"period_start" gorm:"not null;uniqueIndex:idx_org_invoice_summary_period,priority:2"`
	PeriodEnd                   int64                            `json:"period_end" gorm:"not null;uniqueIndex:idx_org_invoice_summary_period,priority:3"`
	CalculationVersion          int                              `json:"calculation_version" gorm:"not null;uniqueIndex:idx_org_invoice_summary_period,priority:4"`
	Revision                    int                              `json:"revision" gorm:"not null"`
	Status                      OrganizationInvoiceSummaryStatus `json:"status" gorm:"type:varchar(16);not null;index"`
	Stage                       string                           `json:"stage" gorm:"type:varchar(32)"`
	FailureKind                 string                           `json:"failure_kind" gorm:"type:varchar(16)"`
	EvidenceAsOf                int64                            `json:"evidence_as_of"`
	LogHighWatermark            *int64                           `json:"log_high_watermark,omitempty"`
	SourceAsOf                  int64                            `json:"source_as_of" gorm:"not null"`
	Finalized                   bool                             `json:"finalized" gorm:"not null"`
	WalletPayload               []byte                           `json:"-"`
	Payload                     []byte                           `json:"-"`
	RuleRecalcPayload           []byte                           `json:"-" gorm:"column:rule_recalc_payload"`
	Metrics                     string                           `json:"metrics,omitempty" gorm:"type:text"`
	Error                       string                           `json:"error,omitempty" gorm:"type:text"`
	CreatedAt                   int64                            `json:"created_at" gorm:"autoCreateTime;column:created_at"`
	UpdatedAt                   int64                            `json:"updated_at" gorm:"autoUpdateTime;column:updated_at;index"`
}

func (organizationInvoicePriorPeriodSummary) TableName() string {
	return "organization_invoice_period_summaries"
}

func TestOrganizationInvoiceStartupMigrationMatrix(t *testing.T) {
	for _, kind := range []string{"sqlite", "mysql", "postgres"} {
		t.Run(kind, func(t *testing.T) {
			var mainDriver, logDriver gorm.Dialector
			switch kind {
			case "sqlite":
				mainDriver = sqlite.Open(filepath.Join(t.TempDir(), "startup.db"))
				logDriver = sqlite.Open(filepath.Join(t.TempDir(), "logs.db"))
			case "mysql":
				if os.Getenv("TEST_STARTUP_MYSQL_DSN") == "" {
					t.Skip("disposable startup database not configured")
				}
				mainDriver = mysql.Open(os.Getenv("TEST_STARTUP_MYSQL_DSN"))
				logDriver = mysql.Open(os.Getenv("TEST_STARTUP_MYSQL_LOG_DSN"))
			case "postgres":
				if os.Getenv("TEST_STARTUP_POSTGRES_DSN") == "" {
					t.Skip("disposable startup database not configured")
				}
				mainDriver = postgres.New(postgres.Config{DSN: os.Getenv("TEST_STARTUP_POSTGRES_DSN"), PreferSimpleProtocol: true})
				logDriver = postgres.New(postgres.Config{DSN: os.Getenv("TEST_STARTUP_POSTGRES_LOG_DSN"), PreferSimpleProtocol: true})
			}
			mainDB, err := gorm.Open(mainDriver, &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
			require.NoError(t, err)
			logDB, err := gorm.Open(logDriver, &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
			require.NoError(t, err)
			oldMain, oldLog := DB, LOG_DB
			oldMainKind, oldLogKind := common.MainDatabaseType(), common.LogDatabaseType()
			DB, LOG_DB = mainDB, logDB
			common.SetDatabaseTypes(common.DatabaseType(kind), common.DatabaseType(kind))
			initCol()
			t.Cleanup(func() {
				DB, LOG_DB = oldMain, oldLog
				common.SetDatabaseTypes(oldMainKind, oldLogKind)
				initCol()
				for _, db := range []*gorm.DB{mainDB, logDB} {
					pool, e := db.DB()
					require.NoError(t, e)
					require.NoError(t, pool.Close())
				}
			})
			for range 2 {
				require.NoError(t, migrateDB())
				require.NoError(t, migrateLOGDB())
			}
			require.True(t, DB.Migrator().HasColumn(&OrganizationInvoicePeriodSummary{}, "legacy_rule_publication"))
			require.True(t, DB.Migrator().HasTable(&OrganizationInvoiceTaskChange{}))
			require.NoError(t, DB.Migrator().DropTable(&OrganizationInvoicePeriodSummary{}))
			require.NoError(t, DB.AutoMigrate(&organizationInvoicePriorPeriodSummary{}))
			require.False(t, DB.Migrator().HasColumn(&organizationInvoicePriorPeriodSummary{}, "legacy_rule_publication"))
			previous := organizationInvoicePriorPeriodSummary{
				Id: 37002, OrganizationId: 10, PeriodStart: 100, PeriodEnd: 86499,
				CalculationVersion: OrganizationInvoiceSummaryCalculationVersion,
				Revision:           4, Status: OrganizationInvoiceSummaryStatusBuilding,
				RuleRecalcPayload: []byte(`{"gross_total_quota":80,"settled_total_amount_usd":"72"}`),
			}
			require.NoError(t, DB.Create(&previous).Error)
			// Drop the newly introduced columns to reproduce an existing
			// published day and official file before this migration.
			for _, column := range []string{"quota_per_usd", "consumption_generation", "consumption_digest", "staging_consumption_digest", "consumption_dirty_at"} {
				require.NoError(t, DB.Migrator().DropColumn(&ChannelBillDay{}, column))
			}
			require.NoError(t, DB.Migrator().DropColumn(&CustomerBillIssue{}, "issued_by"))
			require.NoError(t, DB.Create(&Option{Key: "QuotaPerUnit", Value: "625000"}).Error)
			require.NoError(t, DB.Table("channel_bill_days").Create(map[string]any{
				"day_start": 100, "generation": "from-prior-release", "digest": "prior-digest",
				"covered_until": 86500, "staging": "", "staging_digest": "", "dirty_at": 500,
			}).Error)
			require.NoError(t, DB.Table("customer_bill_issues").Create(map[string]any{
				"version": "previous-issued", "customer_id": 21, "csv": []byte("prior official bytes"),
			}).Error)
			// Upgrade the affected log table from the released model on the
			// independent log database, preserving identity, quota and indexes.
			require.NoError(t, LOG_DB.Migrator().DropTable(&Log{}))
			require.NoError(t, LOG_DB.AutoMigrate(&organizationInvoiceReleasedLog{}))
			require.NoError(t, LOG_DB.Create(&organizationInvoiceReleasedLog{Id: 37001, UserId: 10, CreatedAt: 100, Type: LogTypeConsume, Quota: 987, Other: `{"billing_source":"wallet"}`}).Error)
			for range 2 {
				require.NoError(t, migrateDB())
				require.NoError(t, migrateLOGDB())
			}
			var day ChannelBillDay
			require.NoError(t, DB.Take(&day, "day_start = ?", 100).Error)
			assert.Equal(t, "625000", day.QuotaPerUSD)
			assert.Equal(t, "from-prior-release", day.ConsumptionGeneration)
			assert.EqualValues(t, 500, day.ConsumptionDirtyAt)
			var issue CustomerBillIssue
			require.NoError(t, DB.Take(&issue, "version = ?", "previous-issued").Error)
			assert.Equal(t, []byte("prior official bytes"), issue.CSV)
			assert.Zero(t, issue.IssuedBy)
			var summary OrganizationInvoicePeriodSummary
			require.NoError(t, DB.First(&summary, previous.Id).Error)
			assert.Equal(t, previous.RuleRecalcPayload, summary.RuleRecalcPayload)
			assert.Equal(t, previous.Revision, summary.Revision)
			assert.Empty(t, summary.FundingEvidence)
			assert.Zero(t, summary.FundingCheckedAt)
			require.True(t, DB.Migrator().HasIndex(&OrganizationInvoicePeriodSummary{}, "idx_org_invoice_summary_period"))
			item, err := ClaimNextOrganizationInvoiceBuild(t.Context(), 0)
			require.NoError(t, err)
			require.NotNil(t, item)
			assert.Equal(t, previous.Id, item.Summary.Id)
			assert.Equal(t, previous.Revision+1, item.Summary.Revision)
			require.NoError(t, DB.First(&summary, previous.Id).Error)
			assert.Equal(t, previous.RuleRecalcPayload, summary.LegacyRulePublication)
			assert.Empty(t, summary.RuleRecalcPayload)
			var kept Log
			require.NoError(t, LOG_DB.First(&kept, 37001).Error)
			assert.Equal(t, 987, kept.Quota)
			assert.Equal(t, `{"billing_source":"wallet"}`, kept.Other)
			require.NoError(t, guardOrganizationLogMigration(DB, common.MainDatabaseType()))
			require.NoError(t, guardOrganizationLogMigration(LOG_DB, common.LogDatabaseType()))
			// Missing existing indexes must stop before a migration can rebuild.
			require.NoError(t, LOG_DB.Migrator().DropIndex(&Log{}, "idx_created_at_id"))
			require.ErrorContains(t, migrateLOGDB(), "before AutoMigrate")
			assert.False(t, LOG_DB.Migrator().HasIndex(&Log{}, "idx_created_at_id"))
			require.NoError(t, LOG_DB.Migrator().CreateIndex(&Log{}, "idx_created_at_id"))
		})
	}
}

// The affected derived-cache schema immediately before this implementation.
type organizationInvoicePriorDayCache struct {
	SourceStartId    int64
	TaskEvidence     []byte
	Id               int64  `gorm:"primaryKey"`
	OrganizationId   int    `gorm:"not null;uniqueIndex:idx_org_invoice_day,priority:1"`
	StartAt          int64  `gorm:"not null;uniqueIndex:idx_org_invoice_day,priority:2"`
	EndAt            int64  `gorm:"not null;uniqueIndex:idx_org_invoice_day,priority:3"`
	ScopeHash        string `gorm:"type:varchar(64);not null;uniqueIndex:idx_org_invoice_day,priority:4"`
	Version          int    `gorm:"not null;uniqueIndex:idx_org_invoice_day,priority:5"`
	EvidenceAt       int64
	LogId            int64
	Usage            []byte
	WalletSourceHash string `gorm:"type:varchar(64)"`
	Wallet           []byte
	Coverage         []byte
	UpdatedAt        int64 `gorm:"autoUpdateTime"`
}

func (organizationInvoicePriorDayCache) TableName() string { return "organization_invoice_day_caches" }

func TestOrganizationInvoiceDayCacheUpgradePreservesFacts(t *testing.T) {
	setupOrganizationTestState(t)
	require.NoError(t, DB.Migrator().DropTable(&OrganizationInvoiceDayCache{}))
	require.NoError(t, DB.AutoMigrate(&organizationInvoicePriorDayCache{}))
	prior := organizationInvoicePriorDayCache{OrganizationId: 100, StartAt: 1, EndAt: 2, ScopeHash: "prior-64-character-schema", Version: OrganizationInvoiceSummaryCalculationVersion, Usage: []byte(`[]`), Wallet: []byte(`{"saved":true}`), TaskEvidence: []byte(`[]`), LogId: 99}
	require.NoError(t, DB.Create(&prior).Error)
	for range 2 {
		require.NoError(t, EnsureOrganizationInvoiceSummaryTables())
	}
	var upgraded OrganizationInvoiceDayCache
	require.NoError(t, DB.First(&upgraded, prior.Id).Error)
	assert.Equal(t, prior.Wallet, upgraded.Wallet)
	assert.Equal(t, prior.Usage, upgraded.Usage)
	assert.EqualValues(t, 99, upgraded.LogId)
	assert.Empty(t, upgraded.WalletLogFacts)
	duplicate := upgraded
	duplicate.Id = 0
	require.Error(t, DB.Create(&duplicate).Error, "the five-column source-day uniqueness must survive widening")
	long := upgraded
	long.Id = 0
	long.ScopeHash = strings.Repeat("x", 100)
	require.NoError(t, DB.Create(&long).Error, "prefix identities fit the widened column")
}

func TestOrganizationInvoiceRecalculationReusesSplitTopology(t *testing.T) {
	org, _ := organizationInvoiceShardTestFixture(t)
	configureOrganizationInvoiceTestZeroBaseline(t, org, 202608, 10, 11, 12, 13)
	period, err := NewOrganizationInvoicePeriod("2026-08-05", "2026-08-05", time.Now())
	require.NoError(t, err)
	summary, _, err := RegisterOrganizationInvoiceSummary(org, period, false, common.GetTimestamp())
	require.NoError(t, err)
	ctx, err := prepareOrganizationInvoiceSources(context.Background(), org, period)
	require.NoError(t, err)
	day := organizationInvoiceDaySlices(period)[0]
	require.NoError(t, persistOrganizationInvoiceUsageShard(ctx, summary, day, organizationInvoiceShardStatusSplit, nil))
	require.NoError(t, runOrganizationInvoiceSubShards(ctx, summary, day, nil, true))
	require.NoError(t, RunOrganizationInvoiceMonthlyBuild(context.Background(), &OrganizationInvoiceBuildItem{Summary: summary, Period: period}))
	token, err := OrganizationInvoiceRecalculationToken(org, []OrganizationInvoicePeriod{period})
	require.NoError(t, err)
	require.NoError(t, RecalculateOrganizationInvoicePeriods(context.Background(), org, []OrganizationInvoicePeriod{period}, token))
	current, err := LookupOrganizationInvoiceSummary(org, period, true)
	require.NoError(t, err)
	require.NoError(t, RunOrganizationInvoiceMonthlyBuild(context.Background(), &OrganizationInvoiceBuildItem{Summary: *current, Period: period}))
	current, err = LookupOrganizationInvoiceSummary(org, period, true)
	require.NoError(t, err)
	invoice, err := DecodeOrganizationInvoiceSummary(*current)
	require.NoError(t, err)
	assert.EqualValues(t, 100, invoice.GrossTotalQuota)
	var metrics OrganizationInvoiceCoverageMetrics
	require.NoError(t, common.UnmarshalJsonStr(current.Metrics, &metrics))
	assert.EqualValues(t, 0, metrics.UsageDaysComputed, "a new generation must not retry the expensive parent")
	assert.EqualValues(t, 24, metrics.UsageDayCacheHits)
	// Reusing partition boundaries never makes changed source amounts reusable.
	require.NoError(t, LOG_DB.Create(&Log{UserId: 10, CreatedAt: day.start + 3600, Type: LogTypeConsume, ModelName: "model-a", Quota: 5}).Error)
	require.NoError(t, InvalidateOrganizationInvoiceSummaries(org, 202608))
	next, _, err := RegisterOrganizationInvoiceSummary(org, period, false, common.GetTimestamp())
	require.NoError(t, err)
	require.NoError(t, RunOrganizationInvoiceMonthlyBuild(context.Background(), &OrganizationInvoiceBuildItem{Summary: next, Period: period}))
	current, err = LookupOrganizationInvoiceSummary(org, period, true)
	require.NoError(t, err)
	invoice, err = DecodeOrganizationInvoiceSummary(*current)
	require.NoError(t, err)
	assert.EqualValues(t, 105, invoice.GrossTotalQuota)
}

func TestOrganizationInvoiceFundingReadsAllowConcurrentSQLiteWrites(t *testing.T) {
	dsn := filepath.Join(t.TempDir(), "isolated.db") + "?_pragma=busy_timeout(1)&_pragma=journal_mode(WAL)&_txlock=immediate"
	conn, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := conn.DB()
	require.NoError(t, err)
	sqlDB.SetMaxOpenConns(2)
	t.Cleanup(func() { _ = sqlDB.Close() })

	oldDB := DB
	oldDialect := common.MainDatabaseType()
	DB = conn
	common.SetMainDatabaseType(common.DatabaseTypeSQLite)
	t.Cleanup(func() {
		DB = oldDB
		common.SetMainDatabaseType(oldDialect)
	})
	require.NoError(t, DB.Exec("CREATE TABLE foreground_writes (amount INTEGER NOT NULL)").Error)
	require.NoError(t, DB.Exec("INSERT INTO foreground_writes VALUES (10)").Error)

	probeErr := errors.New("intentional stop after the concurrent writer")
	var writerErr error
	require.NoError(t, conn.Callback().Query().Before("gorm:query").Register("probe_source_reader", func(query *gorm.DB) {
		if query.Statement.Table == "users" || query.Statement.Table == "top_ups" {
			writerErr = conn.Exec("UPDATE foreground_writes SET amount = 20").Error
			_ = query.AddError(probeErr)
		}
	}))

	_, err = loadOrganizationInvoiceFunding(t.Context(), []int{1}, OrganizationInvoicePeriod{StartTimestamp: 1, EndTimestamp: 2}, true)
	require.ErrorIs(t, err, probeErr)
	require.NoError(t, writerErr)

	writerErr = nil
	proofs := organizationInvoiceFundingProofs{
		{start: 1, endExclusive: 3}: {ids: []int{1}},
	}
	evidence, err := encodeOrganizationInvoiceFundingEvidence(context.WithValue(t.Context(), organizationInvoiceFundingProofKey{}, proofs))
	require.NoError(t, err)
	_, err = recheckOrganizationInvoiceFunding(t.Context(), OrganizationInvoicePeriodSummary{FundingEvidence: evidence}, time.Now())
	require.ErrorIs(t, err, probeErr)
	require.NoError(t, writerErr)
	assert.NoError(t, conn.Exec("UPDATE foreground_writes SET amount = 20").Error)
}

func TestOrganizationInvoiceClaimsRecentDaysAheadOfHistoricalBacklog(t *testing.T) {
	setupOrganizationTestState(t)
	now := time.Now()
	today := BillingCalendarDay(now)
	const org = 8940
	for offset := range 66 {
		day := today.AddDate(0, 0, offset-65)
		period, err := NewOrganizationInvoicePeriod(day.Format(time.DateOnly), day.Format(time.DateOnly), now)
		require.NoError(t, err)
		_, queued, err := ScheduleOrganizationInvoicePeriod(t.Context(), org, period, day.Add(time.Hour), day.Unix())
		require.NoError(t, err)
		require.True(t, queued)
	}
	item, err := ClaimNextOrganizationInvoiceBuild(t.Context(), 0)
	require.NoError(t, err)
	require.NotNil(t, item)
	require.Equal(t, today.AddDate(0, 0, -1).Unix(), item.Period.StartTimestamp)
	require.NoError(t, DB.Where("id = ?", item.Summary.Id).Delete(&OrganizationInvoicePeriodSummary{}).Error)
	item, err = ClaimNextOrganizationInvoiceBuild(t.Context(), 0)
	require.NoError(t, err)
	require.NotNil(t, item)
	assert.Equal(t, today.Unix(), item.Period.StartTimestamp)
}

func TestOrganizationInvoiceRebuildsClosedDayAfterLateFunding(t *testing.T) {
	setupOrganizationTestState(t)
	require.NoError(t, DB.AutoMigrate(&OrganizationInvoiceArchive{}))
	common.OptionMapRWMutex.Lock()
	if common.OptionMap == nil {
		common.OptionMap = make(map[string]string)
	}
	issuanceOption := operation_setting.OrganizationInvoiceIssuanceOptionKey
	oldIssuance := common.OptionMap[issuanceOption]
	common.OptionMap[issuanceOption] = "true"
	common.OptionMapRWMutex.Unlock()
	t.Cleanup(func() {
		common.OptionMapRWMutex.Lock()
		defer common.OptionMapRWMutex.Unlock()
		common.OptionMap[issuanceOption] = oldIssuance
	})
	const org, user = 8941, 8942
	insertOrganizationTestUser(t, user, "late-funding")
	now := time.Now()
	day := BillingCalendarDay(now).AddDate(0, 0, -1)
	day = day.AddDate(0, 0, 1-day.Day())
	period, err := NewOrganizationInvoicePeriod(day.Format(time.DateOnly), day.Format(time.DateOnly), now)
	require.NoError(t, err)
	require.NoError(t, DB.Create(&Organization{Id: org, Name: "Late funding", CreatedAt: day.Unix()}).Error)
	require.NoError(t, DB.Create(&OrganizationMember{OrganizationId: org, UserId: user, Role: OrganizationRoleAdmin, JoinedAt: day.Unix()}).Error)
	configureOrganizationInvoiceTestZeroBaseline(t, org, day.Year()*100+int(day.Month()), user)

	summary, build, err := ScheduleOrganizationInvoicePeriod(t.Context(), org, period, now, 0)
	require.NoError(t, err)
	require.True(t, build)
	require.NoError(t, RunOrganizationInvoiceMonthlyBuild(t.Context(), &OrganizationInvoiceBuildItem{Summary: summary, Period: period}))
	ready, err := LookupOrganizationInvoiceSummary(org, period, true)
	require.NoError(t, err)
	require.NotNil(t, ready)
	require.Equal(t, OrganizationInvoiceSummaryStatusReady, ready.Status)
	prepareIssue := func(snapshot *OrganizationInvoicePeriodSummary) *OrganizationInvoice {
		invoice, err := DecodeOrganizationInvoiceSummary(*snapshot)
		require.NoError(t, err)
		token, err := OrganizationInvoiceRecalculationToken(org, []OrganizationInvoicePeriod{period})
		require.NoError(t, err)
		invoice.RecalculationToken, invoice.publicationToken = token, token
		SetOrganizationInvoiceDelivery(invoice, nil)
		require.True(t, invoice.EligibleForOfficialIssue(now.Unix()))
		return invoice
	}
	issue := func(invoice *OrganizationInvoice, csv []byte) (*OrganizationInvoiceArchive, error) {
		return SaveOrganizationInvoiceArchive(t.Context(), &OrganizationInvoiceArchive{
			Number: common.GetUUID(), OrganizationId: org, PeriodStart: period.StartTimestamp,
			PeriodEnd: period.EndTimestamp, IssuedBy: user, IssuedAt: now.Unix(), Version: invoice.Export.Version,
			Format: OrganizationInvoiceExportFormat,
		}, invoice, csv, true)
	}
	before := prepareIssue(ready)

	const quota = 250000
	fact := &Checkin{UserId: user, CheckinDate: day.Format(time.DateOnly), CreatedAt: period.EndTimestamp - 1, QuotaAwarded: quota}
	if common.UsingMainDatabase(common.DatabaseTypeSQLite) {
		_, err = userCheckinWithoutTransaction(fact, user, quota)
	} else {
		_, err = userCheckinWithTransaction(fact, user, quota)
	}
	require.NoError(t, err)
	summary, build, err = ScheduleOrganizationInvoicePeriod(t.Context(), org, period, now.Add(time.Minute), 0)
	require.NoError(t, err)
	_, err = issue(before, []byte("stale"))
	require.ErrorIs(t, err, ErrOrganizationInvoiceArchiveChanged, "a known correction blocks the stale issue without rereading funding in the archive transaction")
	require.True(t, build, "late funding must enqueue a replacement for the sealed period")
	require.Greater(t, summary.Revision, ready.Revision)
	require.NoError(t, RunOrganizationInvoiceMonthlyBuild(t.Context(), &OrganizationInvoiceBuildItem{Summary: summary, Period: period}))
	ready, err = LookupOrganizationInvoiceSummary(org, period, true)
	require.NoError(t, err)
	invoice, err := DecodeOrganizationInvoiceSummary(*ready)
	require.NoError(t, err)
	require.Len(t, invoice.Accounts, 1)
	require.NotNil(t, invoice.Accounts[0].Financials.Flow)
	assert.EqualValues(t, quota, invoice.Accounts[0].Financials.Flow.OtherInflow)
	_, queued, err := ScheduleOrganizationInvoicePeriod(t.Context(), org, period, now.Add(2*time.Minute), 0)
	require.NoError(t, err)
	assert.False(t, queued, "an unchanged publication must not be rebuilt again")
	originalBytes := []byte("funding,250000\n")
	original, err := issue(prepareIssue(ready), originalBytes)
	require.NoError(t, err)
	t.Cleanup(func() {
		require.NoError(t, DB.Where("organization_id = ?", org).Delete(&OrganizationInvoiceArchive{}).Error)
	})

	require.NoError(t, DB.Model(fact).Update("quota_awarded", quota+1).Error)
	changed, err := RecheckHistoricalOrganizationInvoiceFunding(t.Context(), org, now.AddDate(0, 0, 2))
	require.NoError(t, err)
	require.True(t, changed)
	item, err := ClaimNextOrganizationInvoiceBuild(t.Context(), 0)
	require.NoError(t, err)
	require.NotNil(t, item)
	require.Equal(t, summary.Id, item.Summary.Id)
	require.NoError(t, RunOrganizationInvoiceMonthlyBuild(t.Context(), item))
	latest, err := LookupOrganizationInvoiceSummary(org, period, true)
	require.NoError(t, err)
	rebuilt, err := DecodeOrganizationInvoiceSummary(*latest)
	require.NoError(t, err)
	assert.EqualValues(t, quota+1, rebuilt.Accounts[0].Financials.Flow.OtherInflow)
	retained, err := ReadOrganizationInvoiceOriginal(t.Context(), org, original.Number)
	require.NoError(t, err)
	assert.Equal(t, originalBytes, retained)
}

func testOrganizationInvoiceSettlementDuringCacheCommit(t *testing.T) {
	setupOrganizationTestState(t)
	pool, err := DB.DB()
	require.NoError(t, err)
	pool.SetMaxOpenConns(3)
	t.Cleanup(func() { pool.SetMaxOpenConns(1) })
	now := time.Now()
	today := BillingCalendarDay(now)
	const org, user = 8943, 8944
	require.NoError(t, DB.Create(&OrganizationMember{OrganizationId: org, UserId: user, JoinedAt: today.Unix()}).Error)
	require.NoError(t, DB.Create(&OrganizationInvoiceSourceCursor{
		OrganizationId: org, UserId: user, Version: OrganizationInvoiceSummaryCalculationVersion,
		CoveredThrough: today.Unix() + 60,
	}).Error)
	task := Task{UserId: user, TaskInvoiceExpense: TaskInvoiceExpense{InvoiceOriginAt: today.Unix() + 1}}
	require.NoError(t, DB.Create(&task).Error)
	day := OrganizationInvoiceDayCache{OrganizationId: org, StartAt: today.Unix(), EndAt: today.Unix() + 60, ScopeHash: "concurrent-settlement", Version: OrganizationInvoiceSummaryCalculationVersion}
	require.NoError(t, DB.Create(&day).Error)
	day.Id = 0
	period, err := NewOrganizationInvoicePeriod(today.Format(time.DateOnly), today.Format(time.DateOnly), now)
	require.NoError(t, err)
	owner, _, err := RegisterOrganizationInvoiceSummary(org, period, false, now.Unix())
	require.NoError(t, err)
	_, err = prepareOrganizationInvoiceSources(t.Context(), org, period, owner)
	require.NoError(t, err)
	checkpoint, release := make(chan struct{}), make(chan struct{})
	var once sync.Once
	unblock := func() { once.Do(func() { close(release) }) }
	t.Cleanup(unblock)
	callback := DB.Callback().Create()
	const name = "invoice_test_hold_cache_commit"
	require.NoError(t, callback.After("gorm:create").Before("gorm:commit_or_rollback_transaction").Register(name, func(tx *gorm.DB) {
		if tx.Statement.Table == "organization_invoice_day_caches" && tx.Statement.Dest == &day {
			close(checkpoint)
			<-release
		}
	}))
	t.Cleanup(func() { require.NoError(t, callback.Remove(name)) })
	buildCtx := context.WithValue(t.Context(), organizationInvoiceSourceContextKey{}, &organizationInvoiceSource{owner: &owner})
	background := make(chan error, 1)
	go func() {
		background <- saveOrganizationInvoiceDayCache(buildCtx, &day, map[string]any{"usage": []byte("[]")})
	}()
	select {
	case <-checkpoint:
	case <-time.After(5 * time.Second):
		t.Fatal("accounting worker did not reach cache commit")
	}
	settleErr := DB.WithContext(t.Context()).Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec("SET LOCAL lock_timeout = '500ms'").Error; err != nil {
			return err
		}
		return confirmTaskInvoiceExpenseTx(tx, TaskSettlementEntityTask, task.ID, 100, "concurrent-settlement", user, true)
	})
	params := RecordTaskBillingLogParams{UserId: user, Username: "settlement", CreatedAt: today.Unix() + 1, LogType: LogTypeConsume, Quota: 100}
	params.Other = NewLogOther()
	params.Other.SetPublic("is_task", true)
	delivery := make(chan error, 1)
	go func() {
		delivery <- RecordTaskBillingLog(params)
	}()
	var deliveryErr error
	select {
	case deliveryErr = <-delivery:
	case <-time.After(5 * time.Second):
		unblock()
		require.NoError(t, <-background)
		<-delivery
		t.Fatal("task log delivery waited on the invoice cache lock")
	}
	unblock()
	require.NoError(t, <-background)
	require.NoError(t, settleErr, "settlement must commit while the day cache row is still locked")
	require.NoError(t, deliveryErr)
	require.NoError(t, DB.First(&task).Error)
	require.NotNil(t, task.InvoiceExpenseQuota)
	assert.EqualValues(t, 100, *task.InvoiceExpenseQuota)
	require.NoError(t, RefreshOrganizationInvoiceChanges(t.Context(), org, now))
	_, err = ClaimNextOrganizationInvoiceBuild(t.Context(), 0)
	require.NoError(t, err)
	require.NoError(t, DB.Where("scope_hash = ?", "concurrent-settlement").Take(&day).Error)
	assert.Empty(t, day.Usage)
}
