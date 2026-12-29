package service

import (
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGetOrganizationInvoiceBlockedBuildCanBeRecalculated(t *testing.T) {
	truncate(t)
	const org = 7102
	require.NoError(t, model.DB.Create(&model.Organization{Id: org, Name: "blocked invoice", CreatedAt: 1}).Error)
	today := model.BillingCalendarDay(time.Now())
	for _, day := range []time.Time{today.AddDate(0, -2, 0), today} {
		period := invoiceCalendarPeriod(day, day)
		row, _, err := model.RegisterOrganizationInvoiceSummary(org, period, false, common.GetTimestamp())
		require.NoError(t, err)
		require.NoError(t, model.DB.Model(&row).Updates(map[string]any{
			"status": model.OrganizationInvoiceSummaryStatusFailed, "stage": model.OrganizationInvoiceStageSource,
			"stats_retry_revision": row.Revision, "stats_retry_blocked": true, "stats_no_progress": 8,
			"failure_kind": model.OrganizationInvoiceFailureKindTransient, "stats_retry_reason": "deadline",
		}).Error)

		failed, err := GetOrganizationInvoice(org, period, false)
		require.NoError(t, err)
		require.Equal(t, "failed", failed.GenerationStatus)
		assert.Equal(t, "deadline", failed.FailureReason)
		require.NotEmpty(t, failed.RecalculationToken)
		assert.Empty(t, failed.Accounts)
		assert.Nil(t, failed.Export)
		require.NotNil(t, failed.Build)
		assert.Equal(t, "failed", failed.Build.Status)
		assert.Equal(t, "source", failed.Build.Stage)

		restarted, err := RecalculateOrganizationInvoice(t.Context(), org, period, failed.RecalculationToken)
		require.NoError(t, err)
		assert.Equal(t, "generating", restarted.GenerationStatus)
		assert.NotEqual(t, failed.RecalculationToken, restarted.RecalculationToken)
		current, err := model.LookupOrganizationInvoiceSummary(org, period, false)
		require.NoError(t, err)
		require.NotNil(t, current)
		assert.Equal(t, row.Revision+1, current.Revision)
	}
}

func TestGetOrganizationInvoiceRejectsFutureMonth(t *testing.T) {
	truncate(t)
	startInvoiceTestRunner(t)
	require.NoError(t, model.DB.Create(&model.Organization{
		Id:     7101,
		Name:   "future invoice test",
		Status: model.OrganizationStatusEnabled,
	}).Error)
	period, err := model.NewOrganizationInvoicePeriod("2099-01-01", "2099-01-31", time.Now())
	require.NoError(t, err)

	_, err = GetOrganizationInvoice(7101, period, false)
	require.Error(t, err)
	assert.ErrorContains(t, err, "cannot start in the future")
	var count int64
	require.NoError(t, model.DB.Model(&model.OrganizationInvoicePeriodSummary{}).Where("organization_id = ?", 7101).Count(&count).Error)
	assert.Zero(t, count)
}

func TestGetOrganizationInvoiceBuildsMissingSummaryInBackgroundAndIncludesNoUsageAccount(t *testing.T) {
	truncate(t)
	previousQuotaPerUnit := common.QuotaPerUnit
	common.QuotaPerUnit = 500_000
	t.Cleanup(func() {
		common.QuotaPerUnit = previousQuotaPerUnit
	})
	startInvoiceTestRunner(t)
	now := model.BillingCalendarDay(time.Now()).AddDate(0, 0, -1)
	monthStart := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location())
	const organizationId = 7001
	const userId = 7002
	require.NoError(t, model.DB.Create(&model.User{
		Id:        userId,
		CreatedAt: 1,
		Username:  "funded-without-usage",
		Status:    common.UserStatusEnabled,
	}).Error)
	require.NoError(t, model.DB.Create(&model.Organization{
		Id:     organizationId,
		Name:   "invoice summary test",
		Status: model.OrganizationStatusEnabled,
	}).Error)
	require.NoError(t, model.DB.Create(&model.OrganizationMember{
		OrganizationId: organizationId,
		UserId:         userId,
		Role:           model.OrganizationRoleMember,
		JoinedAt:       monthStart.Unix(),
	}).Error)
	period, err := model.NewOrganizationInvoicePeriod(
		monthStart.Format("2006-01-02"),
		monthStart.Format("2006-01-02"),
		time.Now())
	require.NoError(t, err)
	require.NoError(t, model.LOG_DB.Create(&[]model.Log{
		{
			Id:        7003,
			UserId:    userId,
			CreatedAt: period.StartTimestamp - 7200,
			Type:      model.LogTypeManage,
			Content:   "管理员增加用户额度 ＄3.000000 额度",
			Other:     `{"admin_info":{"admin_id":1}}`,
		},
		{
			Id:            7004,
			UserId:        userId,
			CreatedAt:     period.StartTimestamp - 3600,
			Type:          model.LogTypeConsume,
			Quota:         250_000,
			BillingSource: "wallet",
		},
		{
			Id:        7005,
			UserId:    1,
			CreatedAt: period.StartTimestamp + 3600,
			Type:      model.LogTypeManage,
			Other:     `{"admin_info":{"admin_id":1},"op":{"action":"user.quota_add","params":{"quota":"＄4.000000 额度","target_user_id":7002}}}`,
		},
	}).Error)
	require.NoError(t, model.DB.Model(&model.User{}).Where("id = ?", userId).Update("quota", int64(3_250_000)).Error)

	invoice, err := GetOrganizationInvoice(organizationId, period, false)
	require.NoError(t, err)
	require.Equal(t, model.OrganizationInvoiceGenerationStatusUnavailable, invoice.GenerationStatus)
	require.NoError(t, model.LOG_DB.Create(&model.Log{UserId: 1, Type: model.LogTypeConsume, CreatedAt: period.EndTimestamp + 1}).Error)
	invoice, err = RecalculateOrganizationInvoice(t.Context(), organizationId, period, invoice.RecalculationToken)
	require.NoError(t, err)
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
		invoice, err = GetOrganizationInvoice(organizationId, period, false)
		require.NoError(t, err)
		if invoice.GenerationStatus == model.OrganizationInvoiceGenerationStatusReady {
			break
		}
	}
	require.Equal(t, model.OrganizationInvoiceGenerationStatusReady, invoice.GenerationStatus)
	require.Len(t, invoice.Accounts, 1)
	assert.Equal(t, userId, invoice.Accounts[0].UserId)
	assert.Zero(t, invoice.Accounts[0].GrossQuota)
	assert.Equal(t, "2.5000000000", invoice.Accounts[0].Financials.OpeningBalanceAmountUSD)
	assert.Equal(t, "4.0000000000", invoice.Accounts[0].Financials.TotalInflowAmountUSD)
	assert.Equal(t, "derived", invoice.Accounts[0].Financials.ReconciliationStatus)
	assert.Nil(t, invoice.Accounts[0].Financials.ReconciliationDifferenceAmountUSD)
	baseline, err := model.GetOrganizationInvoiceBaseline(organizationId)
	require.NoError(t, err)
	assert.Equal(t, now.Year()*100+int(now.Month()), baseline.StartMonth)
	var accountBaseline model.OrganizationInvoiceAccountBaseline
	require.NoError(t, model.DB.Where("organization_id = ? AND user_id = ?", organizationId, userId).First(&accountBaseline).Error)
	assert.Equal(t, int64(1_250_000), accountBaseline.OpeningQuota)

	require.NoError(t, model.DB.Model(&model.User{}).Where("id = ?", userId).Update("quota", 500_000).Error)
	invoice, err = GetOrganizationInvoice(organizationId, period, false)
	require.NoError(t, err)
	require.Equal(t, model.OrganizationInvoiceGenerationStatusReady, invoice.GenerationStatus)
	assert.Empty(t, invoice.Accounts[0].Financials.CurrentBalanceAmountUSD)
	assert.Equal(t, "6.5000000000", invoice.Accounts[0].Financials.ClosingBalanceAmountUSD)
}

