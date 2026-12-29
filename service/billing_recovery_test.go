package service

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/pkg/billingexpr"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestBillingSessionSettleUsesAtomicDurableAdjustment(t *testing.T) {
	truncate(t)
	gin.SetMode(gin.TestMode)
	previousBatchMode := common.BatchUpdateEnabled
	common.BatchUpdateEnabled = true
	t.Cleanup(func() { common.BatchUpdateEnabled = previousBatchMode })

	const userID, tokenID = 80, 80
	seedUser(t, userID, 10_000)
	seedToken(t, tokenID, userID, "sk-session-journal", 5_000)
	ctx, _ := gin.CreateTestContext(nil)
	relayInfo := &relaycommon.RelayInfo{
		RequestId: "req-session-journal", UserId: userID, TokenId: tokenID,
		TokenKey: "sk-session-journal", ForcePreConsume: true, IsPlayground: true,
		OriginModelName: "gpt-test",
		UserSetting:     dto.UserSetting{BillingPreference: "wallet_only"},
	}
	require.Nil(t, PreConsumeBilling(ctx, 1_000, relayInfo))
	require.NoError(t, relayInfo.Billing.Settle(800))
	assert.EqualValues(t, 9_200, getUserQuota(t, userID))
	assert.EqualValues(t, 5_000, getTokenRemainQuota(t, tokenID))

	// The request object and durable operation are both idempotent.
	require.NoError(t, relayInfo.Billing.Settle(800))
	assert.EqualValues(t, 9_200, getUserQuota(t, userID))
	assert.EqualValues(t, 5_000, getTokenRemainQuota(t, tokenID))
}

func TestPreConsumeRollsBackWalletWhenTokenIsInsufficient(t *testing.T) {
	truncate(t)
	gin.SetMode(gin.TestMode)
	const userID, tokenID = 88, 88
	seedUser(t, userID, 10_000)
	seedToken(t, tokenID, userID, "sk-preconsume-atomic", 500)
	ctx, _ := gin.CreateTestContext(nil)
	relayInfo := &relaycommon.RelayInfo{
		RequestId: "req-preconsume-atomic", UserId: userID, TokenId: tokenID,
		TokenKey: "sk-preconsume-atomic", ForcePreConsume: true,
		OriginModelName: "gpt-test",
		UserSetting:     dto.UserSetting{BillingPreference: "wallet_only"},
	}
	require.NotNil(t, PreConsumeBilling(ctx, 1_000, relayInfo))
	assert.EqualValues(t, 10_000, getUserQuota(t, userID))
	assert.EqualValues(t, 500, getTokenRemainQuota(t, tokenID))
}

func TestBillingSessionRefundUsesDurableAdjustment(t *testing.T) {
	truncate(t)
	gin.SetMode(gin.TestMode)
	previousBatchMode := common.BatchUpdateEnabled
	common.BatchUpdateEnabled = true
	t.Cleanup(func() { common.BatchUpdateEnabled = previousBatchMode })

	const userID = 85
	seedUser(t, userID, 10_000)
	ctx, _ := gin.CreateTestContext(nil)
	relayInfo := &relaycommon.RelayInfo{
		RequestId: "req-session-refund", UserId: userID,
		ForcePreConsume: true, IsPlayground: true,
		OriginModelName: "gpt-test",
		UserSetting:     dto.UserSetting{BillingPreference: "wallet_only"},
	}
	require.Nil(t, PreConsumeBilling(ctx, 1_000, relayInfo))
	assert.EqualValues(t, 9_000, getUserQuota(t, userID))
	relayInfo.Billing.Refund(ctx)
	assert.EqualValues(t, 10_000, getUserQuota(t, userID))
	relayInfo.Billing.Refund(ctx)
	assert.EqualValues(t, 10_000, getUserQuota(t, userID))
}

func TestBillingSessionSubscriptionRefundClosesPreConsumeRecordInSameTransaction(t *testing.T) {
	truncate(t)
	gin.SetMode(gin.TestMode)
	const userID, planID, subscriptionID = 87, 87, 87
	seedUser(t, userID, 0)
	require.NoError(t, model.DB.Create(&model.SubscriptionPlan{
		Id: planID, Title: "test", Enabled: true, TotalAmount: 10_000,
		QuotaResetPeriod: "never",
	}).Error)
	require.NoError(t, model.DB.Create(&model.UserSubscription{
		Id: subscriptionID, UserId: userID, PlanId: planID,
		AmountTotal: 10_000, Status: "active",
		StartTime: 1, EndTime: 4_102_444_800,
	}).Error)
	ctx, _ := gin.CreateTestContext(nil)
	relayInfo := &relaycommon.RelayInfo{
		RequestId: "req-subscription-refund", UserId: userID,
		ForcePreConsume: true, IsPlayground: true,
		OriginModelName: "gpt-test",
		UserSetting:     dto.UserSetting{BillingPreference: "subscription_only"},
	}
	require.Nil(t, PreConsumeBilling(ctx, 1_000, relayInfo))
	assert.EqualValues(t, 1_000, getSubscriptionUsed(t, subscriptionID))
	relayInfo.Billing.Refund(ctx)
	assert.Zero(t, getSubscriptionUsed(t, subscriptionID))
	var record model.SubscriptionPreConsumeRecord
	require.NoError(t, model.DB.Where("request_id = ?", relayInfo.RequestId).First(&record).Error)
	assert.Equal(t, "refunded", record.Status)
}

