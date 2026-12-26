package controller

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/QuantumNous/new-api/setting/ratio_setting"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestChannelTestTaskBillsOnlyTheManualOperator(t *testing.T) {
	db := modelManagementDB(t, "sqlite", "")
	migrateChannelTestBilling(t, db)
	previousUnit, previousInterval, previousLogging := common.QuotaPerUnit, common.RequestInterval, common.LogConsumeEnabled
	common.QuotaPerUnit, common.RequestInterval, common.LogConsumeEnabled = 500_000, 0, true
	t.Cleanup(func() {
		common.QuotaPerUnit, common.RequestInterval, common.LogConsumeEnabled = previousUnit, previousInterval, previousLogging
	})
	require.NoError(t, ratio_setting.UpdateModelPriceByJSONString(`{"bulk-test-chat":1}`))
	service.InitHttpClient()
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, `{"model":"bulk-test-chat","choices":[{"message":{"content":"hi"}}],"usage":{"prompt_tokens":12,"completion_tokens":3,"total_tokens":15}}`)
	}))
	defer server.Close()
	channel := model.Channel{Type: constant.ChannelTypeOpenAI, Models: "bulk-test-chat", Key: "test", BaseURL: &server.URL,
		Status: common.ChannelStatusEnabled, TestTime: 42, ResponseTime: 123}
	require.NoError(t, db.Create(&channel).Error)
	root := model.User{Username: "probe-root", AffCode: "probe", Role: common.RoleRootUser, Status: common.UserStatusEnabled,
		Group: "default", Setting: `{"channel_notify_enabled":false}`, Quota: 1_000_000}
	operator := model.User{Username: "operator", AffCode: "operator", Role: common.RoleRootUser, Status: common.UserStatusEnabled,
		Group: "default", Setting: root.Setting}
	require.NoError(t, db.Create(&root).Error)
	require.NoError(t, db.Create(&operator).Error)

	enqueue := func(actorID int, status int) {
		t.Helper()
		recorder := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(recorder)
		c.Set("id", actorID)
		c.Request = httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/channel/test?actor_id=%d", root.Id), nil)
		TestAllChannels(c)
		require.Equal(t, status, recorder.Code, recorder.Body.String())
	}
	run := func(want model.SystemTaskStatus) *model.SystemTask {
		t.Helper()
		task, err := model.GetActiveSystemTask(model.SystemTaskTypeChannelTest)
		require.NoError(t, err)
		require.NotNil(t, task)
		claimed, ok, err := model.ClaimSystemTask(task.ID, task.Type, "test-runner", common.GetTimestamp()+60)
		require.NoError(t, err)
		require.True(t, ok)
		channelTestHandler{}.Run(t.Context(), claimed, "test-runner")
		finished, err := model.GetSystemTaskByTaskID(task.TaskID)
		require.NoError(t, err)
		require.Equal(t, want, finished.Status, finished.Error)
		return finished
	}

	enqueue(0, http.StatusUnauthorized)
	// Already queued by the old GET endpoint, before paid tests were introduced.
	_, err := model.CreateSystemTask(model.SystemTaskTypeChannelTest, channelTestTaskPayload{
		ActorID: root.Id, Mode: operation_setting.ChannelTestModeScheduledAll, Notify: true,
	}, nil)
	require.NoError(t, err)
	run(model.SystemTaskStatusFailed)
	enqueue(operator.Id, http.StatusOK)
	require.NoError(t, db.Model(&operator).Update("status", common.UserStatusDisabled).Error)
	run(model.SystemTaskStatusFailed)
	require.NoError(t, db.Model(&operator).Update("status", common.UserStatusEnabled).Error)

	// Insufficient funds must not trigger a request or change channel health.
	enqueue(operator.Id, http.StatusOK)
	failed := run(model.SystemTaskStatusSucceeded)
	var summary channelTestSummary
	require.NoError(t, common.UnmarshalJsonStr(failed.Result, &summary))
	assert.Equal(t, channelTestSummary{Tested: 1, Failed: 1}, summary)
	var after model.Channel
	require.NoError(t, db.First(&after, channel.Id).Error)
	assert.Equal(t, channel.Status, after.Status)
	assert.Equal(t, channel.TestTime, after.TestTime)
	assert.Equal(t, channel.ResponseTime, after.ResponseTime)
	require.Zero(t, calls.Load())

	require.NoError(t, db.Model(&operator).Update("quota", 1_000_000).Error)
	enqueue(operator.Id, http.StatusOK)
	run(model.SystemTaskStatusSucceeded)
	require.EqualValues(t, 1, calls.Load())
	_, err = model.CreateSystemTask(model.SystemTaskTypeChannelTest, channelTestTaskPayload{Mode: operation_setting.ChannelTestModeScheduledAll}, nil)
	require.NoError(t, err)
	run(model.SystemTaskStatusSucceeded)
	assert.EqualValues(t, 2, calls.Load())
	require.NoError(t, db.First(&operator, operator.Id).Error)
	require.NoError(t, db.First(&root, root.Id).Error)
	assert.EqualValues(t, 500_000, operator.Quota)
	assert.EqualValues(t, 1_000_000, root.Quota)
	var logs []model.Log
	require.NoError(t, model.LOG_DB.Order("id").Find(&logs).Error)
	require.Len(t, logs, 2, "manual balance failure and success only")
	assert.Equal(t, model.LogTypeError, logs[0].Type)
	assert.Equal(t, model.LogTypeConsume, logs[1].Type)
	assert.Equal(t, 500_000, logs[1].Quota)
	for _, log := range logs {
		assert.Equal(t, operator.Id, log.UserId)
		assert.Contains(t, log.Other, `"channel_test":true`)
	}
}