func TestGetOrganizationInvoicePublishesConsumptionWithIndependentWalletWarning(t *testing.T) {
	truncate(t)
	startInvoiceTestRunner(t)
	const organizationId = 7201
	const userId = 7202
	require.NoError(t, model.DB.Create(&model.User{
		Id:        userId,
		Username:  "incomplete-invoice",
		Status:    common.UserStatusEnabled,
		InviterId: 99,
		CreatedAt: time.Now().Unix(),
	}).Error)
	require.NoError(t, model.DB.Create(&model.Organization{
		Id:     organizationId,
		Name:   "incomplete invoice test",
		Status: model.OrganizationStatusEnabled,
	}).Error)
	require.NoError(t, model.DB.Create(&model.OrganizationMember{
		OrganizationId: organizationId,
		UserId:         userId,
		Role:           model.OrganizationRoleMember,
		JoinedAt:       1,
		BillingStartAt: 1,
	}).Error)
	now := model.BillingCalendarDay(time.Now()).AddDate(0, 0, -1)
	monthStart := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location())
	period, err := model.NewOrganizationInvoicePeriod(
		monthStart.Format("2006-01-02"),
		monthStart.Format("2006-01-02"),
		time.Now())
	require.NoError(t, err)

	invoice, err := GetOrganizationInvoice(organizationId, period, false)
	require.NoError(t, err)
	require.Equal(t, model.OrganizationInvoiceGenerationStatusUnavailable, invoice.GenerationStatus)
	require.NoError(t, model.LOG_DB.Create(&model.Log{UserId: 1, Type: model.LogTypeConsume, CreatedAt: period.EndTimestamp + 1}).Error)
	_, err = RecalculateOrganizationInvoice(t.Context(), organizationId, period, invoice.RecalculationToken)
	require.NoError(t, err)
	waitForOrganizationInvoiceSummaries(t, organizationId, map[string]model.OrganizationInvoiceSummaryStatus{period.StartDate: model.OrganizationInvoiceSummaryStatusReady})
	invoice, err = GetOrganizationInvoice(organizationId, period, false)
	require.NoError(t, err)
	assert.Equal(t, "complete", invoice.ExpenseCoverage.Status)
	assert.Equal(t, "incomplete", invoice.Accounts[0].Financials.ReconciliationStatus)
	assert.Nil(t, invoice.Accounts[0].Financials.ReconciliationDifferenceAmountUSD)

	var summary model.OrganizationInvoicePeriodSummary
	require.NoError(t, model.DB.Where(
		"organization_id = ? AND calculation_version = ?",
		organizationId,
		model.OrganizationInvoiceSummaryCalculationVersion,
	).First(&summary).Error)
	assert.Equal(t, model.OrganizationInvoiceSummaryStatusReady, summary.Status)
	assert.NotEmpty(t, summary.Payload)
}