func TestOneShotChargeIsAtomicAndBypassesBatchQueue(t *testing.T) {
	truncate(t)
	previousBatchMode := common.BatchUpdateEnabled
	common.BatchUpdateEnabled = true
	t.Cleanup(func() { common.BatchUpdateEnabled = previousBatchMode })

	const userID, tokenID = 86, 86
	seedUser(t, userID, 10_000)
	seedToken(t, tokenID, userID, "sk-mj-direct", 5_000)
	info := &relaycommon.RelayInfo{
		RequestId: "req-mj-direct", UserId: userID, TokenId: tokenID,
		ChannelMeta: &relaycommon.ChannelMeta{},
	}
	ctx, _ := gin.CreateTestContext(nil)
	require.NoError(t, ApplyOneShotBillingAndRecordConsumeLog(ctx, info, "one-shot", 700, model.RecordConsumeLogParams{
		Quota: 700, TokenId: tokenID, ModelName: "test-model",
	}))
	assert.EqualValues(t, 9_300, getUserQuota(t, userID))
	assert.EqualValues(t, 4_300, getTokenRemainQuota(t, tokenID))
}

func TestTaskSubmissionPersistsTaskAndBillingFactTogether(t *testing.T) {
	truncate(t)
	const userID, tokenID, channelID = 89, 89, 89
	seedUser(t, userID, 10_000)
	seedToken(t, tokenID, userID, "sk-task-submit", 5_000)
	seedChannel(t, channelID)
	info := &relaycommon.RelayInfo{
		RequestId: "req-task-submit", UserId: userID, TokenId: tokenID,
		ChannelMeta: &relaycommon.ChannelMeta{ChannelId: channelID},
	}
	task := &model.Task{TaskID: "task-submit", UserId: userID, ChannelId: channelID, Quota: 700}
	ctx, _ := gin.CreateTestContext(nil)
	require.NoError(t, SettleTaskSubmissionBilling(ctx, info, task, 700, model.RecordConsumeLogParams{
		ChannelId: channelID, Quota: 700, TokenId: tokenID, ModelName: "test-model",
	}))
	assert.NotZero(t, task.ID)
	assert.EqualValues(t, 700, getTaskQuota(t, task.ID))
	assert.EqualValues(t, 9_300, getUserQuota(t, userID))
	assert.EqualValues(t, 4_300, getTokenRemainQuota(t, tokenID))
	var logCount int64
	require.NoError(t, model.LOG_DB.Model(&model.Log{}).Where("billing_operation_id = ?", "settle:req-task-submit").Count(&logCount).Error)
	assert.EqualValues(t, 1, logCount)
}

