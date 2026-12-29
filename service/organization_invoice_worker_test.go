package service

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/mysql"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

type organizationStatsPassTestResult struct {
	Processed          int   `json:"processed"`
	Published          int   `json:"published"`
	Failed             int   `json:"failed"`
	Yielded            int   `json:"yielded"`
	ProgressUnits      int64 `json:"progress_units"`
	LastOrganizationId int   `json:"last_organization_id"`
	Deferred           bool  `json:"continuation_deferred"`
}

func TestRetiredOrganizationInvoiceModelDiscoveryDrainsQueuedTask(t *testing.T) {
	truncate(t)
	handler := retiredOrganizationInvoiceModelDiscoveryHandler{}
	assert.NotImplements(t, (*ScheduledSystemTaskHandler)(nil), handler)
	task, _, err := EnqueueSystemTask(handler.Type(), nil)
	require.NoError(t, err)
	claimed, ok, err := model.ClaimSystemTask(task.ID, task.Type, "discovery-owner", common.GetTimestamp()+60)
	require.NoError(t, err)
	require.True(t, ok)
	handler.Run(t.Context(), claimed, "discovery-owner")
	finished, err := model.GetSystemTaskByTaskID(task.TaskID)
	require.NoError(t, err)
	assert.Equal(t, model.SystemTaskStatusSucceeded, finished.Status)
	assert.JSONEq(t, `{"outcome":"retired"}`, finished.Result)
	active, err := model.GetActiveSystemTask(task.Type)
	require.NoError(t, err)
	assert.Nil(t, active)
}