func TestGetOrganizationInvoiceRebuildsInconsistentPublication(t *testing.T) {
	for _, scenario := range []string{"missing total", "missing zero-usage dimensions", "missing cross-tab quota", "inconsistent model total"} {
		t.Run(scenario, func(t *testing.T) {
			truncate(t)
			const orgID, userID = 7081, 7082
			t.Cleanup(func() {
				require.NoError(t, model.LOG_DB.Where("user_id = ?", userID).Delete(&model.Log{}).Error)
			})
			require.NoError(t, model.DB.Create(&model.Organization{
				Id: orgID, Name: "invoice publication recovery", Status: model.OrganizationStatusEnabled,
			}).Error)
			require.NoError(t, model.DB.Create(&model.User{
				Id: userID, CreatedAt: 1, Username: "invoice-recovery", Status: common.UserStatusEnabled,
			}).Error)
			require.NoError(t, model.DB.Create(&model.OrganizationMember{
				OrganizationId: orgID, UserId: userID, Role: model.OrganizationRoleMember, JoinedAt: 1, BillingStartAt: 1,
			}).Error)
			period, err := model.NewOrganizationInvoicePeriod("2026-09-01", "2026-09-01", time.Now())
			require.NoError(t, err)
			require.NoError(t, model.LOG_DB.Create(&model.Log{
				UserId: userID, CreatedAt: period.StartTimestamp + 1, Type: model.LogTypeConsume, ModelName: "gpt-4o", Quota: 80,
			}).Error)
			initial, pending, err := model.RegisterOrganizationInvoiceSummary(orgID, period, false, common.GetTimestamp())
			require.NoError(t, err)
			require.True(t, pending)
			require.NoError(t, model.RunOrganizationInvoiceMonthlyBuild(t.Context(), &model.OrganizationInvoiceBuildItem{Summary: initial, Period: period}))
			ready, err := model.LookupOrganizationInvoiceSummary(orgID, period, true)
			require.NoError(t, err)
			require.NotNil(t, ready)
			var stored map[string]any
			day, err := model.DecodeOrganizationInvoiceSummary(*ready)
			require.NoError(t, err)
			raw, err := common.Marshal(day)
			require.NoError(t, err)
			require.NoError(t, common.Unmarshal(raw, &stored))
			switch scenario {
			case "missing total":
				delete(stored, "gross_total_quota")
			case "missing zero-usage dimensions":
				stored["gross_total_quota"] = 0
				delete(stored, "accounts")
				delete(stored, "category_rows")
				delete(stored, "model_rows")
			case "missing cross-tab quota":
				category := stored["category_rows"].([]any)[0].(map[string]any)
				cell := category["account_amounts"].([]any)[0].(map[string]any)
				delete(cell, "gross_quota")
			case "inconsistent model total":
				modelRow := stored["model_rows"].([]any)[0].(map[string]any)
				modelRow["gross_quota"] = 0
			}
			payload, err := common.Marshal(stored)
			require.NoError(t, err)
			require.NoError(t, model.DB.Model(ready).UpdateColumns(map[string]any{"payload": payload, "wallet_build_version": 1}).Error)
			_, err = model.MigrateOrganizationInvoiceDays(t.Context())
			require.Error(t, err, "invalid legacy facts must not be published")

			invoice, err := GetOrganizationInvoice(orgID, period, false)
			require.NoError(t, err)
			require.Equal(t, model.OrganizationInvoiceGenerationStatusFailed, invoice.GenerationStatus)
			assert.Equal(t, model.OrganizationInvoiceFailureKindData, invoice.FailureReason)
			missing, err := model.ClaimNextOrganizationInvoiceBuild(t.Context(), 0)
			require.NoError(t, err)
			require.Nil(t, missing, "a read must never repair a damaged publication")
			_, err = RecalculateOrganizationInvoice(t.Context(), orgID, period, invoice.RecalculationToken)
			require.NoError(t, err)
			next, err := model.ClaimNextOrganizationInvoiceBuild(t.Context(), 0)
			require.NoError(t, err)
			require.NotNil(t, next)
			assert.Equal(t, ready.Revision+1, next.Summary.Revision)
			require.NoError(t, model.RunOrganizationInvoiceMonthlyBuild(t.Context(), next))
			invoice, err = GetOrganizationInvoice(orgID, period, false)
			require.NoError(t, err)
			assert.Equal(t, model.OrganizationInvoiceGenerationStatusReady, invoice.GenerationStatus)
			assert.Equal(t, int64(80), invoice.GrossTotalQuota)
			require.Len(t, invoice.Accounts, 1)
			require.Len(t, invoice.CategoryRows, 1)
			require.Len(t, invoice.ModelRows, 1)
			assert.Equal(t, invoice.GrossTotalQuota, invoice.Accounts[0].GrossQuota)
			assert.Equal(t, invoice.GrossTotalQuota, invoice.CategoryRows[0].GrossQuota)
			assert.Equal(t, invoice.GrossTotalQuota, invoice.ModelRows[0].GrossQuota)
		})
	}
}