func TestBillingRecoveryWritesMissingLogWithoutChargingAgain(t *testing.T) {
	truncate(t)
	previousRate := operation_setting.USDExchangeRate
	t.Cleanup(func() { operation_setting.USDExchangeRate = previousRate })
	operation_setting.USDExchangeRate = 8
	const userID, tokenID = 90, 90
	seedUser(t, userID, 10_000)
	seedToken(t, tokenID, userID, "sk-log-recovery", 5_000)
	info := &relaycommon.RelayInfo{
		RequestId: "req-log-recovery", UserId: userID, TokenId: tokenID,
		ChannelMeta:           &relaycommon.ChannelMeta{},
		TieredBillingSnapshot: &billingexpr.BillingSnapshot{CNYExchangeRate: 7.3, QuotaPerUnit: 500_000},
	}
	ctx, _ := gin.CreateTestContext(nil)
	workingLogDB := model.LOG_DB
	brokenLogDB, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	model.LOG_DB = brokenLogDB
	t.Cleanup(func() { model.LOG_DB = workingLogDB })

	err = ApplyOneShotBillingAndRecordConsumeLog(ctx, info, "log-recovery", 700, model.RecordConsumeLogParams{
		Quota: 700, TokenId: tokenID, ModelName: "test-model",
	})
	require.Error(t, err)
	assert.EqualValues(t, 9_300, getUserQuota(t, userID))

	model.LOG_DB = workingLogDB
	operation_setting.USDExchangeRate = 9
	assert.Equal(t, 1, SweepPendingTaskSettlements(context.Background()))
	assert.EqualValues(t, 9_300, getUserQuota(t, userID))
	var log model.Log
	require.NoError(t, model.LOG_DB.Where("billing_operation_id = ?", "log-recovery:req-log-recovery").First(&log).Error)
	historical := model.LogMoneySnapshot(log.Other)
	require.NotNil(t, historical)
	assert.Equal(t, "7.3", historical.ExchangeRate)
	assert.Equal(t, "0.01022000", historical.Amount)
	// Old persisted payloads lack a source; the journal still knows the actual
	// funding path, and replay must use it without applying money again.
	payload, err := common.Marshal(model.RecordTaskBillingLogParams{UserId: userID, LogType: model.LogTypeRefund, Quota: 7, Other: model.NewLogOther()})
	require.NoError(t, err)
	journal := &model.TaskSettlementJournal{RequestId: "legacy-subscription-log", UserId: userID, BillingSource: BillingSourceSubscription, Applied: true, LogPayload: string(payload)}
	require.NoError(t, model.DB.Create(journal).Error)
	require.NoError(t, completeTaskSettlementJournalLog(journal, false))
	var replayed model.Log
	require.NoError(t, model.LOG_DB.Where("billing_operation_id = ?", journal.RequestId).First(&replayed).Error)
	assert.Equal(t, BillingSourceSubscription, replayed.BillingSource)
	assert.EqualValues(t, 9_300, getUserQuota(t, userID))
	require.NoError(t, completeTaskSettlementJournalLog(journal, false))

}

func TestSweepPendingTaskSettlementsUsesSameAtomicApplyPath(t *testing.T) {
	truncate(t)
	ctx := context.Background()
	const userID, tokenID = 81, 81
	seedUser(t, userID, 800)
	seedToken(t, tokenID, userID, "sk-recover", 500)
	_, err := model.EnsureTaskSettlementJournal(&model.TaskSettlementJournal{
		RequestId: "settle:req-recover", Operation: model.TaskSettlementOperationSettle,
		ExpectedQuota: 1_000, FinalQuota: 700, Delta: -300,
		UserId: userID, TokenId: tokenID, BillingSource: BillingSourceWallet,
		ApplyToken: true, LogDone: true,
	})
	require.NoError(t, err)

	assert.Equal(t, 1, SweepPendingTaskSettlements(ctx))
	assert.EqualValues(t, 1_100, getUserQuota(t, userID))
	assert.EqualValues(t, 800, getTokenRemainQuota(t, tokenID))
	pending, err := model.ListPendingTaskSettlementJournals(10)
	require.NoError(t, err)
	assert.Empty(t, pending)
	assert.Equal(t, 0, SweepPendingTaskSettlements(ctx))
}

func TestSweepQueuesWalletReminderForRecoveredSettlement(t *testing.T) {
	truncate(t)
	previous := common.QuotaRemindEnabled
	common.QuotaRemindEnabled = true
	t.Cleanup(func() { common.QuotaRemindEnabled = previous })
	const userID = 92
	seedUser(t, userID, 12_000)
	require.NoError(t, model.DB.Model(&model.User{}).Where("id = ?", userID).
		Update("setting", `{"quota_warning_mode":"custom","quota_warning_threshold":10000}`).Error)
	_, err := model.EnsureTaskSettlementJournal(&model.TaskSettlementJournal{
		RequestId: "settle:recover-wallet-reminder", Operation: model.TaskSettlementOperationSettle,
		FinalQuota: 3_000, Delta: 3_000, UserId: userID, BillingSource: BillingSourceWallet, LogDone: true,
	})
	require.NoError(t, err)

	assert.Equal(t, 1, SweepPendingTaskSettlements(t.Context()))
	assert.EqualValues(t, 9_000, getUserQuota(t, userID))
	due, err := model.ListDueWalletReminders(t.Context(), time.Now(), 10)
	require.NoError(t, err)
	require.Len(t, due, 1)
	assert.EqualValues(t, 10_000, due[0].PendingThreshold)
	claimed, err := model.ClaimWalletReminder(t.Context(), due[0], time.Now())
	require.NoError(t, err)
	require.True(t, claimed)
	assert.Zero(t, SweepPendingTaskSettlements(t.Context()))
	due, err = model.ListDueWalletReminders(t.Context(), time.Now(), 10)
	require.NoError(t, err)
	assert.Empty(t, due)
}