// waitForOrganizationInvoiceSummaries polls the summaries table directly —
// never the API — so a passing test proves the background worker advanced the
// dependency chain without any further page requests.
func waitForOrganizationInvoiceSummaries(t *testing.T, organizationId int, statuses map[string]model.OrganizationInvoiceSummaryStatus) {
	t.Helper()
	// The real runner may need several database passes for a dependency chain.
	deadline := time.Now().Add(time.Minute)
	for time.Now().Before(deadline) {
		var summaries []model.OrganizationInvoicePeriodSummary
		require.NoError(t, model.DB.Select("period_start,status").Where("organization_id = ? AND calculation_version = ? AND period_end = period_start + ?", organizationId, model.OrganizationInvoiceSummaryCalculationVersion, 86400-1).
			Find(&summaries).Error)
		matched := 0
		for _, summary := range summaries {
			start := time.Unix(summary.PeriodStart, 0).In(common.BeijingBillingLocation)
			expected, exists := statuses[start.Format("2006-01-02")]
			if !exists {
				continue
			}
			if summary.Status != expected {
				break
			}
			matched++
		}
		if matched == len(statuses) {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("organization invoice summaries did not reach %v in time", statuses)
}

// An explicit request registers exactly three days. A lease expiry and a
// transient error must not strand the queue after the user closes the page.
func TestOrganizationInvoiceWorkerResumesDailyBacklogWithoutRequests(t *testing.T) {
	truncate(t)
	previousQuotaPerUnit := common.QuotaPerUnit
	common.QuotaPerUnit = 500_000
	t.Cleanup(func() { common.QuotaPerUnit = previousQuotaPerUnit })

	const org, user = 7401, 7402
	target := mustOrganizationInvoicePeriod(t, "2026-08-01", "2026-08-03")
	first := target.StartTimestamp
	require.NoError(t, model.DB.Create(&model.User{Id: user, CreatedAt: first, Username: "chain-member", Status: common.UserStatusEnabled}).Error)
	require.NoError(t, model.DB.Create(&model.Organization{Id: org, Name: "chain org", Status: model.OrganizationStatusEnabled, CreatedAt: first}).Error)
	require.NoError(t, model.DB.Create(&model.OrganizationMember{OrganizationId: org, UserId: user, Role: model.OrganizationRoleMember, JoinedAt: first, BillingStartAt: first}).Error)
	require.NoError(t, model.DB.Create(&model.OrganizationInvoiceBaseline{OrganizationId: org, StartMonth: 202608}).Error)
	require.NoError(t, model.DB.Create(&model.OrganizationInvoiceAccountBaseline{OrganizationId: org, UserId: user, OpeningQuota: 2_000_000}).Error)
	require.NoError(t, model.DB.Create(&model.UserQuotaAdjustment{UserId: user, CreatedAt: first + 1, Mode: model.UserQuotaAdjustmentModeSubtract, BalanceBefore: 2_000_000, DeltaQuota: -2_000_000}).Error)
	require.NoError(t, model.LOG_DB.Create(&[]model.Log{
		{UserId: user, CreatedAt: first + 2, Type: model.LogTypeConsume, ModelName: "model-a", Quota: 250_000, BillingSource: "wallet"},
		{UserId: user, CreatedAt: first + 86400, Type: model.LogTypeConsume, ModelName: "model-b", Quota: 500_000, BillingSource: "wallet"},
		{UserId: user, CreatedAt: first + 2*86400, Type: model.LogTypeConsume, ModelName: "model-a", Quota: 300_000, BillingSource: "wallet"},
		{UserId: user, CreatedAt: target.EndTimestamp, Type: model.LogTypeConsume, ModelName: "model-a", Quota: 450_000, BillingSource: "wallet"},
		{UserId: user, CreatedAt: target.EndTimestamp + 1, Type: model.LogTypeConsume, ModelName: "model-a", Quota: 999, BillingSource: "wallet"},
	}).Error)

	invoice, err := GetOrganizationInvoice(org, target, false)
	require.NoError(t, err)
	require.Equal(t, model.OrganizationInvoiceGenerationStatusUnavailable, invoice.GenerationStatus)
	require.Nil(t, invoice.Build)
	require.NotEmpty(t, invoice.RecalculationToken)
	invoice, err = RecalculateOrganizationInvoice(t.Context(), org, target, invoice.RecalculationToken)
	require.NoError(t, err)
	require.Equal(t, model.OrganizationInvoiceGenerationStatusGenerating, invoice.GenerationStatus)
	require.NotNil(t, invoice.Build)
	assert.Equal(t, "2026-08-01", invoice.Build.Period.StartDate)
	assert.Equal(t, invoice.Build.Period.StartDate, invoice.Build.Period.EndDate)
	assert.Equal(t, model.OrganizationInvoiceStagePending, invoice.Build.Stage)

	active, err := model.GetActiveSystemTask(model.SystemTaskTypeOrganizationInvoiceBuild)
	require.NoError(t, err)
	require.NotNil(t, active)
	_, claimed, err := model.ClaimSystemTask(active.ID, active.Type, "dead-invoice-runner", common.GetTimestamp()+60)
	require.NoError(t, err)
	require.True(t, claimed)
	require.NoError(t, model.DB.Model(&model.SystemTaskLock{}).Where("task_id = ?", active.TaskID).Update("locked_until", common.GetTimestamp()-1).Error)
	var retry model.OrganizationInvoicePeriodSummary
	require.NoError(t, model.DB.Where("organization_id = ? AND period_start = ?", org, first+86400).First(&retry).Error)
	require.NoError(t, model.FailOrganizationInvoiceSummary(retry, fmt.Errorf("temporary connection error")))
	require.NoError(t, model.DB.Model(&model.OrganizationInvoicePeriodSummary{}).Where("id = ?", retry.Id).Update("updated_at", common.GetTimestamp()-60).Error)
	startInvoiceTestRunner(t)
	waitForOrganizationInvoiceSummaries(t, org, map[string]model.OrganizationInvoiceSummaryStatus{
		"2026-08-01": model.OrganizationInvoiceSummaryStatusReady,
		"2026-08-02": model.OrganizationInvoiceSummaryStatusReady,
		"2026-08-03": model.OrganizationInvoiceSummaryStatusReady,
	})

	var before []model.OrganizationInvoicePeriodSummary
	require.NoError(t, model.DB.Where("organization_id = ?", org).Order("period_start").Find(&before).Error)
	require.Len(t, before, 3)
	assert.Equal(t, retry.Revision, before[1].Revision, "retry must resume the same generation")
	for _, row := range before {
		assert.EqualValues(t, 86400, row.PeriodEnd-row.PeriodStart+1)
		assert.NotEmpty(t, row.Metrics)
	}
	cached, err := GetOrganizationInvoice(org, target, false)
	require.NoError(t, err)
	require.Equal(t, model.OrganizationInvoiceGenerationStatusReady, cached.GenerationStatus)
	require.Nil(t, cached.Build)
	require.NotNil(t, cached.Coverage)
	assert.Equal(t, "complete", cached.Coverage.Status)
	assert.Equal(t, [][2]string{{"2026-08-01", "2026-08-03"}}, cached.Coverage.CoveredIntervals)
	assert.EqualValues(t, 1_500_000, cached.GrossTotalQuota)
	require.Len(t, cached.Accounts, 1)
	financials := cached.Accounts[0].Financials
	assert.EqualValues(t, -3_500_000, financials.NetDeltaQuota)
	assert.Equal(t, "4.0000000000", financials.OpeningBalanceAmountUSD)
	assert.Equal(t, "-3.0000000000", financials.ClosingBalanceAmountUSD)
	last, err := GetOrganizationInvoice(org, mustOrganizationInvoicePeriod(t, "2026-08-03", "2026-08-03"), false)
	require.NoError(t, err)
	require.Len(t, last.Accounts, 1)
	assert.Equal(t, "-1.5000000000", last.Accounts[0].Financials.OpeningBalanceAmountUSD)
	assert.EqualValues(t, 750_000, last.GrossTotalQuota)
	var after []model.OrganizationInvoicePeriodSummary
	require.NoError(t, model.DB.Where("organization_id = ?", org).Order("period_start").Find(&after).Error)
	require.Len(t, after, len(before))
	for i := range before {
		assert.Equal(t, before[i].Revision, after[i].Revision)
		assert.Equal(t, before[i].Status, after[i].Status)
		assert.Equal(t, before[i].Payload, after[i].Payload, "reads leave the published invoice unchanged")
	}
}

// A missing opening balance only affects funding; consumption remains available.
func TestOrganizationInvoiceWorkerPublishesUsageWhenOpeningEvidenceIsMissing(t *testing.T) {
	truncate(t)
	previousQuotaPerUnit := common.QuotaPerUnit
	common.QuotaPerUnit = 500_000
	t.Cleanup(func() { common.QuotaPerUnit = previousQuotaPerUnit })
	const organizationId = 7501
	const userId = 7502
	require.NoError(t, model.DB.Create(&model.User{
		Id: userId, Username: "gap-member", Status: common.UserStatusEnabled,
	}).Error)
	require.NoError(t, model.DB.Create(&model.Organization{
		Id: organizationId, Name: "gap org", Status: model.OrganizationStatusEnabled,
	}).Error)
	require.NoError(t, model.DB.Create(&model.OrganizationMember{
		OrganizationId: organizationId, UserId: userId, Role: model.OrganizationRoleMember,
		JoinedAt: 1, BillingStartAt: 1,
	}).Error)
	beijing := common.BeijingBillingLocation
	// Wallet consumption before the requested month with no identifiable
	// funding: the derived opening is negative and must be rejected.
	require.NoError(t, model.LOG_DB.Create(&model.Log{
		Id: 1, UserId: userId, CreatedAt: time.Date(2026, 8, 5, 12, 0, 0, 0, beijing).Unix(),
		Type: model.LogTypeConsume, ModelName: "model-a", Quota: 377_418, BillingSource: "wallet",
	}).Error)

	period := mustOrganizationInvoicePeriod(t, "2026-09-01", "2026-09-01")
	require.NoError(t, model.LOG_DB.Create(&[]model.Log{
		{UserId: userId, CreatedAt: period.StartTimestamp + 100, Type: model.LogTypeConsume, ModelName: "model-b", Quota: 50, BillingSource: "wallet"},
		{UserId: userId, CreatedAt: period.EndTimestamp + 1, Type: model.LogTypeConsume, ModelName: "outside", Quota: 999, BillingSource: "wallet"},
	}).Error)
	missing, err := GetOrganizationInvoice(organizationId, period, false)
	require.NoError(t, err)
	require.Equal(t, model.OrganizationInvoiceGenerationStatusUnavailable, missing.GenerationStatus)
	_, err = RecalculateOrganizationInvoice(t.Context(), organizationId, period, missing.RecalculationToken)
	require.NoError(t, err)
	startInvoiceTestRunner(t)
	waitForOrganizationInvoiceSummaries(t, organizationId, map[string]model.OrganizationInvoiceSummaryStatus{
		"2026-09-01": model.OrganizationInvoiceSummaryStatusReady,
	})

	var summary model.OrganizationInvoicePeriodSummary
	require.NoError(t, model.DB.Where("organization_id = ?", organizationId).First(&summary).Error)
	invoice, err := GetOrganizationInvoice(organizationId, period, false)
	require.NoError(t, err)
	require.Len(t, invoice.Accounts, 1)
	assert.EqualValues(t, 50, invoice.GrossTotalQuota)
	assert.NotEmpty(t, invoice.WalletWarning)
	assert.Equal(t, "complete", invoice.ExpenseCoverage.Status)
	assert.Equal(t, "incomplete", invoice.Accounts[0].Financials.ReconciliationStatus)
	assert.Empty(t, invoice.Accounts[0].Financials.OpeningBalanceAmountUSD)
	assert.Nil(t, invoice.Accounts[0].Financials.ReconciliationDifferenceAmountUSD)

	var unchanged model.OrganizationInvoicePeriodSummary
	require.NoError(t, model.DB.Where("organization_id = ?", organizationId).First(&unchanged).Error)
	assert.EqualValues(t, summary.Revision, unchanged.Revision)
	assert.EqualValues(t, model.OrganizationInvoiceSummaryStatusReady, unchanged.Status)
}

func mustOrganizationInvoicePeriod(t *testing.T, startDate string, endDate string) model.OrganizationInvoicePeriod {
	t.Helper()
	period, err := model.NewOrganizationInvoicePeriod(startDate, endDate, time.Now())
	require.NoError(t, err)
	return period
}

func startInvoiceTestRunner(t *testing.T) {
	t.Helper()
	withSystemTaskRegistry(t, organizationInvoiceBuildHandler{})
	ctx, cancel := context.WithCancel(context.Background())
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		RunSystemTaskRunner(model.WithOrganizationStatsAdmission(ctx, func() bool { return true }))
	}()
	t.Cleanup(func() { cancel(); <-stopped })
}

func TestOrganizationInvoiceWorkerDatabaseMatrix(t *testing.T) {
	for _, kind := range []string{"mysql", "postgres"} {
		t.Run(kind, func(t *testing.T) {
			var driver gorm.Dialector
			if kind == "mysql" {
				dsn := os.Getenv("TEST_INVOICE_MYSQL_DSN")
				if dsn == "" {
					t.Skip("TEST_INVOICE_MYSQL_DSN not set")
				}
				driver = mysql.Open(dsn)
			} else {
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
			sqlDB.SetMaxOpenConns(2)
			originalDB, originalLogDB := model.DB, model.LOG_DB
			originalMain, originalLog := common.MainDatabaseType(), common.LogDatabaseType()
			model.DB, model.LOG_DB = db, db
			common.SetDatabaseTypes(common.DatabaseType(kind), common.DatabaseType(kind))
			if kind == "postgres" && os.Getenv("TEST_INVOICE_POSTGRES_LOG_DSN") != "" {
				logDB, err := gorm.Open(postgres.New(postgres.Config{DSN: os.Getenv("TEST_INVOICE_POSTGRES_LOG_DSN"), PreferSimpleProtocol: true}), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
				require.NoError(t, err)
				model.LOG_DB = logDB
				require.NoError(t, logDB.AutoMigrate(&model.Log{}))
				t.Cleanup(func() { conn, err := logDB.DB(); require.NoError(t, err); require.NoError(t, conn.Close()) })
			}

			t.Cleanup(func() {
				model.DB, model.LOG_DB = originalDB, originalLogDB
				common.SetDatabaseTypes(originalMain, originalLog)
				require.NoError(t, sqlDB.Close())
			})
			require.NoError(t, model.EnsureOrganizationInvoiceSummaryTables())
			require.NoError(t, model.EnsureOrganizationUsageTables())
			require.NoError(t, db.AutoMigrate(&model.Task{}, &model.Midjourney{}, &model.User{}, &model.Token{}, &model.Log{}, &model.Channel{}, &model.Organization{}, &model.OrganizationMember{}, &model.OrganizationDiscountSnapshot{}, &model.OrganizationBillingSettlementRule{}, &model.TaskSettlementJournal{}, &model.WalletMovement{}, &model.WalletReminder{}, &model.UserQuotaAdjustment{}, &model.UserQuotaAdjustmentLegacyFact{}, &model.Checkin{}, &model.Redemption{}, &model.TopUp{}, &model.SubscriptionPlan{}, &model.SubscriptionOrder{}, &model.UserSubscription{}, &model.SubscriptionPreConsumeRecord{}, &model.SystemTask{}, &model.SystemTaskLock{}))
			require.NoError(t, db.AutoMigrate(
				&model.Ability{}, &model.RealtimePricingHead{}, &model.RealtimePricingRule{},
				&model.RealtimePricingHistory{}, &model.RealtimePricingState{}, &model.ResellerIdentity{},
				&model.ResellerAccount{}, &model.ResellerProjection{}, &model.ResellerConfigHead{},
				&model.ResellerModelConfig{}, &model.ResellerConfigRevision{}, &model.ResellerFundingSnapshot{},
				&model.ResellerBillingReceipt{}, &model.ResellerRequest{}, &model.ResellerEvent{},
			))
			// Reuse the same observable contracts against real engines, including the
			// generic scheduler's restart path and subscription funding attribution.
			for _, tc := range []struct {
				name string
				run  func(*testing.T)
			}{
				{"restart_and_transient_retry", TestOrganizationInvoiceWorkerResumesDailyBacklogWithoutRequests},
				{"numeric_daily_funding", TestOrganizationInvoiceWorkerCarriesNumericFundingAcrossDays},
				{"data_gap", TestOrganizationInvoiceWorkerPublishesUsageWhenOpeningEvidenceIsMissing},
				{"subscription_refund_source", TestRefundTaskQuota_Subscription},
				{"subscription_delta_source", TestRecalculate_Subscription_NegativeDelta},
				{"task_submission_confirmation", TestOrganizationInvoiceTaskSubmissionConfirmationSurvivesOutboxAndSnapshotSave},
				{"zero_delta_confirmation", TestRecalculate_ZeroDelta},
				{"zero_actual_confirmation", TestRecalculate_ActualQuotaZero},
				{"statistics_optimization", TestOrganizationStatsWorkerOptimizationContracts},
				{"retired_model_discovery", TestRetiredOrganizationInvoiceModelDiscoveryDrainsQueuedTask},
				{"invalid_publication_recovery", TestGetOrganizationInvoiceRebuildsInconsistentPublication},
				{"blocked_recalculation", TestGetOrganizationInvoiceBlockedBuildCanBeRecalculated},
				{"daily_coverage", TestOrganizationInvoiceDailyCoverageAndExplicitRecalculation},
				{"restored_source_cutoff", TestOrganizationInvoiceRestoredSourceCutoff},
				{"all_organizations", TestOrganizationInvoiceScheduleCoversAllOrganizations},
				{"resource_recovery_and_published_version", TestOrganizationInvoiceResourcesRecoverAndPublishedPreviewKeepsItsVersion},
			} {
				t.Run(tc.name, func(t *testing.T) {
					require.NoError(t, model.LOG_DB.Exec("DELETE FROM logs").Error)
					tc.run(t)
				})
			}
		})
	}
}

func TestOrganizationStatsWorkerOptimizationContracts(t *testing.T) {
	t.Run("invoice_wraparound_query_error_finishes_the_task", func(t *testing.T) {
		truncate(t)
		ctx := context.Background()
		task, _, err := EnqueueSystemTask(model.SystemTaskTypeOrganizationInvoiceBuild, nil)
		require.NoError(t, err)
		running, ok, err := model.ClaimSystemTask(task.ID, task.Type, "query-error-owner", common.GetTimestamp()+60)
		require.NoError(t, err)
		require.True(t, ok)
		queries := 0
		const callback = "invoice_wraparound_error"
		require.NoError(t, model.DB.Callback().Query().Before("gorm:query").Register(callback, func(tx *gorm.DB) {
			if tx.Statement.Table == "organization_invoice_period_summaries" {
				queries++
				if queries == 2 {
					tx.AddError(fmt.Errorf("injected discovery failure"))
				}
			}
		}))
		t.Cleanup(func() { model.DB.Callback().Query().Remove(callback) })
		runClaimedOrganizationInvoiceBuildTask(ctx, running, "query-error-owner", func() bool { return true })
		require.NoError(t, model.DB.Callback().Query().Remove(callback))
		finished, err := model.GetSystemTaskByTaskID(task.TaskID)
		require.NoError(t, err)
		assert.NotEqual(t, model.SystemTaskStatusRunning, finished.Status)
		var result organizationStatsPassTestResult
		require.NoError(t, common.UnmarshalJsonStr(finished.Result, &result))
		assert.Equal(t, 1, result.Failed)
		active, err := model.GetActiveSystemTask(task.Type)
		require.NoError(t, err)
		assert.Nil(t, active)
	})
	t.Run("blocked_pass_waits_for_scheduler_and_preserves_round_robin", func(t *testing.T) {
		truncate(t)
		require.NoError(t, model.EnsureOrganizationUsageTables())
		ctx := context.Background()
		orgs := []int{7971, 7972}
		for _, org := range orgs {
			require.NoError(t, model.DB.Create(&model.OrganizationMember{OrganizationId: org, UserId: org, JoinedAt: 1, BillingStartAt: 1}).Error)
			_, err := model.RegisterOrganizationUsageSnapshot(ctx, model.OrganizationUsageRequest{OrganizationId: org, RangeStart: 1, EffectiveEnd: 300})
			require.NoError(t, err)
			require.NoError(t, model.DB.Create(&model.OrganizationUsageDelivery{OperationId: fmt.Sprint(org), UserId: org, LogAt: 2, Payload: []byte("{}"), RetryAt: common.GetTimestamp() + 3600}).Error)
		}
		t.Cleanup(func() {
			model.DB.Where("organization_id IN ?", orgs).Delete(&model.OrganizationUsageSnapshot{})
			model.DB.Where("organization_id IN ?", orgs).Delete(&model.OrganizationUsageSourceRevision{})
			model.DB.Where("user_id IN ?", orgs).Delete(&model.OrganizationUsageDelivery{})
		})
		for _, org := range orgs {
			// Each pass is recreated with nil payload, as cross-type wakeups and
			// restart discovery do. The prior completed pass owns the cursor.
			task, created, err := EnqueueSystemTask(model.SystemTaskTypeOrganizationUsageBuild, nil)
			require.NoError(t, err)
			require.True(t, created)
			claimed, ok, err := model.ClaimSystemTask(task.ID, task.Type, "blocked-owner", common.GetTimestamp()+60)
			require.NoError(t, err)
			require.True(t, ok)
			runClaimedOrganizationUsageBuildTask(ctx, claimed, "blocked-owner")
			finished, err := model.GetSystemTaskByTaskID(task.TaskID)
			require.NoError(t, err)
			var result organizationStatsPassTestResult
			require.NoError(t, common.UnmarshalJsonStr(finished.Result, &result))
			assert.Equal(t, org, result.LastOrganizationId)
			assert.Zero(t, result.ProgressUnits)
			assert.True(t, result.Deferred)
			assert.Equal(t, 1, result.Yielded)
			active, err := model.GetActiveSystemTask(task.Type)
			require.NoError(t, err)
			assert.Nil(t, active, "no saved progress must not self-enqueue a hot loop")
			assert.Equal(t, org == orgs[0], (organizationUsageBuildHandler{}).Enabled(), "a blocked target must not delay another due organization")
		}
		EnqueueOrganizationUsageBuild()
		active, err := model.GetActiveSystemTask(model.SystemTaskTypeOrganizationUsageBuild)
		require.NoError(t, err)
		assert.Nil(t, active, "all targets are individually backed off")
		require.NoError(t, model.DB.Model(&model.OrganizationUsageSnapshot{}).Where("organization_id IN ?", orgs).UpdateColumn("stats_retry_at", common.GetTimestamp()-1).Error)
		assert.True(t, (organizationUsageBuildHandler{}).Enabled(), "persisted work becomes discoverable after its target backoff")
	})
	t.Run("usage_pause_keeps_work_resumable_and_independent_of_invoice_pause", func(t *testing.T) {
		truncate(t)
		require.NoError(t, model.EnsureOrganizationUsageTables())
		const org = 7975
		require.NoError(t, model.DB.Create(&model.OrganizationMember{OrganizationId: org, UserId: org, JoinedAt: 1, BillingStartAt: 1}).Error)
		_, err := model.RegisterOrganizationUsageSnapshot(context.Background(), model.OrganizationUsageRequest{OrganizationId: org, RangeStart: 1, EffectiveEnd: 300})
		require.NoError(t, err)
		t.Cleanup(func() {
			model.DB.Where("organization_id = ?", org).Delete(&model.OrganizationUsageSnapshot{})
			model.DB.Where("organization_id = ?", org).Delete(&model.OrganizationUsageSourceRevision{})
		})
		claimed, owner, err := model.ClaimNextOrganizationUsageBuild(context.Background(), 0)
		require.NoError(t, err)
		t.Setenv("ORGANIZATION_USAGE_PAUSED", "true")
		published, yielded := runOrganizationUsageBuildItem(context.Background(), claimed, owner)
		assert.False(t, published)
		assert.True(t, yielded)
		current, err := model.GetOrganizationUsageSnapshot(context.Background(), claimed.Id)
		require.NoError(t, err)
		assert.Equal(t, model.OrganizationUsageStatusBuilding, current.Status)
		t.Setenv("ORGANIZATION_USAGE_PAUSED", "false")
		t.Setenv("ORGANIZATION_INVOICE_PAUSED", "true")
		assert.True(t, (organizationUsageBuildHandler{}).Enabled())
		task, _, err := EnqueueSystemTask(model.SystemTaskTypeOrganizationUsageBuild, nil)
		require.NoError(t, err)
		running, ok, err := model.ClaimSystemTask(task.ID, task.Type, "resumed-owner", common.GetTimestamp()+60)
		require.NoError(t, err)
		require.True(t, ok)
		runClaimedOrganizationUsageBuildTask(context.Background(), running, "resumed-owner")
		current, err = model.GetOrganizationUsageSnapshot(context.Background(), claimed.Id)
		require.NoError(t, err)
		assert.Equal(t, model.OrganizationUsageStatusReady, current.Status)
	})
	t.Run("yield_releases_only_its_snapshot_claim", func(t *testing.T) {
		truncate(t)
		require.NoError(t, model.EnsureOrganizationUsageTables())
		const org = 7951
		require.NoError(t, model.DB.Create(&model.OrganizationMember{OrganizationId: org, UserId: 7952, JoinedAt: 1, BillingStartAt: 1}).Error)
		registered, err := model.RegisterOrganizationUsageSnapshot(context.Background(), model.OrganizationUsageRequest{OrganizationId: org, RangeStart: 1, EffectiveEnd: 300})
		require.NoError(t, err)
		claimed, owner, err := model.ClaimNextOrganizationUsageBuild(context.Background(), 0)
		require.NoError(t, err)
		require.Equal(t, registered.Id, claimed.Id)
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		published, yielded := runOrganizationUsageBuildItem(model.WithOrganizationStatsUnitBudget(ctx, 5*time.Second), claimed, owner)
		assert.False(t, published)
		assert.True(t, yielded)
		next, newOwner, err := model.ClaimNextOrganizationUsageBuild(context.Background(), 0)
		require.NoError(t, err)
		require.NotNil(t, next, "normal yield must not wait 300 seconds for expiry")
		assert.Equal(t, registered.Id, next.Id)
		model.ReleaseOrganizationUsageBuildClaim(next.Id, next.Revision, owner)
		current, err := model.GetOrganizationUsageSnapshot(context.Background(), next.Id)
		require.NoError(t, err)
		assert.Equal(t, newOwner, current.BuildOwner)
		require.NoError(t, model.DB.Where("organization_id = ?", org).Delete(&model.OrganizationUsageSnapshot{}).Error)
	})

}

// Prior numeric funding belongs to the first published day's cash flow.
// A later user's live balance change cannot overwrite yesterday's closing.
func TestOrganizationInvoiceWorkerCarriesNumericFundingAcrossDays(t *testing.T) {
	truncate(t)
	previous := common.QuotaPerUnit
	common.QuotaPerUnit = 500_000
	t.Cleanup(func() { common.QuotaPerUnit = previous })
	first := mustOrganizationInvoicePeriod(t, "2026-08-01", "2026-08-01")
	second := mustOrganizationInvoicePeriod(t, "2026-08-02", "2026-08-02")
	const org, user = 7501, 157
	require.NoError(t, model.DB.Create(&model.User{Id: user, CreatedAt: first.StartTimestamp, Username: "numeric-live", Status: common.UserStatusEnabled, Quota: 10_000_000}).Error)
	require.NoError(t, model.DB.Create(&model.Organization{Id: org, Name: "numeric live", Status: model.OrganizationStatusEnabled, CreatedAt: first.StartTimestamp}).Error)
	require.NoError(t, model.DB.Create(&model.OrganizationMember{OrganizationId: org, UserId: user, Role: model.OrganizationRoleMember, JoinedAt: first.StartTimestamp, BillingStartAt: first.StartTimestamp}).Error)
	require.NoError(t, model.DB.Create(&model.OrganizationInvoiceBaseline{OrganizationId: org, StartMonth: 202608}).Error)
	require.NoError(t, model.DB.Create(&model.OrganizationInvoiceAccountBaseline{OrganizationId: org, UserId: user}).Error)
	require.NoError(t, model.LOG_DB.Create(&[]model.Log{
		{UserId: user, CreatedAt: first.StartTimestamp, Type: model.LogTypeTopup, Other: `{"admin_info":{"admin_id":1},"op":{"action":"user.quota_add","params":{"from":0,"to":5000000,"mode":"add","quota":5000000,"requested_quota":5000000,"target_user_id":157}}}`},
		{UserId: user, CreatedAt: first.StartTimestamp + 1, Type: model.LogTypeTopup, Other: `{"admin_info":{"admin_id":1},"op":{"action":"user.quota_add","params":{"from":5000000,"to":10000000,"mode":"add","quota":5000000,"requested_quota":5000000,"target_user_id":157}}}`},
		{UserId: user, CreatedAt: second.EndTimestamp + 1, Type: model.LogTypeConsume, ModelName: "outside", Quota: 1, BillingSource: "wallet"},
	}).Error)
	target := mustOrganizationInvoicePeriod(t, first.StartDate, second.EndDate)
	invoice, err := GetOrganizationInvoice(org, target, false)
	require.NoError(t, err)
	require.Equal(t, model.OrganizationInvoiceGenerationStatusUnavailable, invoice.GenerationStatus)
	invoice, err = RecalculateOrganizationInvoice(t.Context(), org, target, invoice.RecalculationToken)
	require.NoError(t, err)
	require.Equal(t, model.OrganizationInvoiceGenerationStatusGenerating, invoice.GenerationStatus)
	startInvoiceTestRunner(t)
	waitForOrganizationInvoiceSummaries(t, org, map[string]model.OrganizationInvoiceSummaryStatus{
		first.StartDate:  model.OrganizationInvoiceSummaryStatusReady,
		second.StartDate: model.OrganizationInvoiceSummaryStatusReady,
	})
	invoice, err = GetOrganizationInvoice(org, second, false)
	require.NoError(t, err)
	require.Equal(t, model.OrganizationInvoiceGenerationStatusReady, invoice.GenerationStatus)
	require.Len(t, invoice.Accounts, 1)
	assert.Equal(t, second, invoice.Period)
	financials := invoice.Accounts[0].Financials
	assert.Equal(t, "20.0000000000", financials.OpeningBalanceAmountUSD)
	assert.Equal(t, "20.0000000000", financials.ClosingBalanceAmountUSD)
	assert.Equal(t, "derived", financials.ReconciliationStatus)
	assert.Nil(t, financials.ReconciliationDifferenceAmountUSD)
	require.NoError(t, model.DB.Model(&model.User{}).Where("id = ?", user).Update("quota", 9_000_000).Error)
	invoice, err = GetOrganizationInvoice(org, second, false)
	require.NoError(t, err)
	require.Len(t, invoice.Accounts, 1)
	assert.Equal(t, financials, invoice.Accounts[0].Financials)
}

func TestOrganizationInvoiceScheduleCoversAllOrganizations(t *testing.T) {
	truncate(t)
	now := time.Now()
	today := model.BillingCalendarDay(now)
	month := time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, today.Location())
	first := month.AddDate(0, -1, 0)
	previous := invoiceCalendarPeriod(first, month.AddDate(0, 0, -1))
	period := invoiceCalendarPeriod(today, today)
	for idx := range 18 {
		orgID := 9401 + idx
		status := model.OrganizationStatusEnabled
		if idx == 17 {
			status = model.OrganizationStatusDisabled
		}
		require.NoError(t, model.DB.Create(&model.Organization{Id: orgID, Name: fmt.Sprintf("scheduled-%d", orgID), Status: status}).Error)
		joined := first.AddDate(0, 0, 3).Unix()
		require.NoError(t, model.DB.Create(&model.OrganizationMember{OrganizationId: orgID, UserId: 9600 + idx, BillingStartAt: joined, JoinedAt: joined}).Error)
	}
	require.NoError(t, model.DB.Create(&model.Organization{Id: 9419, Name: "scheduled-empty", CreatedAt: today.Unix()}).Error)
	legacy := model.OrganizationInvoicePeriodSummary{OrganizationId: 9401, PeriodStart: previous.StartTimestamp, PeriodEnd: previous.EndTimestamp,
		CalculationVersion: model.OrganizationInvoiceSummaryCalculationVersion - 1, Revision: 4, Status: model.OrganizationInvoiceSummaryStatusReady,
		Finalized: true, SourceAsOf: previous.EndTimestamp}
	require.NoError(t, model.DB.Create(&legacy).Error)
	before, err := GetOrganizationInvoice(9401, period, false)
	require.NoError(t, err)
	assert.Equal(t, model.OrganizationInvoiceGenerationStatusUnavailable, before.GenerationStatus)
	assert.Nil(t, before.Build)
	var pending int64
	require.NoError(t, model.DB.Model(&model.OrganizationInvoicePeriodSummary{}).Where("period_start = ?", period.StartTimestamp).Count(&pending).Error)
	assert.Zero(t, pending, "refresh only reads scheduled periods")
	require.NoError(t, model.LOG_DB.Create(&model.Log{UserId: 9600, CreatedAt: today.Unix(), Type: model.LogTypeConsume, ModelName: "calendar", Quota: 1, BillingSource: "wallet"}).Error)
	cursor, queued, err := registerOrganizationInvoiceSchedule(t.Context(), now, 0)
	require.NoError(t, err)
	assert.Equal(t, 9416, cursor)
	assert.Equal(t, 16, queued)
	cursor, queued, err = registerOrganizationInvoiceSchedule(t.Context(), now, cursor)
	require.NoError(t, err)
	assert.Zero(t, cursor)
	assert.Equal(t, 3, queued)
	require.NoError(t, model.DB.Model(&model.OrganizationInvoicePeriodSummary{}).Where("organization_id BETWEEN ? AND ? AND period_start = ? AND status = ?", 9401, 9418, previous.StartTimestamp, model.OrganizationInvoiceSummaryStatusBuilding).Count(&pending).Error)
	assert.EqualValues(t, 18, pending)
	var unchanged model.OrganizationInvoicePeriodSummary
	require.NoError(t, model.DB.First(&unchanged, legacy.Id).Error)
	assert.Equal(t, legacy.Revision, unchanged.Revision)
	assert.Equal(t, legacy.Status, unchanged.Status)
	require.NoError(t, model.DB.Model(&model.OrganizationInvoicePeriodSummary{}).Where("calculation_version = ? AND period_end <> period_start + ?", model.OrganizationInvoiceSummaryCalculationVersion, 86400-1).Count(&pending).Error)
	assert.Zero(t, pending, "calendar must not queue monthly or rolling ranges")
	rebuilding, err := model.LookupOrganizationInvoiceSummary(9401, invoiceCalendarPeriod(first, first), false)
	require.NoError(t, err)
	require.NotNil(t, rebuilding)
	assert.Equal(t, 1, rebuilding.Revision)
	assert.Equal(t, model.OrganizationInvoiceSummaryStatusBuilding, rebuilding.Status)
	for _, day := range []time.Time{today, today.AddDate(0, 0, -1)} {
		recent, err := model.LookupOrganizationInvoiceSummary(9401, invoiceCalendarPeriod(day, day), false)
		require.NoError(t, err)
		require.NotNil(t, recent, "historical wallet backfill must not delay recent registration")
		require.Greater(t, recent.Priority, rebuilding.Priority)
	}
	item, err := model.ClaimNextOrganizationInvoiceBuild(t.Context(), 0)
	require.NoError(t, err)
	require.NotNil(t, item)
	assert.GreaterOrEqual(t, item.Period.StartTimestamp, today.AddDate(0, 0, -1).Unix())
	empty, err := model.LookupOrganizationInvoiceSummary(9419, period, false)
	require.NoError(t, err)
	require.NotNil(t, empty)
	assert.Equal(t, model.OrganizationInvoiceSummaryStatusBuilding, empty.Status)
}

func TestBillingReportAdmissionRequiresCurrentCPUAndMemory(t *testing.T) {
	monitor := common.GetPerformanceMonitorConfig()
	t.Cleanup(func() { common.SetPerformanceMonitorConfig(monitor) })
	common.SetPerformanceMonitorConfig(common.PerformanceMonitorConfig{Enabled: true})
	now := time.Now()
	status := common.SystemStatus{CPUUsage: 60, MemoryUsage: 60, SampledAt: now, CPUAvailable: true, MemoryAvailable: true}
	assert.True(t, billingReportResourcesAvailable(status, now))
	assert.False(t, billingReportResourcesAvailable(status, now.Add(time.Minute)))
	status.MemoryUsage = 60.1
	assert.False(t, billingReportResourcesAvailable(status, now))
	status.MemoryUsage, status.CPUUsage = 13, 60.1
	assert.False(t, billingReportResourcesAvailable(status, now))
	status.CPUUsage, status.CPUAvailable = 0, false
	assert.False(t, billingReportResourcesAvailable(status, now))
}

func TestBillingReportAdmissionRetainsPoolLimitInDevelopment(t *testing.T) {
	monitor := common.GetPerformanceMonitorConfig()
	t.Cleanup(func() { common.SetPerformanceMonitorConfig(monitor) })
	common.SetPerformanceMonitorConfig(common.PerformanceMonitorConfig{Enabled: false})

	gate := newBillingReportAdmission()
	require.Len(t, gate.pools, 1)
	assert.Equal(t, !billingReportEnforceHostLimits, gate.available(), "only development admits work without host samples")

	conn, err := gate.pools[0].Conn(t.Context())
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, conn.Close()) })
	assert.False(t, gate.available(), "a saturated database pool always defers work")
}