func TestOrganizationInvoiceDailyCoverageAndExplicitRecalculation(t *testing.T) {
	truncate(t)
	const org = 7821
	require.NoError(t, model.DB.Create(&model.Organization{Id: org, Name: "daily coverage", CreatedAt: 1}).Error)
	period := mustOrganizationInvoicePeriod(t, "2026-03-30", "2026-04-03")
	days, err := model.OrganizationInvoiceDays(period)
	require.NoError(t, err)
	invoice, err := GetOrganizationInvoice(org, period, false)
	require.NoError(t, err)
	assert.Equal(t, "none", invoice.Coverage.Status)
	assert.Equal(t, "unavailable", invoice.GenerationStatus)
	assert.Nil(t, invoice.Build)
	emptyToken := invoice.RecalculationToken
	for _, i := range []int{0, 2, 3} {
		day := days[i]
		row, _, err := model.RegisterOrganizationInvoiceSummary(org, day, false, common.GetTimestamp())
		require.NoError(t, err)
		inv := &model.OrganizationInvoice{
			Period: day, CoveragePeriod: day, SourceAsOf: day.EndTimestamp, Revision: row.Revision, GenerationStatus: "ready",
			Accounts: []model.OrganizationInvoiceAccount{}, CategoryRows: []model.OrganizationInvoiceCategoryRow{}, ModelRows: []model.OrganizationInvoiceModelRow{},
			ExpenseCoverage: model.OrganizationInvoiceExpenseCoverage{Status: "complete"},
		}
		require.NoError(t, model.CompleteOrganizationInvoiceSummaryWithMetrics(row, inv, ""))
	}
	_, err = RecalculateOrganizationInvoice(t.Context(), org, period, emptyToken)
	require.ErrorIs(t, err, model.ErrOrganizationInvoiceBuildSuperseded)
	invoice, err = GetOrganizationInvoice(org, period, false)
	require.NoError(t, err)
	require.True(t, invoice.Partial())
	assert.Zero(t, invoice.GrossTotalQuota, "published zero is known")
	assert.Equal(t, [][2]string{{"2026-03-30", "2026-03-30"}, {"2026-04-01", "2026-04-02"}}, invoice.Coverage.CoveredIntervals)
	assert.Equal(t, [][2]string{{"2026-03-31", "2026-03-31"}, {"2026-04-03", "2026-04-03"}}, invoice.Coverage.MissingIntervals)
	assert.Equal(t, days[3].EndTimestamp, invoice.Coverage.AsOf)
	assert.False(t, invoice.EligibleForOfficialIssue(common.GetTimestamp()))
	progress, err := GetOrganizationInvoiceProgress(t.Context(), org, period)
	require.NoError(t, err)
	assert.False(t, progress.Generating)
	assert.Equal(t, invoice.ProgressVersion, progress.Version)
	refreshed, err := RecalculateOrganizationInvoice(t.Context(), org, period, invoice.RecalculationToken)
	require.NoError(t, err)
	require.True(t, refreshed.Partial())
	assert.True(t, refreshed.PreviousPublication)
	require.NotNil(t, refreshed.Build)
	var jobs int64
	require.NoError(t, model.DB.Model(&model.OrganizationInvoicePeriodSummary{}).Where("organization_id = ? AND status = ?", org, model.OrganizationInvoiceSummaryStatusBuilding).Count(&jobs).Error)
	assert.EqualValues(t, 5, jobs)
}