func TestSweepKeepsAtomicJournalWhenFundingCannotApply(t *testing.T) {
	truncate(t)
	ctx := context.Background()
	const userID = 82
	seedUser(t, userID, 800)
	_, err := model.EnsureTaskSettlementJournal(&model.TaskSettlementJournal{
		RequestId: "settle:req-broken", Operation: model.TaskSettlementOperationSettle,
		ExpectedQuota: 1_000, FinalQuota: 500, Delta: -500,
		UserId: userID, BillingSource: BillingSourceSubscription,
		SubscriptionId: 9999, LogDone: true,
	})
	require.NoError(t, err)

	assert.Zero(t, SweepPendingTaskSettlements(ctx))
	assert.EqualValues(t, 800, getUserQuota(t, userID))
	pending, err := model.ListPendingTaskSettlementJournals(10)
	require.NoError(t, err)
	require.Len(t, pending, 1)
	assert.False(t, pending[0].Applied)
}

func TestRefundTaskQuotaIsIdempotentAfterCompletedJournalCleanup(t *testing.T) {
	truncate(t)
	ctx := context.Background()
	const userID, channelID = 83, 83
	const initialQuota, preConsumed = 10_000, 1_200
	seedUser(t, userID, initialQuota)
	seedChannel(t, channelID)
	task := makeTask(userID, channelID, preConsumed, 0, BillingSourceWallet, 0)
	require.NoError(t, model.DB.Create(task).Error)
	require.NoError(t, model.DB.Create(&model.OrganizationMember{OrganizationId: 883, UserId: userID, JoinedAt: 1}).Error)
	t.Cleanup(func() {
		require.NoError(t, model.DB.Where("organization_id = ?", 883).Delete(&model.OrganizationMember{}).Error)
	})

	// Missing invoice storage must not block confirmation, funding, delivery,
	// or the idempotent retry after the temporary journal is gone.
	const name = "billing_test_invoice_unavailable"
	unavailable := func(tx *gorm.DB) {
		if strings.HasPrefix(tx.Statement.Table, "organization_invoice_") {
			tx.AddError(errors.New("invoice storage unavailable"))
		}
	}
	callbacks := model.DB.Callback()
	require.NoError(t, callbacks.Query().Before("gorm:query").Register(name, unavailable))
	t.Cleanup(func() { require.NoError(t, callbacks.Query().Remove(name)) })
	require.NoError(t, callbacks.Create().Before("gorm:create").Register(name, unavailable))
	t.Cleanup(func() { require.NoError(t, callbacks.Create().Remove(name)) })
	require.NoError(t, callbacks.Update().Before("gorm:update").Register(name, unavailable))
	t.Cleanup(func() { require.NoError(t, callbacks.Update().Remove(name)) })

	assert.True(t, RefundTaskQuota(ctx, task, "first attempt"))
	assert.EqualValues(t, initialQuota+preConsumed, getUserQuota(t, userID))
	assert.Zero(t, getTaskQuota(t, task.ID))

	stale := *task
	stale.Quota = preConsumed
	assert.True(t, RefundTaskQuota(ctx, &stale, "stale retry"))
	assert.EqualValues(t, initialQuota+preConsumed, getUserQuota(t, userID))
	assert.Zero(t, getTaskQuota(t, task.ID))
	var delivered int64
	require.NoError(t, model.LOG_DB.Model(&model.Log{}).Where("user_id = ? AND type = ?", userID, model.LogTypeRefund).Count(&delivered).Error)
	assert.EqualValues(t, 1, delivered)
}

func TestSweepPendingRefundsCoversMidjourneyPollingDeadCorner(t *testing.T) {
	truncate(t)
	ctx := context.Background()
	const userID, tokenID = 84, 84
	const initialQuota, tokenRemain, preConsumed = 10_000, 5_000, 900
	seedUser(t, userID, initialQuota)
	seedToken(t, tokenID, userID, "sk-mj-sweep", tokenRemain)
	task := &model.Midjourney{
		UserId: userID, MjId: "mj_dead_corner", Action: "IMAGINE", ChannelId: 1,
		Status: "FAILURE", Progress: "100%", Quota: preConsumed, Group: "default",
		TokenId:     tokenID,
		PrivateData: model.TaskPrivateData{BillingSource: BillingSourceWallet, TokenId: tokenID},
	}
	require.NoError(t, model.DB.Create(task).Error)

	assert.Equal(t, 1, SweepPendingRefunds(ctx))
	assert.EqualValues(t, initialQuota+preConsumed, getUserQuota(t, userID))
	assert.EqualValues(t, tokenRemain+preConsumed, getTokenRemainQuota(t, tokenID))
	assert.Zero(t, SweepPendingRefunds(ctx))
}