func TestOrganizationInvoiceResourcesRecoverAndPublishedPreviewKeepsItsVersion(t *testing.T) {
	truncate(t)
	day := model.BillingCalendarDay(time.Now())
	period := invoiceCalendarPeriod(day, day)
	const org, user = 9840, 9841
	require.NoError(t, model.DB.Create(&model.Organization{Id: org, Name: "review-preview", CreatedAt: day.Unix()}).Error)
	require.NoError(t, model.DB.Create(&model.User{Id: user, Username: "review-preview", Status: common.UserStatusEnabled, CreatedAt: day.Unix()}).Error)
	require.NoError(t, model.DB.Create(&model.OrganizationMember{OrganizationId: org, UserId: user, JoinedAt: day.Unix()}).Error)
	yesterday := day.AddDate(0, 0, -1)
	outside, err := GetOrganizationInvoice(org, invoiceCalendarPeriod(yesterday, yesterday), false)
	require.NoError(t, err)
	assert.Equal(t, model.OrganizationInvoiceGenerationStatusOutOfScope, outside.GenerationStatus)
	require.NoError(t, model.LOG_DB.Create(&model.Log{UserId: user, CreatedAt: day.Unix(), Type: model.LogTypeConsume, ModelName: "preview", Quota: 1, BillingSource: "wallet"}).Error)
	now := day
	row, queued, err := model.ScheduleOrganizationInvoicePeriod(t.Context(), org, period, now, day.Unix())
	require.NoError(t, err)
	require.True(t, queued)

	run := func(admit func() bool) {
		task, _, err := EnqueueSystemTask(model.SystemTaskTypeOrganizationInvoiceBuild, nil)
		require.NoError(t, err)
		running, ok, err := model.ClaimSystemTask(task.ID, task.Type, "resource-test", common.GetTimestamp()+60)
		require.NoError(t, err)
		require.True(t, ok)
		runClaimedOrganizationInvoiceBuildTask(t.Context(), running, "resource-test", admit)
	}
	for range 8 {
		calls := 0
		run(func() bool {
			calls++
			return calls == 1 // Pressure arrives after claiming the item.
		})
		current, err := model.LookupOrganizationInvoiceSummary(org, period, false)
		require.NoError(t, err)
		require.False(t, current.StatsRetryBlocked)
		require.Zero(t, current.StatsNoProgress)
		require.Positive(t, current.StatsRetryAt)
		require.NoError(t, model.DB.Model(&model.OrganizationInvoicePeriodSummary{}).Where("id = ?", row.Id).UpdateColumn("stats_retry_at", 0).Error)
	}
	run(func() bool { return true })
	before, err := GetOrganizationInvoice(org, period, false)
	require.NoError(t, err)
	require.Equal(t, model.OrganizationInvoiceGenerationStatusReady, before.GenerationStatus)
	assert.EqualValues(t, 1, before.GrossTotalQuota)
	model.SetOrganizationInvoiceDelivery(before, nil)
	require.NotNil(t, before.Export)

	task := model.Task{TaskID: "preview-task", UserId: user, CreatedAt: now.Unix(), Properties: model.Properties{OriginModelName: "video"}, TaskInvoiceExpense: model.TaskInvoiceExpense{InvoiceOriginAt: now.Unix()}}
	require.NoError(t, model.DB.Create(&task).Error)
	require.NoError(t, model.ConfirmTaskInvoiceExpense(model.TaskSettlementEntityTask, task.ID, 100, "preview-task"))
	_, queued, err = model.ScheduleOrganizationInvoicePeriod(t.Context(), org, period, now.Add(time.Minute), day.Unix())
	require.NoError(t, err)
	require.False(t, queued, "ordinary settlement must not bypass the two-hour window")
	next := day.Add(2*time.Hour + time.Minute)
	updated, queued, err := model.ScheduleOrganizationInvoicePeriod(t.Context(), org, period, next, day.Add(2*time.Hour).Unix())
	require.NoError(t, err)
	require.True(t, queued)
	rest, err := GetOrganizationInvoice(org, period, false)
	require.NoError(t, err)
	require.NotNil(t, rest.Build, "retained preview must expose the active build")
	assert.Equal(t, model.OrganizationInvoiceGenerationStatusGenerating, rest.Build.Status)
	assert.Equal(t, model.OrganizationInvoiceGenerationStatusReady, rest.GenerationStatus)
	model.SetOrganizationInvoiceDelivery(rest, nil)
	require.NotNil(t, rest.Export)
	assert.Equal(t, before.Export.Version, rest.Export.Version)
	assert.Equal(t, before.SourceAsOf, rest.SourceAsOf)
	assert.NotEqual(t, before.RecalculationToken, rest.RecalculationToken)
	// The next window can be in the future on the worker's wall clock.
	require.NoError(t, model.RunOrganizationInvoiceMonthlyBuild(t.Context(), &model.OrganizationInvoiceBuildItem{Summary: updated, Period: period}))
	done, err := model.LookupOrganizationInvoiceSummary(org, period, true)
	require.NoError(t, err)
	require.Equal(t, model.OrganizationInvoiceSummaryStatusReady, done.Status)
	assert.Equal(t, row.Revision+1, done.Revision)
	assert.Equal(t, next.Unix(), done.SourceAsOf)
	after, err := GetOrganizationInvoice(org, period, false)
	require.NoError(t, err)
	assert.Nil(t, after.Build)
	model.SetOrganizationInvoiceDelivery(after, nil)
	require.NotNil(t, after.Export)
	assert.NotEqual(t, before.Export.Version, after.Export.Version)

	require.NoError(t, model.DB.Model(&model.OrganizationInvoicePeriodSummary{}).Where("id = ?", row.Id).UpdateColumn("payload", []byte("{}")).Error)
	damaged, err := GetOrganizationInvoice(org, period, false)
	require.NoError(t, err)
	assert.Equal(t, model.OrganizationInvoiceGenerationStatusFailed, damaged.GenerationStatus)
	assert.Equal(t, model.OrganizationInvoiceFailureKindData, damaged.FailureReason)
	progress, err := GetOrganizationInvoiceProgress(t.Context(), org, period)
	require.NoError(t, err)
	assert.False(t, progress.Generating)
	_, err = RecalculateOrganizationInvoice(t.Context(), org, period, damaged.RecalculationToken)
	require.NoError(t, err)
	run(func() bool { return true })
	recovered, err := GetOrganizationInvoice(org, period, false)
	require.NoError(t, err)
	assert.Equal(t, model.OrganizationInvoiceGenerationStatusReady, recovered.GenerationStatus)
}