func TestOrganizationInvoiceRestoredSourceCutoff(t *testing.T) {
	truncate(t)
	today := model.BillingCalendarDay(time.Now())
	now := today.Add(10 * time.Hour)
	last := today.AddDate(0, 0, -9)
	require.NoError(t, model.LOG_DB.Create(&model.Log{UserId: 7812, Type: model.LogTypeConsume, CreatedAt: last.Add(time.Hour).Unix()}).Error)
	through, err := model.OrganizationInvoiceSourceThrough(t.Context(), now)
	require.NoError(t, err)
	assert.Equal(t, last.Unix()-1, through)
	period := invoiceCalendarPeriod(last, last)
	const org = 7813
	require.NoError(t, model.DB.Create(&model.Organization{Id: org, Name: "restored", CreatedAt: 1}).Error)
	row, _, err := model.RegisterOrganizationInvoiceSummary(org, period, false, now.Unix())
	require.NoError(t, err)
	published, yielded := runOrganizationInvoiceBuildItem(t.Context(), &model.OrganizationInvoiceBuildItem{Summary: row, Period: period})
	assert.False(t, published)
	assert.False(t, yielded)
	invoice, err := GetOrganizationInvoice(org, period, false)
	require.NoError(t, err)
	assert.Equal(t, "none", invoice.Coverage.Status)
	assert.Equal(t, "unavailable", invoice.GenerationStatus)
	assert.Nil(t, invoice.Build)
}