func TestSystemTaskListFiltersAndPaginationResponse(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	previousDB := model.DB
	model.DB = db
	t.Cleanup(func() {
		model.DB = previousDB
		require.NoError(t, sqlDB.Close())
	})
	require.NoError(t, db.AutoMigrate(&model.SystemTask{}))
	require.NoError(t, db.Create(&[]model.SystemTask{
		{TaskID: "older", Type: model.SystemTaskTypeModelUpdate, Status: model.SystemTaskStatusFailed},
		{TaskID: "newer", Type: model.SystemTaskTypeModelUpdate, Status: model.SystemTaskStatusFailed},
		{TaskID: "other-status", Type: model.SystemTaskTypeModelUpdate, Status: model.SystemTaskStatusSucceeded},
		{TaskID: "other-type", Type: model.SystemTaskTypeChannelTest, Status: model.SystemTaskStatusFailed},
	}).Error)
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/system-task/list?scope=history&type=model_update&status=failed&offset=1&limit=1", nil)
	ListSystemTasks(c)
	require.Equal(t, http.StatusOK, recorder.Code)
	var response struct {
		Success bool                       `json:"success"`
		Total   int64                      `json:"total"`
		Data    []model.SystemTaskResponse `json:"data"`
	}
	require.NoError(t, common.Unmarshal(recorder.Body.Bytes(), &response))
	assert.True(t, response.Success)
	assert.EqualValues(t, 2, response.Total)
	require.Len(t, response.Data, 1)
	assert.Equal(t, "older", response.Data[0].TaskID)
}

func TestSystemTaskInvalidFiltersAreRejected(t *testing.T) {
	for _, tc := range []struct {
		query   string
		handler gin.HandlerFunc
	}{
		{"?scope=invalid", ListSystemTasks},
		{"?status=unknown", ListSystemTasks},
		{"?offset=-1", ListSystemTasks},
		{"?limit=invalid", ListSystemTasks},
		{"?status=unknown", DeleteSystemTaskHistory},
		{"?scope=invalid", DeleteSystemTaskHistory},
	} {
		t.Run(tc.query, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(recorder)
			c.Request = httptest.NewRequest(http.MethodGet, "/"+tc.query, nil)
			tc.handler(c)
			assert.Equal(t, http.StatusBadRequest, recorder.Code)
			assert.JSONEq(t, `{"success":false,"message":"invalid system task filters"}`, recorder.Body.String())
		})
	}
}
