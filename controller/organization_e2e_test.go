package controller

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/middleware"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

type organizationE2EFixture struct {
	Organization organizationE2EOrganization `json:"organization"`
	Users        []organizationE2EUser       `json:"users"`
	Members      []organizationE2EMember     `json:"members"`
	Tokens       []organizationE2EToken      `json:"tokens"`
	Channels     []organizationE2EChannel    `json:"channels"`
	Logs         []organizationE2ELog        `json:"logs"`
}

type organizationE2EOrganization struct {
	Id     int    `json:"id"`
	Name   string `json:"name"`
	Status int    `json:"status"`
}

type organizationE2EUser struct {
	Id                int    `json:"id"`
	Username          string `json:"username"`
	Role              int    `json:"role"`
	Status            int    `json:"status"`
	Quota             int64  `json:"quota"`
	UsedQuota         int64  `json:"used_quota"`
	RequestCount      int    `json:"request_count"`
	BillingPreference string `json:"billing_preference"`
	AccessToken       string `json:"access_token"`
}

type organizationE2EMember struct {
	UserId   int    `json:"user_id"`
	Role     string `json:"role"`
	JoinedAt int64  `json:"joined_at"`
}

type organizationE2EToken struct {
	Id          int    `json:"id"`
	UserId      int    `json:"user_id"`
	Name        string `json:"name"`
	Key         string `json:"key"`
	RemainQuota int64  `json:"remain_quota"`
	UsedQuota   int64  `json:"used_quota"`
}

type organizationE2EChannel struct {
	Id   int    `json:"id"`
	Name string `json:"name"`
	Key  string `json:"key"`
}

type organizationE2ELog struct {
	UserId           int    `json:"user_id"`
	CreatedAt        int64  `json:"created_at"`
	Type             int    `json:"type"`
	ModelName        string `json:"model_name"`
	ChannelId        int    `json:"channel_id"`
	Quota            int    `json:"quota"`
	PromptTokens     int    `json:"prompt_tokens"`
	CompletionTokens int    `json:"completion_tokens"`
	RequestId        string `json:"request_id"`
}

type organizationE2EResponse struct {
	Success bool            `json:"success"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data"`
}

type organizationE2EPage[T any] struct {
	Page     int `json:"page"`
	PageSize int `json:"page_size"`
	Total    int `json:"total"`
	Items    []T `json:"items"`
}

func loadOrganizationE2EFixture(t *testing.T) organizationE2EFixture {
	t.Helper()
	payload, err := os.ReadFile("testdata/organization_e2e.json")
	require.NoError(t, err)
	var fixture organizationE2EFixture
	require.NoError(t, common.Unmarshal(payload, &fixture))
	return fixture
}

func setupOrganizationE2E(t *testing.T) (organizationE2EFixture, *gin.Engine) {
	t.Helper()
	fixture := loadOrganizationE2EFixture(t)

	previousDB := model.DB
	previousLogDB := model.LOG_DB
	previousMainDatabaseType := common.MainDatabaseType()
	previousLogDatabaseType := common.LogDatabaseType()
	previousRedisEnabled := common.RedisEnabled
	previousLogConsumeEnabled := common.LogConsumeEnabled

	gin.SetMode(gin.TestMode)
	common.SetDatabaseTypes(common.DatabaseTypeSQLite, common.DatabaseTypeSQLite)
	common.RedisEnabled = false
	common.LogConsumeEnabled = true
	dsn := fmt.Sprintf("file:%s?mode=memory&cache=shared", t.Name())
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{})
	require.NoError(t, err)
	model.DB = db
	model.LOG_DB = db
	require.NoError(t, db.AutoMigrate(
		&model.Task{}, &model.Midjourney{},
		&model.User{},
		&model.UserSession{},
		&model.Organization{},
		&model.OrganizationMember{},
		&model.OrganizationBillingSettlementRule{},
		&model.OrganizationInvoicePeriodSummary{},
		&model.OrganizationInvoiceTaskChange{},
		&model.OrganizationInvoiceBaseline{},
		&model.OrganizationInvoiceAccountBaseline{},
		&model.OrganizationInvoiceUsageShard{},
		&model.OrganizationInvoiceDayCache{},
		&model.OrganizationInvoiceSourceCursor{},
		&model.OrganizationInvoiceModelSet{},
		&model.OrganizationUsageSlice{},
		&model.OrganizationUsageCell{},
		&model.OrganizationUsageSnapshot{}, &model.OrganizationUsageSourceRevision{}, &model.OrganizationUsageDelivery{},
		&model.HeavyStatsPermit{},
		&model.OrganizationInvoiceLogRetention{},
		&model.TaskSettlementJournal{}, &model.WalletMovement{},
		&model.WalletReminder{},
		&model.SystemTask{},
		&model.SystemTaskLock{},
		&model.UserQuotaAdjustment{},
		&model.UserQuotaAdjustmentLegacyFact{},
		&model.Checkin{},
		&model.Redemption{},
		&model.TopUp{},
		&model.SubscriptionOrder{},
		&model.Token{},
		&model.Channel{},
		&model.Ability{},
		&model.Model{},
		&model.Vendor{},
		&model.Log{},
		&model.AuditLog{},
	))

	seedOrganizationE2EFixture(t, db, fixture)

	router := gin.New()
	registerOrganizationE2ERoutes(router)

	t.Cleanup(func() {
		sqlDB, dbErr := db.DB()
		if dbErr == nil {
			_ = sqlDB.Close()
		}
		model.DB = previousDB
		model.LOG_DB = previousLogDB
		common.SetDatabaseTypes(previousMainDatabaseType, previousLogDatabaseType)
		common.RedisEnabled = previousRedisEnabled
		common.LogConsumeEnabled = previousLogConsumeEnabled
	})

	return fixture, router
}

func seedOrganizationE2EFixture(t *testing.T, db *gorm.DB, fixture organizationE2EFixture) {
	t.Helper()

	users := make([]model.User, 0, len(fixture.Users))
	for _, item := range fixture.Users {
		accessToken := item.AccessToken
		users = append(users, model.User{
			Id:           item.Id,
			Username:     item.Username,
			Password:     "organization-e2e-password",
			DisplayName:  item.Username + " display",
			Role:         item.Role,
			Status:       item.Status,
			Email:        item.Username + "@example.com",
			AccessToken:  &accessToken,
			Quota:        item.Quota,
			UsedQuota:    item.UsedQuota,
			RequestCount: item.RequestCount,
			Group:        "default",
			Setting: common.MapToJsonStr(map[string]interface{}{
				"billing_preference": item.BillingPreference,
			}),
			AffCode: fmt.Sprintf("e2e-aff-%d", item.Id),
		})
	}
	require.NoError(t, db.Create(&users).Error)
	for index := range fixture.Users {
		user := &fixture.Users[index]
		if user.Status == common.UserStatusEnabled {
			session, err := service.CreateLoginSession(user.Id, "password", "127.0.0.1", "test")
			require.NoError(t, err)
			user.AccessToken = session.AccessToken
		}
	}

	require.NoError(t, db.Create(&model.Organization{
		Id:     fixture.Organization.Id,
		Name:   fixture.Organization.Name,
		Status: fixture.Organization.Status,
	}).Error)

	members := make([]model.OrganizationMember, 0, len(fixture.Members))
	for _, item := range fixture.Members {
		currentKey := strconv.Itoa(item.UserId)
		members = append(members, model.OrganizationMember{
			OrganizationId: fixture.Organization.Id,
			UserId:         item.UserId,
			Role:           item.Role,
			JoinedAt:       item.JoinedAt,
			CurrentKey:     &currentKey,
		})
	}
	require.NoError(t, db.Create(&members).Error)

	tokens := make([]model.Token, 0, len(fixture.Tokens))
	for _, item := range fixture.Tokens {
		tokens = append(tokens, model.Token{
			Id:             item.Id,
			UserId:         item.UserId,
			Name:           item.Name,
			Key:            item.Key,
			Status:         common.TokenStatusEnabled,
			CreatedTime:    fixture.Members[0].JoinedAt,
			AccessedTime:   fixture.Members[0].JoinedAt,
			ExpiredTime:    -1,
			RemainQuota:    item.RemainQuota,
			UsedQuota:      item.UsedQuota,
			UnlimitedQuota: false,
			Group:          "default",
		})
	}
	require.NoError(t, db.Create(&tokens).Error)

	channels := make([]model.Channel, 0, len(fixture.Channels))
	for _, item := range fixture.Channels {
		channels = append(channels, model.Channel{
			Id:     item.Id,
			Name:   item.Name,
			Key:    item.Key,
			Status: common.ChannelStatusEnabled,
		})
	}
	require.NoError(t, db.Create(&channels).Error)

	logs := make([]model.Log, 0, len(fixture.Logs))
	for _, item := range fixture.Logs {
		logs = append(logs, model.Log{
			UserId:           item.UserId,
			Username:         fixtureUser(t, fixture, item.UserId).Username,
			CreatedAt:        item.CreatedAt,
			Type:             item.Type,
			ModelName:        item.ModelName,
			ChannelId:        item.ChannelId,
			Quota:            item.Quota,
			PromptTokens:     item.PromptTokens,
			CompletionTokens: item.CompletionTokens,
			RequestId:        item.RequestId,
		})
	}
	require.NoError(t, db.Create(&logs).Error)
}

func registerOrganizationE2ERoutes(router *gin.Engine) {
	organizationRoute := router.Group("/api/organization")
	organizationRoute.Use(middleware.UserAuth())
	{
		organizationRoute.GET("/self", GetOrganizationSelf)
		organizationRoute.PATCH("/current", UpdateCurrentOrganization)
		organizationRoute.GET("/current/members", GetCurrentOrganizationMembers)
		organizationRoute.POST("/current/members", AddCurrentOrganizationMember)
		organizationRoute.PATCH("/current/members/:user_id", UpdateCurrentOrganizationMember)
		organizationRoute.DELETE("/current/members/:user_id", DeleteCurrentOrganizationMember)
		organizationRoute.POST("/current/members/:user_id/billing-start/preview", PreviewCurrentOrganizationMemberBillingStart)
		organizationRoute.POST("/current/members/:user_id/billing-start", UpdateCurrentOrganizationMemberBillingStart)
		organizationRoute.GET("/current/billing/usage", GetCurrentOrganizationBillingUsage)
		organizationRoute.POST("/current/billing/usage/recalculate", RecalculateCurrentOrganizationUsage)
		organizationRoute.GET("/current/billing/usage/export", ExportCurrentOrganizationBillingUsage)
		organizationRoute.GET("/current/billing/summary", GetCurrentOrganizationBillingSummary)
		organizationRoute.GET("/current/billing/members", GetCurrentOrganizationBillingMembers)
		organizationRoute.GET("/current/billing/models", GetCurrentOrganizationBillingModels)
		organizationRoute.GET("/current/billing/channels", GetCurrentOrganizationBillingChannels)
		organizationRoute.GET("/current/billing/trend", GetCurrentOrganizationBillingTrend)
		organizationRoute.GET("/current/billing/logs", GetCurrentOrganizationBillingLogs)
		organizationRoute.GET("/current/billing/logs/cursor", GetCurrentOrganizationBillingUsageLogs)
		organizationRoute.GET("/current/billing/logs/export", ExportCurrentOrganizationBillingLogs)
		organizationRoute.GET("/current/billing/logs/display-export", ExportCurrentOrganizationBillingDisplayLogs)
		organizationRoute.GET("/current/billing/export", ExportCurrentOrganizationBilling)
		organizationRoute.GET("/current/invoice", GetCurrentOrganizationInvoice)
		organizationRoute.GET("/current/invoice/status", OrganizationInvoiceStatus(false))
		organizationRoute.POST("/current/invoice/recalculate", RecalculateCurrentOrganizationInvoice)
		organizationRoute.GET("/current/invoice/export", ExportCurrentOrganizationInvoice)
	}

	adminOrganizationRoute := router.Group("/api/admin/organizations")
	adminOrganizationRoute.Use(middleware.AdminAuth())
	{
		adminOrganizationRoute.GET("/:id", AdminGetOrganization)
		adminOrganizationRoute.GET("/:id/members", AdminListOrganizationMembers)
		adminOrganizationRoute.DELETE("/:id/members/:user_id", AdminDeleteOrganizationMember)
		adminOrganizationRoute.POST("/:id/members/:user_id/billing-start/preview", AdminPreviewOrganizationMemberBillingStart)
		adminOrganizationRoute.POST("/:id/members/:user_id/billing-start", AdminUpdateOrganizationMemberBillingStart)
		adminOrganizationRoute.GET("/:id/billing/summary", AdminGetOrganizationBillingSummary)
		adminOrganizationRoute.POST("/:id/billing/usage/recalculate", AdminRecalculateOrganizationUsage)
		adminOrganizationRoute.GET("/:id/billing/channels", AdminGetOrganizationBillingChannels)
		adminOrganizationRoute.GET("/:id/billing/logs/display-export", AdminExportOrganizationBillingDisplayLogs)
		adminOrganizationRoute.GET("/:id/invoice", AdminGetOrganizationInvoice)
		adminOrganizationRoute.GET("/:id/invoice/status", OrganizationInvoiceStatus(true))
		adminOrganizationRoute.POST("/:id/invoice/recalculate", AdminRecalculateOrganizationInvoice)
		adminOrganizationRoute.GET("/:id/invoice/export", AdminExportOrganizationInvoice)
	}

	tokenRoute := router.Group("/api/token")
	tokenRoute.Use(middleware.UserAuth())
	tokenRoute.GET("/", GetAllTokens)
}

func fixtureUser(t *testing.T, fixture organizationE2EFixture, userId int) organizationE2EUser {
	t.Helper()
	for _, user := range fixture.Users {
		if user.Id == userId {
			return user
		}
	}
	require.FailNow(t, "fixture user not found", "user_id=%d", userId)
	return organizationE2EUser{}
}

func performOrganizationE2ERequest(
	t *testing.T,
	router *gin.Engine,
	fixture organizationE2EFixture,
	userId int,
	method string,
	target string,
	body any,
) *httptest.ResponseRecorder {
	t.Helper()
	requestBody := bytes.NewReader(nil)
	if body != nil {
		payload, err := common.Marshal(body)
		require.NoError(t, err)
		requestBody = bytes.NewReader(payload)
	}
	request := httptest.NewRequest(method, target, requestBody)
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	if userId > 0 {
		user := fixtureUser(t, fixture, userId)
		request.Header.Set("Authorization", "Bearer "+user.AccessToken)
		request.Header.Set("New-Api-User", strconv.Itoa(user.Id))
	}
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)
	return recorder
}

func decodeOrganizationE2EResponse(t *testing.T, recorder *httptest.ResponseRecorder) organizationE2EResponse {
	t.Helper()
	var response organizationE2EResponse
	require.NoError(t, common.Unmarshal(recorder.Body.Bytes(), &response))
	return response
}

func decodeOrganizationE2EData[T any](t *testing.T, response organizationE2EResponse) T {
	t.Helper()
	var data T
	require.NoError(t, common.Unmarshal(response.Data, &data))
	return data
}

func requireOrganizationE2ESuccess(t *testing.T, recorder *httptest.ResponseRecorder) organizationE2EResponse {
	t.Helper()
	require.Equal(t, http.StatusOK, recorder.Code)
	response := decodeOrganizationE2EResponse(t, recorder)
	require.True(t, response.Success, response.Message)
	return response
}

func getOrganizationE2EInvoice(
	t *testing.T,
	router *gin.Engine,
	fixture organizationE2EFixture,
	userId int,
	target string,
) model.OrganizationInvoice {
	t.Helper()
	response := requireOrganizationE2ESuccess(t, performOrganizationE2ERequest(t, router, fixture, userId, http.MethodGet, target, nil))
	return decodeOrganizationE2EData[model.OrganizationInvoice](t, response)
}

// Drive the same persisted work as the runner, stopping at a deterministic
// publication boundary so a partial range can be inspected without a race.
func publishOrganizationE2EInvoiceDays(t *testing.T, days int) {
	t.Helper()
	t.Setenv("ORGANIZATION_INVOICE_BATCH_DELAY_MS", "0")
	ctx := model.WithOrganizationStatsAdmission(t.Context(), func() bool { return true })
	for range days {
		item, err := model.ClaimNextOrganizationInvoiceBuild(ctx, 0)
		require.NoError(t, err)
		require.NotNil(t, item)
		require.Equal(t, item.Period.StartDate, item.Period.EndDate)
		require.NoError(t, model.RunOrganizationInvoiceMonthlyBuild(ctx, item))
	}
}

func TestOrganizationE2EPermissions(t *testing.T) {
	fixture, router := setupOrganizationE2E(t)
	organizationId := fixture.Organization.Id

	unauthenticated := performOrganizationE2ERequest(t, router, fixture, 0, http.MethodGet, "/api/organization/self", nil)
	assert.Equal(t, http.StatusUnauthorized, unauthenticated.Code)

	outsider := requireOrganizationE2ESuccess(t, performOrganizationE2ERequest(
		t, router, fixture, 1003, http.MethodGet, "/api/organization/self", nil,
	))
	assert.Equal(t, "null", string(outsider.Data))

	memberUpdate := decodeOrganizationE2EResponse(t, performOrganizationE2ERequest(
		t, router, fixture, 1002, http.MethodPatch, "/api/organization/current", map[string]any{"name": "member cannot rename"},
	))
	assert.False(t, memberUpdate.Success)
	assert.Contains(t, memberUpdate.Message, "no organization management permission")

	memberAdd := decodeOrganizationE2EResponse(t, performOrganizationE2ERequest(
		t, router, fixture, 1002, http.MethodPost, "/api/organization/current/members", map[string]any{"user_id": 1003, "role": "member"},
	))
	assert.False(t, memberAdd.Success)

	memberList := requireOrganizationE2ESuccess(t, performOrganizationE2ERequest(
		t, router, fixture, 1002, http.MethodGet, "/api/organization/current/members", nil,
	))
	memberRows := decodeOrganizationE2EData[[]model.OrganizationMember](t, memberList)
	require.Len(t, memberRows, 1)
	assert.Equal(t, 1002, memberRows[0].UserId)
	assert.Equal(t, model.OrganizationRoleMember, memberRows[0].Role)

	globalAdminView := requireOrganizationE2ESuccess(t, performOrganizationE2ERequest(
		t, router, fixture, 1000, http.MethodGet, fmt.Sprintf("/api/admin/organizations/%d/members", organizationId), nil,
	))
	globalAdminRows := decodeOrganizationE2EData[[]model.OrganizationMember](t, globalAdminView)
	require.Len(t, globalAdminRows, 2)

	orgAdminAddSystemAdmin := decodeOrganizationE2EResponse(t, performOrganizationE2ERequest(
		t, router, fixture, 1001, http.MethodPost, "/api/organization/current/members", map[string]any{"user_id": 1000, "role": "member"},
	))
	assert.False(t, orgAdminAddSystemAdmin.Success)
	assert.Contains(t, orgAdminAddSystemAdmin.Message, "system administrators cannot be added")

	// 兼容旧版本遗留的 Root 组织成员关系：存在其他活动 Admin 时，Root 可以移除自己，
	// 且移除后仍可通过系统级 AdminAuth 管理组织。
	rootCurrentKey := strconv.Itoa(1005)
	require.NoError(t, model.DB.Create(&model.OrganizationMember{
		OrganizationId: organizationId,
		UserId:         1005,
		Role:           model.OrganizationRoleAdmin,
		JoinedAt:       fixture.Members[0].JoinedAt,
		CurrentKey:     &rootCurrentKey,
	}).Error)
	requireOrganizationE2ESuccess(t, performOrganizationE2ERequest(
		t, router, fixture, 1005, http.MethodDelete, fmt.Sprintf("/api/admin/organizations/%d/members/1005", organizationId), nil,
	))
	var removedRoot model.OrganizationMember
	require.NoError(t, model.DB.Where("organization_id = ? AND user_id = ?", organizationId, 1005).First(&removedRoot).Error)
	assert.NotZero(t, removedRoot.LeftAt)
	assert.Nil(t, removedRoot.CurrentKey)

	memberAdminView := decodeOrganizationE2EResponse(t, performOrganizationE2ERequest(
		t, router, fixture, 1002, http.MethodGet, fmt.Sprintf("/api/admin/organizations/%d", organizationId), nil,
	))
	assert.False(t, memberAdminView.Success)

	adminRename := requireOrganizationE2ESuccess(t, performOrganizationE2ERequest(
		t, router, fixture, 1001, http.MethodPatch, "/api/organization/current", map[string]any{"name": "Acme AI Platform"},
	))
	renamed := decodeOrganizationE2EData[model.Organization](t, adminRename)
	assert.Equal(t, "Acme AI Platform", renamed.Name)

	lastAdminDemotion := decodeOrganizationE2EResponse(t, performOrganizationE2ERequest(
		t, router, fixture, 1001, http.MethodPatch, "/api/organization/current/members/1001", map[string]any{"role": "member"},
	))
	assert.False(t, lastAdminDemotion.Success)
	assert.Contains(t, lastAdminDemotion.Message, "last organization admin")

	lastAdminRemoval := decodeOrganizationE2EResponse(t, performOrganizationE2ERequest(
		t, router, fixture, 1001, http.MethodDelete, "/api/organization/current/members/1001", nil,
	))
	assert.False(t, lastAdminRemoval.Success)
	assert.Contains(t, lastAdminRemoval.Message, "last organization admin")

	disabledUser := decodeOrganizationE2EResponse(t, performOrganizationE2ERequest(
		t, router, fixture, 1001, http.MethodPost, "/api/organization/current/members", map[string]any{"user_id": 1004, "role": "member"},
	))
	assert.False(t, disabledUser.Success)
	assert.Contains(t, disabledUser.Message, "user is disabled")

	requireOrganizationE2ESuccess(t, performOrganizationE2ERequest(
		t, router, fixture, 1001, http.MethodPost, "/api/organization/current/members", map[string]any{"user_id": 1003, "role": "member"},
	))
	requireOrganizationE2ESuccess(t, performOrganizationE2ERequest(
		t, router, fixture, 1001, http.MethodDelete, "/api/organization/current/members/1003", nil,
	))

	// 当前组织 Admin 在交接给另一位 Admin 后可以退出自己。
	requireOrganizationE2ESuccess(t, performOrganizationE2ERequest(
		t, router, fixture, 1001, http.MethodPost, "/api/organization/current/members", map[string]any{"user_id": 1003, "role": "admin"},
	))
	requireOrganizationE2ESuccess(t, performOrganizationE2ERequest(
		t, router, fixture, 1001, http.MethodDelete, "/api/organization/current/members/1001", nil,
	))
}

func TestOrganizationE2ELeavesPersonalFeaturesUntouched(t *testing.T) {
	fixture, router := setupOrganizationE2E(t)

	var userBefore model.User
	require.NoError(t, model.DB.First(&userBefore, 1002).Error)
	var tokenBefore model.Token
	require.NoError(t, model.DB.First(&tokenBefore, 8002).Error)

	tokensBeforeResponse := requireOrganizationE2ESuccess(t, performOrganizationE2ERequest(
		t, router, fixture, 1002, http.MethodGet, "/api/token/?p=1&page_size=20", nil,
	))
	tokensBefore := decodeOrganizationE2EData[organizationE2EPage[model.Token]](t, tokensBeforeResponse)
	require.Equal(t, 1, tokensBefore.Total)
	require.Len(t, tokensBefore.Items, 1)
	assert.Equal(t, "member-personal-key", tokensBefore.Items[0].Name)
	assert.Equal(t, 1002, tokensBefore.Items[0].UserId)

	requireOrganizationE2ESuccess(t, performOrganizationE2ERequest(
		t, router, fixture, 1001, http.MethodPost, "/api/organization/current/members", map[string]any{"user_id": 1003, "role": "member"},
	))
	requireOrganizationE2ESuccess(t, performOrganizationE2ERequest(
		t, router, fixture, 1001, http.MethodDelete, "/api/organization/current/members/1003", nil,
	))
	requireOrganizationE2ESuccess(t, performOrganizationE2ERequest(
		t, router, fixture, 1001, http.MethodGet, "/api/organization/current/billing/summary", nil,
	))

	var userAfter model.User
	require.NoError(t, model.DB.First(&userAfter, 1002).Error)
	var tokenAfter model.Token
	require.NoError(t, model.DB.First(&tokenAfter, 8002).Error)

	assert.Equal(t, userBefore.Quota, userAfter.Quota)
	assert.Equal(t, userBefore.UsedQuota, userAfter.UsedQuota)
	assert.Equal(t, userBefore.RequestCount, userAfter.RequestCount)
	assert.Equal(t, userBefore.Group, userAfter.Group)
	assert.Equal(t, userBefore.Setting, userAfter.Setting)
	assert.Equal(t, tokenBefore.UserId, tokenAfter.UserId)
	assert.Equal(t, tokenBefore.RemainQuota, tokenAfter.RemainQuota)
	assert.Equal(t, tokenBefore.UsedQuota, tokenAfter.UsedQuota)
	assert.Equal(t, tokenBefore.Key, tokenAfter.Key)

	tokensAfterResponse := requireOrganizationE2ESuccess(t, performOrganizationE2ERequest(
		t, router, fixture, 1002, http.MethodGet, "/api/token/?p=1&page_size=20", nil,
	))
	tokensAfter := decodeOrganizationE2EData[organizationE2EPage[model.Token]](t, tokensAfterResponse)
	assert.Equal(t, tokensBefore.Total, tokensAfter.Total)
	require.Len(t, tokensAfter.Items, 1)
	assert.Equal(t, tokensBefore.Items[0].Id, tokensAfter.Items[0].Id)
	assert.Equal(t, tokensBefore.Items[0].UserId, tokensAfter.Items[0].UserId)
	assert.Equal(t, tokensBefore.Items[0].RemainQuota, tokensAfter.Items[0].RemainQuota)
}

func TestOrganizationE2EBillingScopesAndAggregatesSettledLogs(t *testing.T) {
	fixture, router := setupOrganizationE2E(t)
	const billingWindow = "start_timestamp=1782864000&end_timestamp=1783511999"

	adminSummaryResponse := requireOrganizationE2ESuccess(t, performOrganizationE2ERequest(
		t, router, fixture, 1001, http.MethodGet, "/api/organization/current/billing/summary?"+billingWindow, nil,
	))
	adminSummary := decodeOrganizationE2EData[model.OrganizationBillingSummary](t, adminSummaryResponse)
	assert.Equal(t, int64(420), adminSummary.TotalQuota)
	assert.Equal(t, 3, adminSummary.RequestCount)
	assert.Equal(t, 360, adminSummary.PromptTokens)
	assert.Equal(t, 60, adminSummary.CompletionTokens)
	assert.Equal(t, 2, adminSummary.MemberCount)
	assert.Equal(t, 2, adminSummary.ActiveMemberCount)

	memberSummaryResponse := requireOrganizationE2ESuccess(t, performOrganizationE2ERequest(
		t, router, fixture, 1002, http.MethodGet, "/api/organization/current/billing/summary?"+billingWindow+"&user_id=1001", nil,
	))
	memberSummary := decodeOrganizationE2EData[model.OrganizationBillingSummary](t, memberSummaryResponse)
	assert.Equal(t, int64(300), memberSummary.TotalQuota)
	assert.Equal(t, 2, memberSummary.RequestCount)
	assert.Equal(t, 1, memberSummary.MemberCount)

	memberChannelFilteredSummaryResponse := requireOrganizationE2ESuccess(t, performOrganizationE2ERequest(
		t, router, fixture, 1002, http.MethodGet, "/api/organization/current/billing/summary?"+billingWindow+"&channel=7", nil,
	))
	memberChannelFilteredSummary := decodeOrganizationE2EData[model.OrganizationBillingSummary](t, memberChannelFilteredSummaryResponse)
	assert.Equal(t, int64(300), memberChannelFilteredSummary.TotalQuota, "member channel filters must be ignored")
	assert.Equal(t, 2, memberChannelFilteredSummary.RequestCount)

	reconciliationResponse := requireOrganizationE2ESuccess(t, performOrganizationE2ERequest(
		t, router, fixture, 1001, http.MethodGet, "/api/organization/current/billing/summary?"+billingWindow+"&view=reconciliation", nil,
	))
	reconciliation := decodeOrganizationE2EData[model.OrganizationBillingSummary](t, reconciliationResponse)
	assert.Equal(t, int64(440), reconciliation.TotalQuota)
	assert.Equal(t, 5, reconciliation.RequestCount)

	logsResponse := requireOrganizationE2ESuccess(t, performOrganizationE2ERequest(
		t, router, fixture, 1001, http.MethodGet, "/api/organization/current/billing/logs?"+billingWindow+"&p=1&page_size=20", nil,
	))
	logs := decodeOrganizationE2EData[organizationE2EPage[model.Log]](t, logsResponse)
	assert.Equal(t, 3, logs.Total)
	require.Len(t, logs.Items, 3)
	assert.Equal(t, "req-member-in-membership-2", logs.Items[0].RequestId)
	assert.Equal(t, "req-member-in-membership-1", logs.Items[1].RequestId)
	assert.Equal(t, "req-admin-in-membership", logs.Items[2].RequestId)
	assert.Equal(t, "org-member", logs.Items[0].Username)
	assert.Equal(t, "org-member", logs.Items[1].Username)
	assert.Equal(t, "org-admin", logs.Items[2].Username)

	modelsResponse := requireOrganizationE2ESuccess(t, performOrganizationE2ERequest(
		t, router, fixture, 1001, http.MethodGet, "/api/organization/current/billing/models?"+billingWindow, nil,
	))
	models := decodeOrganizationE2EData[[]model.OrganizationBillingDimension](t, modelsResponse)
	require.Len(t, models, 2)
	assert.Equal(t, "gpt-5.4", models[0].ModelName)
	assert.Equal(t, int64(300), models[0].TotalQuota)
	assert.Equal(t, "gpt-5.5", models[1].ModelName)
	assert.Equal(t, int64(120), models[1].TotalQuota)

	channelsResponse := requireOrganizationE2ESuccess(t, performOrganizationE2ERequest(
		t, router, fixture, 1001, http.MethodGet, "/api/organization/current/billing/channels?"+billingWindow, nil,
	))
	channels := decodeOrganizationE2EData[[]model.OrganizationBillingDimension](t, channelsResponse)
	require.Len(t, channels, 2)
	assert.Equal(t, 8, channels[0].ChannelId)
	assert.Equal(t, "fallback-openai", channels[0].ChannelName)
	assert.Equal(t, int64(300), channels[0].TotalQuota)
	assert.Equal(t, 7, channels[1].ChannelId)
	assert.Equal(t, "primary-openai", channels[1].ChannelName)

	systemAdminChannelsResponse := requireOrganizationE2ESuccess(t, performOrganizationE2ERequest(
		t, router, fixture, 1000, http.MethodGet,
		fmt.Sprintf("/api/admin/organizations/%d/billing/channels?%s", fixture.Organization.Id, billingWindow), nil,
	))
	systemAdminChannels := decodeOrganizationE2EData[[]model.OrganizationBillingDimension](t, systemAdminChannelsResponse)
	require.Len(t, systemAdminChannels, 2)
	assert.Equal(t, "fallback-openai", systemAdminChannels[0].ChannelName)
	assert.Equal(t, "primary-openai", systemAdminChannels[1].ChannelName)

	memberChannelsResponse := requireOrganizationE2ESuccess(t, performOrganizationE2ERequest(
		t, router, fixture, 1002, http.MethodGet, "/api/organization/current/billing/channels?"+billingWindow, nil,
	))
	memberChannels := decodeOrganizationE2EData[[]model.OrganizationBillingDimension](t, memberChannelsResponse)
	assert.Empty(t, memberChannels, "members must not receive channel usage")

	memberLogsResponse := requireOrganizationE2ESuccess(t, performOrganizationE2ERequest(
		t, router, fixture, 1002, http.MethodGet, "/api/organization/current/billing/logs?"+billingWindow+"&p=1&page_size=20", nil,
	))
	memberLogs := decodeOrganizationE2EData[organizationE2EPage[map[string]any]](t, memberLogsResponse)
	require.Len(t, memberLogs.Items, 2)
	for _, item := range memberLogs.Items {
		assert.NotContains(t, item, "channel")
		assert.NotContains(t, item, "channel_name")
	}

	trendResponse := requireOrganizationE2ESuccess(t, performOrganizationE2ERequest(
		t, router, fixture, 1001, http.MethodGet, "/api/organization/current/billing/trend?"+billingWindow, nil,
	))
	trend := decodeOrganizationE2EData[[]model.OrganizationBillingTrendPoint](t, trendResponse)
	require.Len(t, trend, 3)
	assert.Equal(t, "2026-07-02", trend[0].Period)
	assert.Equal(t, int64(120), trend[0].TotalQuota)
	assert.Equal(t, "2026-07-05", trend[1].Period)
	assert.Equal(t, int64(230), trend[1].TotalQuota)
	assert.Equal(t, "2026-07-06", trend[2].Period)
	assert.Equal(t, int64(70), trend[2].TotalQuota)

	var persistedLogs int64
	require.NoError(t, model.LOG_DB.Model(&model.Log{}).Count(&persistedLogs).Error)
	assert.Equal(t, int64(len(fixture.Logs)), persistedLogs)
	var member model.User
	require.NoError(t, model.DB.First(&member, 1002).Error)
	assert.Equal(t, int64(10000), member.Quota)
	assert.Equal(t, int64(300), member.UsedQuota)
}

// previewOrganizationBillingStart 调预览接口并要求成功，返回预览结果。
func previewOrganizationBillingStart(t *testing.T, router *gin.Engine, fixture organizationE2EFixture, operatorUserId, targetUserId int, candidate int64) model.OrganizationBillingStartPreview {
	t.Helper()
	res := requireOrganizationE2ESuccess(t, performOrganizationE2ERequest(
		t, router, fixture, operatorUserId, http.MethodPost,
		fmt.Sprintf("/api/organization/current/members/%d/billing-start/preview", targetUserId),
		map[string]any{"candidate_billing_start": candidate},
	))
	return decodeOrganizationE2EData[model.OrganizationBillingStartPreview](t, res)
}

// applyOrganizationBillingStartRaw 调应用接口并返回原始响应（不要求成功），用于负面用例。
// 只传 candidate + expected：增量统计由服务端在事务内重算，不接受客户端回传。
func applyOrganizationBillingStartRaw(t *testing.T, router *gin.Engine, fixture organizationE2EFixture, operatorUserId, targetUserId int, candidate, expected int64) organizationE2EResponse {
	t.Helper()
	return decodeOrganizationE2EResponse(t, performOrganizationE2ERequest(
		t, router, fixture, operatorUserId, http.MethodPost,
		fmt.Sprintf("/api/organization/current/members/%d/billing-start", targetUserId),
		map[string]any{
			"candidate_billing_start": candidate,
			"expected_billing_start":  expected,
		},
	))
}

// applyOrganizationBillingStart 以预览+应用两步回填某成员的账单归属起点：用预览返回的当前
// 生效起点作为乐观锁预期值，并断言预览无冲突、应用成功。
func applyOrganizationBillingStart(t *testing.T, router *gin.Engine, fixture organizationE2EFixture, operatorUserId, targetUserId int, candidate int64) {
	t.Helper()
	preview := previewOrganizationBillingStart(t, router, fixture, operatorUserId, targetUserId, candidate)
	require.False(t, preview.Conflict, "unexpected billing window conflict")
	resp := applyOrganizationBillingStartRaw(t, router, fixture, operatorUserId, targetUserId, candidate, preview.CurrentBillingStart)
	require.True(t, resp.Success, resp.Message)
}

// TestOrganizationE2EBillingStartBackfill 验证把成员账单归属起点回退到加入前之后，仍保留的
// 加入前消费日志进入组织账单（420 + 9000 + 8000 = 17420，3 + 2 = 5），同时不破坏 Member
// 数据隔离与个人计费。
func TestOrganizationE2EBillingStartBackfill(t *testing.T) {
	fixture, router := setupOrganizationE2E(t)
	// 回填后窗口需覆盖最早的加入前日志（user 1001 @1782820800），起点早于该时间。
	const backfillWindow = "start_timestamp=1782820000&end_timestamp=1783511199"

	// 回填前基线：加入前日志不计入组织账单。
	baseline := decodeOrganizationE2EData[model.OrganizationBillingSummary](t, requireOrganizationE2ESuccess(t, performOrganizationE2ERequest(
		t, router, fixture, 1001, http.MethodGet, "/api/organization/current/billing/summary?"+backfillWindow, nil,
	)))
	assert.Equal(t, int64(420), baseline.TotalQuota)
	assert.Equal(t, 3, baseline.RequestCount)

	// 以组织 Admin 身份回填两个成员的账单归属起点至其加入前。
	applyOrganizationBillingStart(t, router, fixture, 1001, 1001, 1782820000)
	applyOrganizationBillingStart(t, router, fixture, 1001, 1002, 1783160000)

	// 回填后：加入前消费纳入组织账单。
	backfilled := decodeOrganizationE2EData[model.OrganizationBillingSummary](t, requireOrganizationE2ESuccess(t, performOrganizationE2ERequest(
		t, router, fixture, 1001, http.MethodGet, "/api/organization/current/billing/summary?"+backfillWindow, nil,
	)))
	assert.Equal(t, int64(17420), backfilled.TotalQuota)
	assert.Equal(t, 5, backfilled.RequestCount)

	// Member 视角仍被强制限定为本人范围：user 1002 只能看到自己的回填后用量（8000 + 230 + 70 = 8300）。
	memberView := decodeOrganizationE2EData[model.OrganizationBillingSummary](t, requireOrganizationE2ESuccess(t, performOrganizationE2ERequest(
		t, router, fixture, 1002, http.MethodGet, "/api/organization/current/billing/summary?"+backfillWindow, nil,
	)))
	assert.Equal(t, int64(8300), memberView.TotalQuota)

	// 回填为每次更新写入一条操作审计日志（type=manage），但消费类原始日志条数不变。
	var manageAudits int64
	require.NoError(t, model.LOG_DB.Model(&model.AuditLog{}).Where("category = ?", model.AuditCategoryOperation).Count(&manageAudits).Error)
	assert.Equal(t, int64(2), manageAudits, "two billing-start updates produce two audit logs")
	consumeFixtureCount := 0
	for _, lg := range fixture.Logs {
		if lg.Type == model.LogTypeConsume {
			consumeFixtureCount++
		}
	}
	var consumeLogs int64
	require.NoError(t, model.LOG_DB.Model(&model.Log{}).Where("type = ?", model.LogTypeConsume).Count(&consumeLogs).Error)
	assert.Equal(t, int64(consumeFixtureCount), consumeLogs, "consume logs are not modified or deleted")
	// 个人计费不受回填影响。
	var member model.User
	require.NoError(t, model.DB.First(&member, 1002).Error)
	assert.Equal(t, int64(10000), member.Quota)
	assert.Equal(t, int64(300), member.UsedQuota)
}

// TestOrganizationE2EBillingStartMultiDimensionConsistency 锁定回填后各账单维度的对账不变量：
// Models/Channels/Trend/Members 的 quota 与请求数之和必须等于 Summary，Logs 条数等于请求数。
func TestOrganizationE2EBillingStartMultiDimensionConsistency(t *testing.T) {
	fixture, router := setupOrganizationE2E(t)
	const backfillWindow = "start_timestamp=1782820000&end_timestamp=1783511199"

	applyOrganizationBillingStart(t, router, fixture, 1001, 1001, 1782820000)
	applyOrganizationBillingStart(t, router, fixture, 1001, 1002, 1783160000)

	sumDimensions := func(rows []model.OrganizationBillingDimension) (quota int64, requests int) {
		for _, r := range rows {
			quota += r.TotalQuota
			requests += r.RequestCount
		}
		return
	}

	summary := decodeOrganizationE2EData[model.OrganizationBillingSummary](t, requireOrganizationE2ESuccess(t, performOrganizationE2ERequest(
		t, router, fixture, 1001, http.MethodGet, "/api/organization/current/billing/summary?"+backfillWindow, nil,
	)))
	require.Equal(t, int64(17420), summary.TotalQuota)
	require.Equal(t, 5, summary.RequestCount)

	models := decodeOrganizationE2EData[[]model.OrganizationBillingDimension](t, requireOrganizationE2ESuccess(t, performOrganizationE2ERequest(
		t, router, fixture, 1001, http.MethodGet, "/api/organization/current/billing/models?"+backfillWindow, nil,
	)))
	mQuota, mReq := sumDimensions(models)
	assert.Equal(t, summary.TotalQuota, mQuota)
	assert.Equal(t, summary.RequestCount, mReq)

	channels := decodeOrganizationE2EData[[]model.OrganizationBillingDimension](t, requireOrganizationE2ESuccess(t, performOrganizationE2ERequest(
		t, router, fixture, 1001, http.MethodGet, "/api/organization/current/billing/channels?"+backfillWindow, nil,
	)))
	cQuota, cReq := sumDimensions(channels)
	assert.Equal(t, summary.TotalQuota, cQuota)
	assert.Equal(t, summary.RequestCount, cReq)

	trend := decodeOrganizationE2EData[[]model.OrganizationBillingTrendPoint](t, requireOrganizationE2ESuccess(t, performOrganizationE2ERequest(
		t, router, fixture, 1001, http.MethodGet, "/api/organization/current/billing/trend?"+backfillWindow, nil,
	)))
	var tQuota int64
	var tReq int
	for _, p := range trend {
		tQuota += p.TotalQuota
		tReq += p.RequestCount
	}
	assert.Equal(t, summary.TotalQuota, tQuota)
	assert.Equal(t, summary.RequestCount, tReq)

	members := decodeOrganizationE2EData[[]model.OrganizationBillingDimension](t, requireOrganizationE2ESuccess(t, performOrganizationE2ERequest(
		t, router, fixture, 1001, http.MethodGet, "/api/organization/current/billing/members?"+backfillWindow, nil,
	)))
	mbQuota, mbReq := sumDimensions(members)
	assert.Equal(t, summary.TotalQuota, mbQuota)
	assert.Equal(t, summary.RequestCount, mbReq)

	logs := decodeOrganizationE2EData[organizationE2EPage[model.Log]](t, requireOrganizationE2ESuccess(t, performOrganizationE2ERequest(
		t, router, fixture, 1001, http.MethodGet, "/api/organization/current/billing/logs?"+backfillWindow+"&p=1&page_size=20", nil,
	)))
	assert.Equal(t, summary.RequestCount, logs.Total)
}

// TestOrganizationE2EBillingStartIdempotentAndCAS 锁定幂等与乐观锁合同：相同值重复应用不产生
// 新审计日志；用陈旧 expected 应用必须被拒绝。
func TestOrganizationE2EBillingStartIdempotentAndCAS(t *testing.T) {
	fixture, router := setupOrganizationE2E(t)

	// 首次回填 user 1001。
	preview := previewOrganizationBillingStart(t, router, fixture, 1001, 1001, 1782820000)
	require.False(t, preview.Conflict)
	firstApply := applyOrganizationBillingStartRaw(t, router, fixture, 1001, 1001, 1782820000, preview.CurrentBillingStart)
	require.True(t, firstApply.Success, firstApply.Message)

	var audits int64
	require.NoError(t, model.LOG_DB.Model(&model.AuditLog{}).Where("category = ?", model.AuditCategoryOperation).Count(&audits).Error)
	require.Equal(t, int64(1), audits, "first apply writes exactly one audit log")

	// 幂等：相同 candidate 再次应用，expected 为回填后的生效起点（== candidate）。
	idempotentPreview := previewOrganizationBillingStart(t, router, fixture, 1001, 1001, 1782820000)
	require.Equal(t, int64(1782820000), idempotentPreview.CurrentBillingStart)
	idempotentApply := applyOrganizationBillingStartRaw(t, router, fixture, 1001, 1001, 1782820000, idempotentPreview.CurrentBillingStart)
	require.True(t, idempotentApply.Success, idempotentApply.Message)
	require.NoError(t, model.LOG_DB.Model(&model.AuditLog{}).Where("category = ?", model.AuditCategoryOperation).Count(&audits).Error)
	assert.Equal(t, int64(1), audits, "idempotent re-apply must not write a new audit log")

	// CAS 失败：用陈旧的 expected 应用必须被拒绝。
	stale := applyOrganizationBillingStartRaw(t, router, fixture, 1001, 1001, 1782800000, idempotentPreview.CurrentBillingStart+1)
	assert.False(t, stale.Success)
	assert.Contains(t, stale.Message, "changed")

	// 向后截断（把已回填的起点调晚）应被拒绝：candidate 不得晚于当前生效起点。
	shrink := applyOrganizationBillingStartRaw(t, router, fixture, 1001, 1001, 1782840000, idempotentPreview.CurrentBillingStart)
	assert.False(t, shrink.Success)
	assert.Contains(t, shrink.Message, "current billing start")

	// 成功变更与失败尝试（CAS、截断）都写入审计，便于追溯高风险操作。
	require.NoError(t, model.LOG_DB.Model(&model.AuditLog{}).Where("category = ?", model.AuditCategoryOperation).Count(&audits).Error)
	assert.Equal(t, int64(3), audits, "one success + two failed attempts are all audited")
}

// TestOrganizationE2EBillingStartConflictRejected 锁定同组织窗口不相交不变量：候选窗口与同用户
// 已有成员段相交时，预览报告冲突且应用被拒绝。
func TestOrganizationE2EBillingStartConflictRejected(t *testing.T) {
	fixture, router := setupOrganizationE2E(t)

	// 为 user 1002 插入一段已离开的历史成员段：窗口 [1783100000, 1783150000)。
	// 已离开成员的 current_key 为空（与 RemoveOrganizationMember 一致），避免与当前记录的 unique key 冲突。
	require.NoError(t, model.DB.Create(&model.OrganizationMember{
		OrganizationId: fixture.Organization.Id,
		UserId:         1002,
		Role:           model.OrganizationRoleMember,
		JoinedAt:       1783100000,
		LeftAt:         1783150000,
		BillingStartAt: 1783100000,
	}).Error)

	// 候选 1783120000 落在历史段内 → 预览 conflict=true，应用被拒绝。
	preview := previewOrganizationBillingStart(t, router, fixture, 1001, 1002, 1783120000)
	assert.True(t, preview.Conflict, "candidate overlapping an existing segment must report conflict")

	res := applyOrganizationBillingStartRaw(t, router, fixture, 1001, 1002, 1783120000, preview.CurrentBillingStart)
	assert.False(t, res.Success)
	assert.Contains(t, res.Message, "overlap")
}

// TestOrganizationE2EBillingStartExportsBackfill 锁定三类 CSV 导出在回填后纳入加入前消费：
// logs/export 保持旧合同，display-export 对齐页面，export 六区块含账单汇总段与加入前明细。
func TestOrganizationE2EBillingStartExportsBackfill(t *testing.T) {
	fixture, router := setupOrganizationE2E(t)
	const backfillWindow = "start_timestamp=1782820000&end_timestamp=1783511199"

	applyOrganizationBillingStart(t, router, fixture, 1001, 1001, 1782820000)
	applyOrganizationBillingStart(t, router, fixture, 1001, 1002, 1783160000)

	logsExport := performOrganizationE2ERequest(t, router, fixture, 1001, http.MethodGet, "/api/organization/current/billing/logs/export?"+backfillWindow, nil)
	require.Equal(t, http.StatusOK, logsExport.Code)
	logsBody := logsExport.Body.String()
	assert.Contains(t, logsBody, "req-admin-before-membership")
	assert.Contains(t, logsBody, "req-member-before-membership")
	// BOM + 表头 + 5 条消费日志。
	assert.GreaterOrEqual(t, strings.Count(logsBody, "\n"), 6)

	displayLogsExport := performOrganizationE2ERequest(t, router, fixture, 1001, http.MethodGet, "/api/organization/current/billing/logs/display-export?format=legacy&timezone_offset=-480&"+backfillWindow, nil)
	require.Equal(t, http.StatusOK, displayLogsExport.Code)
	displayLogsBody := displayLogsExport.Body.String()
	assert.Contains(t, displayLogsBody, "时间,用户,模型,消费金额,币种,提示词 Token,补全 Token")
	assert.Contains(t, displayLogsBody, "2026-06-30 20:00:00")
	assert.Contains(t, displayLogsBody, "2026-07-04 20:00:00")
	assert.Contains(t, displayLogsBody, "USD")
	assert.GreaterOrEqual(t, strings.Count(displayLogsBody, "\n"), 6)
	assert.NotContains(t, displayLogsBody, "created_at")
	assert.NotContains(t, displayLogsBody, "消费额度(quota)")

	fullExport := performOrganizationE2ERequest(t, router, fixture, 1001, http.MethodGet, "/api/organization/current/billing/export?"+backfillWindow, nil)
	require.Equal(t, http.StatusOK, fullExport.Code)
	fullBody := fullExport.Body.String()
	assert.Contains(t, fullBody, "# 账单汇总")
	assert.Contains(t, fullBody, "# 消费明细")
	assert.Contains(t, fullBody, "req-admin-before-membership")
	assert.Contains(t, fullBody, "req-member-before-membership")
	assert.Contains(t, fullBody, "org-admin")
	assert.Contains(t, fullBody, "org-member")
	assert.NotContains(t, fullBody, "org-admin display")
	assert.NotContains(t, fullBody, "org-member display")

	memberLogsExport := performOrganizationE2ERequest(t, router, fixture, 1002, http.MethodGet, "/api/organization/current/billing/logs/export?"+backfillWindow, nil)
	require.Equal(t, http.StatusOK, memberLogsExport.Code)
	memberLogsBody := memberLogsExport.Body.String()
	assert.NotContains(t, memberLogsBody, "channel_id")
	assert.NotContains(t, memberLogsBody, "channel_name")
	assert.NotContains(t, memberLogsBody, "fallback-openai")
	assert.NotContains(t, memberLogsBody, "primary-openai")

	memberFullExport := performOrganizationE2ERequest(t, router, fixture, 1002, http.MethodGet, "/api/organization/current/billing/export?"+backfillWindow, nil)
	require.Equal(t, http.StatusOK, memberFullExport.Code)
	memberFullBody := memberFullExport.Body.String()
	assert.Contains(t, memberFullBody, "# 账单汇总")
	assert.Contains(t, memberFullBody, "# 消费明细")
	assert.NotContains(t, memberFullBody, "# 渠道用量")
	assert.NotContains(t, memberFullBody, "fallback-openai")
	assert.NotContains(t, memberFullBody, "primary-openai")
}

func TestOrganizationE2EUSDCSVExports(t *testing.T) {
	fixture, router := setupOrganizationE2E(t)
	previousMaster := common.IsMasterNode
	common.IsMasterNode = true
	t.Cleanup(func() { common.IsMasterNode = previousMaster })
	require.NoError(t, model.DB.Create(&model.OrganizationInvoiceBaseline{OrganizationId: fixture.Organization.Id, StartMonth: 202607}).Error)
	require.NoError(t, model.DB.Create(&[]model.OrganizationInvoiceAccountBaseline{
		{OrganizationId: fixture.Organization.Id, UserId: 1001},
		{OrganizationId: fixture.Organization.Id, UserId: 1002},
	}).Error)
	settings := operation_setting.GetGeneralSetting()
	previousScale, previousDisplay, previousRate := common.QuotaPerUnit, settings.QuotaDisplayType, operation_setting.USDExchangeRate
	t.Cleanup(func() {
		common.QuotaPerUnit, settings.QuotaDisplayType, operation_setting.USDExchangeRate = previousScale, previousDisplay, previousRate
	})
	common.QuotaPerUnit, settings.QuotaDisplayType, operation_setting.USDExchangeRate = 500000, operation_setting.QuotaDisplayTypeCNY, 7
	zone := common.BeijingBillingLocation
	day := time.Date(2026, 7, 10, 0, 0, 0, 0, zone)
	positiveOperation, zeroOperation := "settle:csv-positive", "settle:csv-zero"
	require.NoError(t, model.LOG_DB.Create(&[]model.Log{
		{UserId: 1001, Username: "org-admin", CreatedAt: day.Unix() + 1, Type: model.LogTypeConsume, ModelName: "csv-positive", Quota: 450,
			RequestId: "csv-positive", BillingOperationId: &positiveOperation,
			Other: `{"base_quota":500,"personal_ratio":0.9,"pricing_source":"organization","pricing_version":2,"money_snapshot":{"exchange_rate":"7","quota_per_unit":"500000","amount":"0.00630000"}}`},
		{UserId: 1001, Username: "org-admin", CreatedAt: day.Unix() + 2, Type: model.LogTypeConsume, ModelName: "csv-zero", Quota: 500,
			RequestId: "csv-zero", BillingOperationId: &zeroOperation,
			Other: `{"base_quota":500,"personal_ratio":1,"pricing_source":"system","pricing_version":2}`},
		{UserId: 1001, Username: "org-admin", CreatedAt: day.Unix() + 3, Type: model.LogTypeConsume, ModelName: "csv-legacy", Quota: 264},
		{UserId: 1001, Username: "org-admin", CreatedAt: day.AddDate(0, 0, 1).Unix() + 1, Type: model.LogTypeConsume, ModelName: "csv-no-discount", Quota: 264},
	}).Error)
	const rangeQuery = "?start_date=2026-07-10&end_date=2026-07-11"
	adminURL := fmt.Sprintf("/api/admin/organizations/%d/invoice", fixture.Organization.Id)
	requested := getOrganizationE2EInvoice(t, router, fixture, 1000, adminURL+rangeQuery)
	requireOrganizationE2ESuccess(t, performOrganizationE2ERequest(t, router, fixture, 1000, http.MethodPost,
		adminURL+"/recalculate"+rangeQuery, map[string]any{"expected_token": requested.RecalculationToken}))
	publishOrganizationE2EInvoiceDays(t, 1)
	partialResponse := requireOrganizationE2ESuccess(t, performOrganizationE2ERequest(t, router, fixture, 1000, http.MethodGet, adminURL+rangeQuery, nil))
	partial := decodeOrganizationE2EData[model.OrganizationInvoice](t, partialResponse)
	require.Equal(t, model.OrganizationInvoiceGenerationStatusReady, partial.GenerationStatus)
	require.NotNil(t, partial.Coverage)
	assert.Equal(t, "partial", partial.Coverage.Status)
	assert.Equal(t, [][2]string{{"2026-07-10", "2026-07-10"}}, partial.Coverage.CoveredIntervals)
	assert.Equal(t, [][2]string{{"2026-07-11", "2026-07-11"}}, partial.Coverage.MissingIntervals)
	assert.Equal(t, day.AddDate(0, 0, 1).Unix()-1, partial.Coverage.AsOf)
	amounts := decodeOrganizationE2EData[map[string]any](t, partialResponse)
	assert.Contains(t, amounts, "gross_total_quota")
	assert.Nil(t, amounts["gross_total_quota"])
	assert.Equal(t, "", amounts["gross_total_amount_usd"])
	assert.EqualValues(t, 1214, amounts["covered_subtotal_quota"])
	assert.Equal(t, "0.0024280000", amounts["covered_subtotal_amount_usd"])
	require.NotNil(t, partial.Export)
	assert.False(t, partial.Export.CanIssue)
	for _, format := range []string{"", "legacy"} {
		download := performOrganizationE2ERequest(t, router, fixture, 1000, http.MethodGet,
			adminURL+"/export"+rangeQuery+"&format="+format+"&version="+partial.Export.Version, nil)
		require.Equal(t, "text/csv; charset=utf-8", download.Header().Get("Content-Type"), download.Body.String())
		assert.Contains(t, download.Header().Get("Content-Disposition"), "-partial.csv")
		assert.Contains(t, download.Body.String(), "未完整")
		assert.Contains(t, download.Body.String(), "已覆盖消费小计（USD）,0.002428")
		assert.Contains(t, download.Body.String(), "未覆盖,2026-07-11,2026-07-11")
	}
	publishOrganizationE2EInvoiceDays(t, 1)
	stalePartial := performOrganizationE2ERequest(t, router, fixture, 1000, http.MethodGet,
		adminURL+"/export"+rangeQuery+"&version="+partial.Export.Version, nil)
	assert.Contains(t, stalePartial.Body.String(), errBillingExportVersionChanged.Error())

	checkUSD := func(body string) {
		t.Helper()
		for _, value := range []string{"CNY", "人民币", "历史换算", "历史优惠无法核对"} {
			assert.NotContains(t, body, value)
		}
	}

	logQuery := fmt.Sprintf("?format=billing-v3&start_timestamp=%d&end_timestamp=%d", day.Unix(), day.AddDate(0, 0, 1).Unix()-1)
	for _, scope := range []struct {
		base string
		user int
	}{
		{"/api/organization/current", 1001},
		{fmt.Sprintf("/api/admin/organizations/%d", fixture.Organization.Id), 1000},
	} {
		logs := performOrganizationE2ERequest(t, router, fixture, scope.user, http.MethodGet, scope.base+"/billing/logs/display-export"+logQuery, nil)
		require.Equal(t, "text/csv; charset=utf-8", logs.Header().Get("Content-Type"), logs.Body.String())
		checkUSD(logs.Body.String())
		reader := csv.NewReader(strings.NewReader(strings.TrimPrefix(logs.Body.String(), "\xEF\xBB\xBF")))
		records, err := reader.ReadAll()
		require.NoError(t, err)
		require.Len(t, records, 4)
		assert.Equal(t, []string{"时间（北京时间）", "账号", "模型", "输入 Token", "输出 Token", "优惠金额", "日志记录金额", "金额单位", "原始计费额度"}, records[0])
		assert.Equal(t, []string{"", "0.00052800", "USD", "264"}, records[1][5:])
		assert.Equal(t, []string{"", "0.00100000", "USD", "500"}, records[2][5:])
		assert.Equal(t, []string{"0.00010000", "0.00090000", "USD", "450"}, records[3][5:])
		latest := performOrganizationE2ERequest(t, router, fixture, scope.user, http.MethodGet,
			scope.base+"/billing/logs/display-export"+strings.Replace(logQuery, "format=billing-v3&", "", 1), nil)
		require.Equal(t, "text/csv; charset=utf-8", latest.Header().Get("Content-Type"))
		reader = csv.NewReader(strings.NewReader(strings.TrimPrefix(latest.Body.String(), "\ufeff")))
		reader.FieldsPerRecord = -1
		records, err = reader.ReadAll()
		require.NoError(t, err)
		require.Len(t, records, 5)
		assert.Equal(t, []string{"文件格式版本", common.BillingReportFormat}, records[0][:2])
		assert.Equal(t, []string{"账期结束（含）", day.Format(time.DateOnly) + " 23:59:59"}, records[0][8:10])
		assert.Equal(t, []string{"", "0.00052800", "USD", "历史优惠无法核对", "", "缺历史换算依据", "264"}, records[2][5:])
		assert.Equal(t, []string{"0.00000000", "0.00100000", "USD", "", "", "缺历史换算依据", "500"}, records[3][5:])
		assert.Contains(t, records[4][9], "0.0063")

		for _, date := range []string{"2026-07-10", "2026-07-11"} {
			query := "?start_date=" + date + "&end_date=" + date
			invoice := getOrganizationE2EInvoice(t, router, fixture, scope.user, scope.base+"/invoice"+query)
			require.Equal(t, model.OrganizationInvoiceGenerationStatusReady, invoice.GenerationStatus)
			require.NotNil(t, invoice.Export)
			require.Equal(t, common.BillingReportFormat, invoice.Export.Format)
			exportURL := scope.base + "/invoice/export" + query
			download := performOrganizationE2ERequest(t, router, fixture, scope.user, http.MethodGet,
				exportURL+"&version="+invoice.Export.Version, nil)
			require.Equal(t, "text/csv; charset=utf-8", download.Header().Get("Content-Type"), download.Body.String())
			body := download.Body.String()
			assert.Contains(t, body, "币种,USD")
			assert.Contains(t, body, "文件格式版本,"+common.BillingReportFormat)
			assert.Contains(t, body, "# 计价详情")
			if date == "2026-07-10" {
				stale := performOrganizationE2ERequest(t, router, fixture, scope.user, http.MethodGet, exportURL+"&version=outdated", nil)
				assert.Contains(t, stale.Body.String(), errBillingExportVersionChanged.Error())
				assert.Contains(t, body, "优惠金额（账单 USD）,0.000100")
				assert.Contains(t, body, "csv-positive,组织约定价,0.9,0.001000,0.000100,0.000900")
				assert.Contains(t, body, "csv-zero,基础计价,1,0.001000,0.000000,0.001000,,,缺历史换算依据")
				assert.Contains(t, body, "0.006300")
			} else {
				assert.Contains(t, body, "优惠金额（账单 USD）,,计价说明,历史优惠无法核对")
				assert.Contains(t, body, "消费金额（账单 USD）,0.000528")
			}
		}
	}
}

func TestOrganizationE2EInvoiceUsesConfirmedConsumption(t *testing.T) {
	previousMaster := common.IsMasterNode
	common.IsMasterNode = true
	t.Cleanup(func() {
		common.IsMasterNode = previousMaster
	})
	fixture, router := setupOrganizationE2E(t)

	organizationId := fixture.Organization.Id
	require.NoError(t, model.DB.Create(&model.OrganizationInvoiceBaseline{
		OrganizationId: organizationId,
		StartMonth:     202607,
	}).Error)
	require.NoError(t, model.DB.Create(&[]model.OrganizationInvoiceAccountBaseline{
		{OrganizationId: organizationId, UserId: 1001},
		{OrganizationId: organizationId, UserId: 1002},
	}).Error)
	invoiceQuery := "start_date=2026-07-01&end_date=2026-07-31"
	require.NoError(t, model.LOG_DB.Create(&[]model.Log{
		{
			UserId: 1001, Username: "org-admin", CreatedAt: 1783332001,
			Type: model.LogTypeConsume, ModelName: "glm-5.2", Quota: 100,
			RequestId: "req-invoice-glm-52",
		},
		{
			UserId: 1002, Username: "org-member", CreatedAt: 1783332002,
			Type: model.LogTypeConsume, ModelName: "glm-5.1", Quota: 50,
			RequestId: "req-invoice-glm-51",
		},
		{
			UserId: 1002, Username: "org-member", CreatedAt: 1783332003,
			Type: model.LogTypeConsume, ModelName: "qwen3.7-max", Quota: 80,
			RequestId: "req-invoice-qwen",
		},
		{
			UserId: 1001, Username: "org-admin", CreatedAt: 1783332004,
			Type: model.LogTypeConsume, ModelName: "text-embedding-3-large", Quota: 40,
			RequestId: "req-invoice-vector-large",
		},
		{
			UserId: 1002, Username: "org-member", CreatedAt: 1783332005,
			Type: model.LogTypeConsume, ModelName: "text-embedding-v4", Quota: 20,
			RequestId: "req-invoice-vector-v4",
		},
		{
			UserId: 1001, Username: "org-admin", CreatedAt: 1783332006,
			Type: model.LogTypeConsume, ModelName: "gpt-4o", Quota: 30,
			RequestId: "req-invoice-gpt-4o",
		},
		{
			UserId: 1002, Username: "org-member", CreatedAt: 1783332007,
			Type: model.LogTypeConsume, ModelName: "glm-5-turbo", Quota: 25,
			RequestId: "req-invoice-glm-5-turbo",
		},
	}).Error)

	const base = "/api/organization/current/invoice"
	for _, path := range []string{base, base + "/status"} {
		memberResponse := performOrganizationE2ERequest(t, router, fixture, 1002, http.MethodGet, path+"?"+invoiceQuery, nil)
		memberBody := decodeOrganizationE2EResponse(t, memberResponse)
		assert.False(t, memberBody.Success)
		assert.Contains(t, memberBody.Message, "no organization management permission")
	}
	adminStatus := fmt.Sprintf("/api/admin/organizations/%d/invoice/status?%s", fixture.Organization.Id, invoiceQuery)
	assert.Equal(t, http.StatusUnauthorized, performOrganizationE2ERequest(t, router, fixture, 0, http.MethodGet, adminStatus, nil).Code)
	denied := performOrganizationE2ERequest(t, router, fixture, 1001, http.MethodGet, adminStatus, nil)
	assert.False(t, decodeOrganizationE2EResponse(t, denied).Success)
	missing := getOrganizationE2EInvoice(t, router, fixture, 1001, base+"?"+invoiceQuery)
	require.Equal(t, model.OrganizationInvoiceGenerationStatusUnavailable, missing.GenerationStatus)
	require.NotNil(t, missing.Coverage)
	assert.Equal(t, "none", missing.Coverage.Status)
	assert.Equal(t, [][2]string{{"2026-07-01", "2026-07-31"}}, missing.Coverage.MissingIntervals)
	assert.Empty(t, missing.GrossTotalAmountUSD)
	assert.Nil(t, missing.Export)
	assert.Nil(t, missing.Build)
	require.NotEmpty(t, missing.RecalculationToken)
	unpublished := decodeOrganizationE2EResponse(t, performOrganizationE2ERequest(t, router, fixture, 1001, http.MethodGet, base+"/export?"+invoiceQuery, nil))
	assert.False(t, unpublished.Success)
	assert.Equal(t, "No published invoice data for the selected period.", unpublished.Message)
	var registered int64
	require.NoError(t, model.DB.Model(&model.OrganizationInvoicePeriodSummary{}).Count(&registered).Error)
	assert.Zero(t, registered)

	requested := requireOrganizationE2ESuccess(t, performOrganizationE2ERequest(t, router, fixture, 1001, http.MethodPost, base+"/recalculate?"+invoiceQuery,
		map[string]any{"expected_token": missing.RecalculationToken}))
	queued := decodeOrganizationE2EData[model.OrganizationInvoice](t, requested)
	require.Equal(t, model.OrganizationInvoiceGenerationStatusGenerating, queued.GenerationStatus)
	status := requireOrganizationE2ESuccess(t, performOrganizationE2ERequest(t, router, fixture, 1001, http.MethodGet, base+"/status?"+invoiceQuery, nil))
	progress := decodeOrganizationE2EData[service.OrganizationInvoiceProgress](t, status)
	require.True(t, progress.Generating)
	require.NotEmpty(t, progress.Version)
	assert.Equal(t, queued.ProgressVersion, progress.Version)
	adminProgress := requireOrganizationE2ESuccess(t, performOrganizationE2ERequest(t, router, fixture, 1000, http.MethodGet, adminStatus, nil))
	assert.Equal(t, progress.Version, decodeOrganizationE2EData[service.OrganizationInvoiceProgress](t, adminProgress).Version)
	assert.NotContains(t, string(status.Data), "accounts")
	assert.NotContains(t, string(status.Data), "export")
	publishOrganizationE2EInvoiceDays(t, 31)
	currentInvoice := getOrganizationE2EInvoice(t, router, fixture, 1001, base+"?"+invoiceQuery)
	require.Equal(t, model.OrganizationInvoiceGenerationStatusReady, currentInvoice.GenerationStatus)
	require.NotNil(t, currentInvoice.Coverage)
	assert.Equal(t, "complete", currentInvoice.Coverage.Status)
	assert.Equal(t, [][2]string{{"2026-07-01", "2026-07-31"}}, currentInvoice.Coverage.CoveredIntervals)
	assert.Empty(t, currentInvoice.Coverage.MissingIntervals)
	assert.NotEqual(t, progress.Version, currentInvoice.ProgressVersion)
	assert.Equal(t, int64(765), currentInvoice.GrossTotalQuota)
	assert.Len(t, currentInvoice.Accounts, 2)
	for _, account := range currentInvoice.Accounts {
		assert.Contains(t, account.Username, "org-")
		assert.NotContains(t, account.DisplayName, "org-")
	}
	require.Len(t, currentInvoice.CategoryRows, 4)
	assert.Equal(t, "gpt", currentInvoice.CategoryRows[0].CategoryKey)
	assert.Equal(t, int64(450), currentInvoice.CategoryRows[0].GrossQuota)
	assert.Contains(t, currentInvoice.CategoryRows[0].Models, "gpt-4o")
	assert.Equal(t, "glm", currentInvoice.CategoryRows[1].CategoryKey)
	assert.Equal(t, int64(175), currentInvoice.CategoryRows[1].GrossQuota)
	assert.Equal(t, []string{"glm-5-turbo", "glm-5.1", "glm-5.2"}, currentInvoice.CategoryRows[1].Models)
	assert.Equal(t, "qwen", currentInvoice.CategoryRows[2].CategoryKey)
	assert.Equal(t, "vector", currentInvoice.CategoryRows[3].CategoryKey)
	overview := getOrganizationE2EInvoice(t, router, fixture, 1001, base+"?"+invoiceQuery+"&view=overview")
	require.True(t, overview.OverviewOnly)
	require.NotNil(t, overview.Export)
	assert.Equal(t, currentInvoice.Export, overview.Export)
	assert.Equal(t, currentInvoice.Accounts, overview.Accounts)
	assert.Equal(t, currentInvoice.GrossTotalAmountUSD, overview.GrossTotalAmountUSD)
	require.Len(t, overview.CategoryRows, len(currentInvoice.CategoryRows))
	require.Len(t, overview.ModelRows, len(currentInvoice.ModelRows))
	assert.Nil(t, overview.CategoryRows[0].AccountAmounts)
	assert.Nil(t, overview.ModelRows[0].AccountAmounts)
	assert.Nil(t, overview.Discounts)
	detailURL := base + "?" + invoiceQuery + "&view=details&version="
	details := getOrganizationE2EInvoice(t, router, fixture, 1001, detailURL+overview.Export.Version)
	assert.Nil(t, details.Accounts)
	assert.Equal(t, currentInvoice.CategoryRows, details.CategoryRows)
	assert.Equal(t, currentInvoice.ModelRows, details.ModelRows)
	assert.Equal(t, currentInvoice.Discounts, details.Discounts)
	for _, version := range []string{"", "stale"} {
		response := decodeOrganizationE2EResponse(t, performOrganizationE2ERequest(t, router, fixture, 1001, http.MethodGet, detailURL+version, nil))
		assert.False(t, response.Success)
		assert.Equal(t, "The invoice has changed. Refresh it before loading details.", response.Message)
	}
	// No exact monthly snapshot is needed. Retired fields in a published
	// day must not leak into the combined response or a legacy export.
	monthly, err := model.LookupOrganizationInvoiceSummary(organizationId, currentInvoice.Period, false)
	require.NoError(t, err)
	require.Nil(t, monthly)
	day, err := model.NewOrganizationInvoicePeriod("2026-07-06", "2026-07-06", time.Now())
	require.NoError(t, err)
	summary, err := model.LookupOrganizationInvoiceSummary(organizationId, day, true)
	require.NoError(t, err)
	require.NotNil(t, summary)
	var legacyPayload map[string]any
	decoded, err := model.DecodeOrganizationInvoiceSummary(*summary)
	require.NoError(t, err)
	legacyJSON, err := common.Marshal(decoded)
	require.NoError(t, err)
	require.NoError(t, common.Unmarshal(legacyJSON, &legacyPayload))
	legacyPayload["settled_total_amount_usd"] = "0.0013550000"
	category := legacyPayload["category_rows"].([]any)[1].(map[string]any)
	category["settled_amount_usd"] = "0.0001750000"
	category["factor"] = "0.5000"
	payload, err := common.Marshal(legacyPayload)
	require.NoError(t, err)
	require.NoError(t, model.DB.Model(summary).UpdateColumns(map[string]any{"payload": payload, "wallet_build_version": 1}).Error)
	for _, expected := range []int{1, 0} {
		count, err := model.MigrateOrganizationInvoiceDays(t.Context())
		require.NoError(t, err)
		assert.Equal(t, expected, count)
	}

	adminInvoiceResponse := requireOrganizationE2ESuccess(t, performOrganizationE2ERequest(
		t,
		router,
		fixture,
		1000,
		http.MethodGet,
		fmt.Sprintf("/api/admin/organizations/%d/invoice?%s", organizationId, invoiceQuery),
		nil,
	))
	adminInvoice := decodeOrganizationE2EData[model.OrganizationInvoice](t, adminInvoiceResponse)
	assert.Equal(t, currentInvoice.GrossTotalAmountUSD, adminInvoice.GrossTotalAmountUSD)
	assert.Equal(t, currentInvoice.Revision, adminInvoice.Revision)
	assert.NotContains(t, string(adminInvoiceResponse.Data), "settled_total_amount_usd")
	assert.NotContains(t, string(adminInvoiceResponse.Data), "settled_amount_usd")
	for _, path := range []string{
		"/api/organization/current/invoice/settlement-rules",
		fmt.Sprintf("/api/admin/organizations/%d/invoice/settlement-rules", organizationId),
	} {
		for _, method := range []string{http.MethodGet, http.MethodPut} {
			assert.Equal(t, http.StatusNotFound, performOrganizationE2ERequest(t, router, fixture, 1000, method, path, nil).Code)
		}
	}
	require.NotNil(t, adminInvoice.Export)
	legacyURL := fmt.Sprintf("/api/admin/organizations/%d/invoice/export?format=legacy&%s", organizationId, invoiceQuery)
	unversioned := decodeOrganizationE2EResponse(t, performOrganizationE2ERequest(t, router, fixture, 1000, http.MethodGet, legacyURL, nil))
	assert.False(t, unversioned.Success)
	assert.Equal(t, errBillingExportVersionChanged.Error(), unversioned.Message)
	legacyExport := performOrganizationE2ERequest(t, router, fixture, 1000, http.MethodGet, legacyURL+"&version="+adminInvoice.Export.Version, nil)
	require.Equal(t, http.StatusOK, legacyExport.Code)
	assert.Contains(t, legacyExport.Body.String(), "消费合计")
	assert.NotContains(t, legacyExport.Body.String(), "0.001355")

	rechargeTime := time.Date(2026, 7, 15, 12, 0, 0, 0, common.BeijingBillingLocation).Unix()
	require.NoError(t, model.DB.Create(&[]model.TopUp{
		{
			UserId:          1001,
			Amount:          2,
			Money:           1.25,
			CreditedQuota:   625_000,
			TradeNo:         "organization-e2e-stripe-topup",
			PaymentProvider: model.PaymentProviderStripe,
			CompleteTime:    rechargeTime,
			Status:          common.TopUpStatusSuccess,
		},
		{
			UserId:          1002,
			Amount:          2,
			Money:           1.8,
			TradeNo:         "organization-e2e-epay-unclassifiable",
			PaymentProvider: model.PaymentProviderEpay,
			Status:          common.TopUpStatusSuccess,
		},
	}).Error)
	invoiceBeforeRecalculation := getOrganizationE2EInvoice(t, router, fixture, 1001, base+"?"+invoiceQuery)
	refreshResponse := requireOrganizationE2ESuccess(t, performOrganizationE2ERequest(
		t,
		router,
		fixture,
		1001,
		http.MethodPost,
		"/api/organization/current/invoice/recalculate?"+invoiceQuery,
		map[string]any{"expected_token": invoiceBeforeRecalculation.RecalculationToken},
	))
	buildingInvoice := decodeOrganizationE2EData[model.OrganizationInvoice](t, refreshResponse)
	assert.Equal(t, model.OrganizationInvoiceGenerationStatusReady, buildingInvoice.GenerationStatus)
	require.NotNil(t, buildingInvoice.Build)
	assert.Equal(t, model.OrganizationInvoiceGenerationStatusGenerating, buildingInvoice.Build.Status)
	require.NotNil(t, buildingInvoice.Export)
	assert.False(t, buildingInvoice.Export.CanIssue)
	assert.True(t, buildingInvoice.PreviousPublication)
	assert.Equal(t, invoiceBeforeRecalculation.GrossTotalQuota, buildingInvoice.GrossTotalQuota)
	assert.Equal(t, invoiceBeforeRecalculation.SourceAsOf, buildingInvoice.SourceAsOf)
	duplicate := decodeOrganizationE2EResponse(t, performOrganizationE2ERequest(t, router, fixture, 1001,
		http.MethodPost, "/api/organization/current/invoice/recalculate?"+invoiceQuery,
		map[string]any{"expected_token": invoiceBeforeRecalculation.RecalculationToken}))
	assert.False(t, duplicate.Success)
	assert.Equal(t, "The invoice has changed. Refresh it before recalculating.", duplicate.Message)
	publishOrganizationE2EInvoiceDays(t, 31)
	exportedInvoice := getOrganizationE2EInvoice(t, router, fixture, 1001, base+"?"+invoiceQuery)
	require.NotNil(t, exportedInvoice.Export)
	assert.Nil(t, exportedInvoice.Build)
	assert.Equal(t, currentInvoice.GrossTotalQuota, exportedInvoice.GrossTotalQuota)
	var cachedSourceReads int
	countCachedSourceRead := func(tx *gorm.DB) {
		if tx.Statement.Table == "logs" || strings.Contains(tx.Statement.SQL.String(), "FROM logs") || strings.Contains(tx.Statement.SQL.String(), "FROM `logs`") {
			cachedSourceReads++
		}
	}
	require.NoError(t, model.LOG_DB.Callback().Query().Before("gorm:query").Register("invoice_cached_query", countCachedSourceRead))
	require.NoError(t, model.LOG_DB.Callback().Row().Before("gorm:row").Register("invoice_cached_row", countCachedSourceRead))
	cachedInvoiceResponse := requireOrganizationE2ESuccess(t, performOrganizationE2ERequest(t, router, fixture, 1001,
		http.MethodGet, "/api/organization/current/invoice?"+invoiceQuery, nil))
	require.NoError(t, model.LOG_DB.Callback().Query().Remove("invoice_cached_query"))
	require.NoError(t, model.LOG_DB.Callback().Row().Remove("invoice_cached_row"))
	assert.Zero(t, cachedSourceReads)
	assert.Equal(t, exportedInvoice.Revision, decodeOrganizationE2EData[model.OrganizationInvoice](t, cachedInvoiceResponse).Revision)
	legacyInvoice := decodeOrganizationE2EResponse(t, performOrganizationE2ERequest(t, router, fixture, 1001,
		http.MethodGet, "/api/organization/current/invoice?"+invoiceQuery+"&refresh=1", nil))
	assert.False(t, legacyInvoice.Success)
	assert.Contains(t, legacyInvoice.Message, "version-checked POST")
	completedRetry := decodeOrganizationE2EResponse(t, performOrganizationE2ERequest(t, router, fixture, 1001,
		http.MethodPost, "/api/organization/current/invoice/recalculate?"+invoiceQuery,
		map[string]any{"expected_token": invoiceBeforeRecalculation.RecalculationToken}))
	assert.False(t, completedRetry.Success)
	assert.Equal(t, "The invoice has changed. Refresh it before recalculating.", completedRetry.Message)
	deniedRecalculation := performOrganizationE2ERequest(t, router, fixture, 1002,
		http.MethodPost, "/api/organization/current/invoice/recalculate?"+invoiceQuery,
		map[string]any{"expected_token": exportedInvoice.RecalculationToken})
	assert.False(t, decodeOrganizationE2EResponse(t, deniedRecalculation).Success)
	exportedAccounts := make(map[string]model.OrganizationInvoiceAccount, len(exportedInvoice.Accounts))
	for _, account := range exportedInvoice.Accounts {
		exportedAccounts[account.Username] = account
	}

	exportResponse := performOrganizationE2ERequest(
		t,
		router,
		fixture,
		1001,
		http.MethodGet,
		"/api/organization/current/invoice/export?format=legacy&"+invoiceQuery+"&version="+exportedInvoice.Export.Version,
		nil,
	)
	require.Equal(t, http.StatusOK, exportResponse.Code)
	assert.Contains(t, exportResponse.Header().Get("Content-Disposition"), "organization-7001-invoice-review-2026-07-01-2026-07-31.csv")
	assert.NotContains(t, exportResponse.Body.String(), "用户当前余额")
	assert.Contains(t, exportResponse.Body.String(), "组织名称,"+fixture.Organization.Name)
	assert.Contains(t, exportResponse.Body.String(), "# 模型分类消费汇总")
	assert.Contains(t, exportResponse.Body.String(), "GLM（阿里云）")
	assert.Contains(t, exportResponse.Body.String(), "Qwen（阿里云）")
	assert.Contains(t, exportResponse.Body.String(), "向量")
	assert.Contains(t, exportResponse.Body.String(), "gpt-4o")
	assert.NotContains(t, exportResponse.Body.String(), "结算系数")
	assert.Contains(t, exportResponse.Body.String(), "真实姓名")
	assert.Contains(t, exportResponse.Body.String(), "org-admin display")
	assert.Contains(t, exportResponse.Body.String(), "org-member display")
	assert.NotContains(t, exportResponse.Body.String(), "org-admin display（org-admin）")
	assert.NotContains(t, exportResponse.Body.String(), "org-member display（org-member）")
	exportReader := csv.NewReader(strings.NewReader(strings.TrimPrefix(exportResponse.Body.String(), "\xEF\xBB\xBF")))
	exportReader.FieldsPerRecord = -1
	exportRecords, err := exportReader.ReadAll()
	require.NoError(t, err)
	var categoryHeader []string
	var previousBalanceAmounts []string
	var periodRechargeAmounts []string
	var consumptionAmounts []string
	var closingBalances []string
	for _, record := range exportRecords {
		if len(record) == 0 {
			continue
		}
		switch record[0] {
		case "模型类别":
			categoryHeader = record
		case "用户上期余额":
			previousBalanceAmounts = record
		case "用户当期流入金额":
			periodRechargeAmounts = record
		case "用户当期消费金额":
			consumptionAmounts = record
		case "用户期末余额":
			closingBalances = record
		}
	}
	require.NotNil(t, categoryHeader)
	require.NotNil(t, previousBalanceAmounts)
	require.NotNil(t, periodRechargeAmounts)
	require.NotNil(t, consumptionAmounts)
	require.NotNil(t, closingBalances)
	assert.Contains(t, categoryHeader, "org-admin")
	assert.Contains(t, categoryHeader, "org-member")
	assert.NotContains(t, categoryHeader, "org-admin display")
	assert.NotContains(t, categoryHeader, "org-member display")
	for column, username := range categoryHeader {
		account, ok := exportedAccounts[username]
		if !ok {
			continue
		}
		switch username {
		case "org-admin":
			assert.Equal(t, "1.250000", periodRechargeAmounts[column])
			assert.Equal(t, "0.000000", previousBalanceAmounts[column])
		case "org-member":
			assert.Equal(t, "0.000060", periodRechargeAmounts[column])
		}
		// Compare only published balances. A missing observation is neither
		// a zero nor the account's current wallet value.
		for _, balance := range []struct{ amount, cell string }{
			{account.Financials.OpeningBalanceAmountUSD, previousBalanceAmounts[column]},
			{account.Financials.ClosingBalanceAmountUSD, closingBalances[column]},
		} {
			if balance.amount == "" {
				assert.Equal(t, "incomplete", account.Financials.ReconciliationStatus)
				assert.Equal(t, "—", balance.cell)
				continue
			}
			expected, err := invoiceCSVAmount(balance.amount)
			require.NoError(t, err)
			assert.Equal(t, expected, balance.cell)
		}
		expectedConsumption, err := invoiceCSVAmount(account.GrossAmountUSD)
		require.NoError(t, err)
		assert.Equal(t, expectedConsumption, consumptionAmounts[column])
	}
	assert.NotContains(t, exportResponse.Body.String(), "组织 ID")
	assert.NotContains(t, exportResponse.Body.String(), "时区")
	assert.NotContains(t, exportResponse.Body.String(), "时间戳")
	assert.NotContains(t, exportResponse.Body.String(), "规则明细")
	assert.NotContains(t, exportResponse.Body.String(), "quota")
	exportedConsumption, err := invoiceCSVAmount(exportedInvoice.GrossTotalAmountUSD)
	require.NoError(t, err)
	assert.Contains(t, exportResponse.Body.String(), exportedConsumption)
}

func TestOrganizationE2EUsageSnapshotScopesAndChannelProjection(t *testing.T) {
	fixture, router := setupOrganizationE2E(t)
	const billingWindow = "start_timestamp=1782864000&end_timestamp=1783511999"
	var originalLog model.Log
	require.NoError(t, model.LOG_DB.Where("user_id = ? AND type = ? AND created_at >= ? AND created_at < ?", 1001, model.LogTypeConsume, 1782864000, 1783511999).First(&originalLog).Error)
	money, err := (model.BillingMoneySnapshot{ExchangeRate: "7.3", QuotaPerUnit: "500000"}).WithQuota(int64(originalLog.Quota))
	require.NoError(t, err)
	other := model.NewLogOther()
	other.SetPublic("money_snapshot", money)
	require.NoError(t, model.LOG_DB.Model(&model.Log{}).Where("id = ?", originalLog.Id).Update("other", other.JSONString()).Error)
	buildRegisteredUsageSnapshots := func() {
		for {
			snapshot, owner, err := model.ClaimNextOrganizationUsageBuild(context.Background(), 0)
			require.NoError(t, err)
			if snapshot == nil {
				return
			}
			require.NoError(t, model.RunOrganizationUsageBuild(context.Background(), snapshot, owner))
		}
	}

	registerResponse := requireOrganizationE2ESuccess(t, performOrganizationE2ERequest(
		t, router, fixture, 1001, http.MethodGet, "/api/organization/current/billing/usage?"+billingWindow, nil,
	))
	registered := decodeOrganizationE2EData[organizationUsageResponse](t, registerResponse)
	require.Equal(t, model.OrganizationUsageStatusBuilding, registered.Status)
	require.NotZero(t, registered.SnapshotId)
	for _, mode := range []string{"paused", "disabled"} {
		t.Run("existing_target_"+mode, func(t *testing.T) {
			if mode == "paused" {
				t.Setenv("ORGANIZATION_USAGE_PAUSED", "true")
			} else {
				t.Setenv("ORGANIZATION_USAGE_ENABLED_ORGS", "999999")
			}
			response := requireOrganizationE2ESuccess(t, performOrganizationE2ERequest(t, router, fixture, 1001, http.MethodGet,
				fmt.Sprintf("/api/organization/current/billing/usage?%s&snapshot_id=%d", billingWindow, registered.SnapshotId), nil))
			assert.Equal(t, organizationUsageStatusPaused, decodeOrganizationE2EData[organizationUsageResponse](t, response).Status)
			persisted, err := model.GetOrganizationUsageSnapshot(context.Background(), registered.SnapshotId)
			require.NoError(t, err)
			assert.Equal(t, model.OrganizationUsageStatusBuilding, persisted.Status)
			assert.Equal(t, registered.Revision, persisted.Revision)
		})
	}
	buildRegisteredUsageSnapshots()

	readyResponse := requireOrganizationE2ESuccess(t, performOrganizationE2ERequest(
		t, router, fixture, 1001, http.MethodGet, "/api/organization/current/billing/usage?"+billingWindow, nil,
	))
	ready := decodeOrganizationE2EData[organizationUsageResponse](t, readyResponse)
	require.Equal(t, model.OrganizationUsageStatusReady, ready.Status)
	require.NotNil(t, ready.Payload)
	assert.Equal(t, int64(420), ready.Payload.TotalQuota)
	assert.Equal(t, 3, int(ready.Payload.RequestCount))
	require.Len(t, ready.Payload.Channels, 2)
	// Status reads must expose a transient failure, never re-register it.
	require.NoError(t, model.DB.Model(&model.OrganizationUsageSnapshot{}).Where("id = ?", ready.SnapshotId).
		Updates(map[string]any{"status": model.OrganizationUsageStatusFailed, "failure_kind": model.OrganizationUsageFailureKindTransient}).Error)
	trackedResponse := requireOrganizationE2ESuccess(t, performOrganizationE2ERequest(t, router, fixture, 1001,
		http.MethodGet, fmt.Sprintf("/api/organization/current/billing/usage?%s&snapshot_id=%d", billingWindow, ready.SnapshotId), nil))
	tracked := decodeOrganizationE2EData[organizationUsageResponse](t, trackedResponse)
	assert.Equal(t, model.OrganizationUsageStatusFailed, tracked.Status)
	assert.Equal(t, ready.Revision, tracked.Revision)
	storedFailure, err := model.GetOrganizationUsageSnapshot(context.Background(), ready.SnapshotId)
	require.NoError(t, err)
	assert.Equal(t, model.OrganizationUsageStatusFailed, storedFailure.Status)
	assert.Equal(t, ready.Revision, storedFailure.Revision)
	var snapshotsBefore, snapshotsAfter int64
	require.NoError(t, model.DB.Model(&model.OrganizationUsageSnapshot{}).Count(&snapshotsBefore).Error)
	wrongTarget := performOrganizationE2ERequest(t, router, fixture, 1001, http.MethodGet,
		fmt.Sprintf("/api/organization/current/billing/usage?%s&model_name=another-scope&snapshot_id=%d", billingWindow, ready.SnapshotId), nil)
	assert.False(t, decodeOrganizationE2EResponse(t, wrongTarget).Success)
	require.NoError(t, model.DB.Model(&model.OrganizationUsageSnapshot{}).Count(&snapshotsAfter).Error)
	assert.Equal(t, snapshotsBefore, snapshotsAfter, "a status read must never register a missing identity")

	// Only the explicit version-checked POST retries a deterministic failure;
	// normal reads, including legacy refresh flags, preserve its generation.
	require.NoError(t, model.DB.Model(&model.OrganizationUsageSnapshot{}).Where("id = ?", ready.SnapshotId).
		Updates(map[string]any{"status": model.OrganizationUsageStatusFailed, "failure_kind": model.OrganizationUsageFailureKindData}).Error)
	retryResponse := requireOrganizationE2ESuccess(t, performOrganizationE2ERequest(
		t, router, fixture, 1001, http.MethodPost, "/api/organization/current/billing/usage/recalculate?"+billingWindow,
		map[string]any{"expected_snapshot_id": ready.SnapshotId, "expected_revision": ready.Revision},
	))
	retried := decodeOrganizationE2EData[organizationUsageResponse](t, retryResponse)
	require.Equal(t, model.OrganizationUsageStatusBuilding, retried.Status)
	buildRegisteredUsageSnapshots()
	readyResponse = requireOrganizationE2ESuccess(t, performOrganizationE2ERequest(
		t, router, fixture, 1001, http.MethodGet, "/api/organization/current/billing/usage?"+billingWindow, nil,
	))
	ready = decodeOrganizationE2EData[organizationUsageResponse](t, readyResponse)
	require.Equal(t, model.OrganizationUsageStatusReady, ready.Status)
	assert.EqualValues(t, 420, ready.Payload.TotalQuota)

	for _, state := range []string{organizationUsageStatusQueued, organizationUsageStatusPaused, "disabled"} {
		t.Run("waiting_target_"+state, func(t *testing.T) {
			if state == organizationUsageStatusPaused {
				t.Setenv("ORGANIZATION_USAGE_PAUSED", "true")
			} else if state == "disabled" {
				t.Setenv("ORGANIZATION_USAGE_ENABLED_ORGS", "999999")
			} else {
				t.Setenv("ORGANIZATION_USAGE_MAX_BUILDING_PER_ORG", "1")
				occupied, err := model.RegisterOrganizationUsageSnapshot(context.Background(), model.OrganizationUsageRequest{
					OrganizationId: fixture.Organization.Id, RangeStart: 1782864000, EffectiveEnd: 1783511999,
					Scope: model.OrganizationUsageScope{ModelName: "queue-occupant"},
				})
				require.NoError(t, err)
				require.NotNil(t, occupied)
				t.Cleanup(func() { require.NoError(t, model.DB.Delete(occupied).Error) })
			}
			var before int64
			require.NoError(t, model.DB.Model(&model.OrganizationUsageSnapshot{}).Count(&before).Error)
			waitingResponse := requireOrganizationE2ESuccess(t, performOrganizationE2ERequest(t, router, fixture, 1001,
				http.MethodGet, "/api/organization/current/billing/usage?"+billingWindow+"&model_name=tracking-pending", nil))
			waiting := decodeOrganizationE2EData[organizationUsageResponse](t, waitingResponse)
			expectedStatus := state
			if state == "disabled" {
				expectedStatus = organizationUsageStatusPaused
			}
			assert.Equal(t, expectedStatus, waiting.Status)
			assert.Zero(t, waiting.SnapshotId)
			assert.EqualValues(t, 1782864000, waiting.RangeStart)
			assert.EqualValues(t, 1783511999, waiting.RangeEnd)
			assert.EqualValues(t, 1783511999, waiting.RequestedEnd)
			var after int64
			require.NoError(t, model.DB.Model(&model.OrganizationUsageSnapshot{}).Count(&after).Error)
			assert.Equal(t, before, after)
		})
	}

	// Repeated queries read the same materialized generation without logs.
	var sourceReads int
	countSourceRead := func(tx *gorm.DB) {
		if tx.Statement.Table == "logs" || strings.Contains(tx.Statement.SQL.String(), "FROM logs") || strings.Contains(tx.Statement.SQL.String(), "FROM `logs`") {
			sourceReads++
		}
	}
	require.NoError(t, model.LOG_DB.Callback().Query().Before("gorm:query").Register("usage_cached_query", countSourceRead))
	require.NoError(t, model.LOG_DB.Callback().Row().Before("gorm:row").Register("usage_cached_row", countSourceRead))
	cachedResponse := requireOrganizationE2ESuccess(t, performOrganizationE2ERequest(t, router, fixture, 1001,
		http.MethodGet, "/api/organization/current/billing/usage?"+billingWindow, nil))
	require.NoError(t, model.LOG_DB.Callback().Query().Remove("usage_cached_query"))
	require.NoError(t, model.LOG_DB.Callback().Row().Remove("usage_cached_row"))
	assert.Zero(t, sourceReads)
	assert.Equal(t, ready.Revision, decodeOrganizationE2EData[organizationUsageResponse](t, cachedResponse).Revision)
	legacyResponse := performOrganizationE2ERequest(t, router, fixture, 1001,
		http.MethodGet, "/api/organization/current/billing/usage?"+billingWindow+"&refresh=1", nil)
	legacy := decodeOrganizationE2EResponse(t, legacyResponse)
	assert.False(t, legacy.Success)
	assert.Contains(t, legacy.Message, "version-checked POST")

	// The CSV reads the published generation, even when raw logs are no
	// longer available to the request's aggregation path.
	exportURL := fmt.Sprintf("/api/organization/current/billing/usage/export?%s&snapshot_id=%d&generation=%d", billingWindow, ready.SnapshotId, ready.PayloadGeneration)
	exportResponse := performOrganizationE2ERequest(t, router, fixture, 1001, http.MethodGet, exportURL, nil)
	require.Equal(t, "text/csv; charset=utf-8", exportResponse.Header().Get("Content-Type"))
	assert.Contains(t, exportResponse.Body.String(), "计费额度,420")
	assert.Contains(t, exportResponse.Body.String(), "已记录金额小计（CNY）,"+money.Amount+"00")
	assert.Contains(t, exportResponse.Body.String(), "缺少历史汇率的明细数,2")
	displayExport := performOrganizationE2ERequest(t, router, fixture, 1001, http.MethodGet, exportURL+"&format="+service.BillingDisplayCSVFormat, nil)
	require.Equal(t, "text/csv; charset=utf-8", displayExport.Header().Get("Content-Type"))
	assert.Contains(t, displayExport.Body.String(), "计费额度,420")
	assert.Contains(t, displayExport.Body.String(), "已记录金额小计（CNY）,"+money.Amount+"00")
	assert.NotContains(t, displayExport.Body.String(), "消费额度(quota)")
	assert.NotContains(t, displayExport.Body.String(), "# 消费明细")
	previousRate := operation_setting.USDExchangeRate
	t.Cleanup(func() { operation_setting.USDExchangeRate = previousRate })
	operation_setting.USDExchangeRate = 9
	afterRateChange := performOrganizationE2ERequest(t, router, fixture, 1001, http.MethodGet, exportURL, nil)
	assert.Equal(t, exportResponse.Body.String(), afterRateChange.Body.String())
	wrongGeneration := performOrganizationE2ERequest(t, router, fixture, 1001, http.MethodGet, exportURL+"0", nil)
	assert.False(t, decodeOrganizationE2EResponse(t, wrongGeneration).Success)
	wrongScope := performOrganizationE2ERequest(t, router, fixture, 1002, http.MethodGet, exportURL, nil)
	assert.False(t, decodeOrganizationE2EResponse(t, wrongScope).Success)
	wrongView := performOrganizationE2ERequest(t, router, fixture, 1001, http.MethodGet, exportURL+"&type=6", nil)
	assert.False(t, decodeOrganizationE2EResponse(t, wrongView).Success)

	t.Run("retains the exact published version during upgrade", func(t *testing.T) {
		record := model.DB.Model(&model.OrganizationUsageSnapshot{}).Where("id = ?", ready.SnapshotId)
		require.NoError(t, record.Update("version", model.OrganizationUsageCalculationVersion-1).Error)
		t.Cleanup(func() { require.NoError(t, record.Update("version", model.OrganizationUsageCalculationVersion).Error) })
		var occupied *model.OrganizationUsageSnapshot
		for _, paused := range []bool{true, false} {
			if paused {
				t.Setenv("ORGANIZATION_USAGE_PAUSED", "true")
			} else {
				t.Setenv("ORGANIZATION_USAGE_PAUSED", "false")
				t.Setenv("ORGANIZATION_USAGE_MAX_BUILDING_PER_ORG", "1")
				var err error
				occupied, err = model.RegisterOrganizationUsageSnapshot(t.Context(), model.OrganizationUsageRequest{
					OrganizationId: fixture.Organization.Id, RangeStart: ready.RangeStart, EffectiveEnd: ready.RangeEnd,
					Scope: model.OrganizationUsageScope{ModelName: "upgrade-queue-occupant"},
				})
				require.NoError(t, err)
				require.NotNil(t, occupied)
				t.Cleanup(func() { require.NoError(t, model.DB.Delete(occupied).Error) })
			}
			res := requireOrganizationE2ESuccess(t, performOrganizationE2ERequest(t, router, fixture, 1001,
				http.MethodGet, "/api/organization/current/billing/usage?"+billingWindow, nil))
			waiting := decodeOrganizationE2EData[organizationUsageResponse](t, res)
			assert.Zero(t, waiting.SnapshotId)
			require.NotNil(t, waiting.Payload)
			assert.EqualValues(t, 420, waiting.Payload.TotalQuota)
			assert.Equal(t, ready.SnapshotId, waiting.PayloadSnapshotId)
			assert.Equal(t, ready.PayloadGeneration, waiting.PayloadGeneration)
		}

		require.NoError(t, model.DB.Delete(occupied).Error)
		cleared := &model.OrganizationInvoiceLogRetention{Id: 1, ClearedBefore: ready.RangeStart + 1}
		require.NoError(t, model.DB.Create(cleared).Error)
		t.Cleanup(func() { require.NoError(t, model.DB.Delete(cleared).Error) })
		response := requireOrganizationE2ESuccess(t, performOrganizationE2ERequest(t, router, fixture, 1001, http.MethodGet,
			"/api/organization/current/billing/usage?"+billingWindow, nil))
		target := decodeOrganizationE2EData[organizationUsageResponse](t, response)
		require.NotZero(t, target.SnapshotId)
		assert.Equal(t, ready.SnapshotId, target.PayloadSnapshotId)
		persisted, owner, err := model.ClaimNextOrganizationUsageBuild(t.Context(), 0)
		require.NoError(t, err)
		require.NotNil(t, persisted)
		require.Equal(t, target.SnapshotId, persisted.Id)
		t.Cleanup(func() { require.NoError(t, model.DB.Delete(persisted).Error) })
		require.ErrorIs(t, model.RunOrganizationUsageBuild(t.Context(), persisted, owner), model.ErrOrganizationUsageBuildDataFailed)
		response = requireOrganizationE2ESuccess(t, performOrganizationE2ERequest(t, router, fixture, 1001, http.MethodGet,
			"/api/organization/current/billing/usage?"+billingWindow, nil))
		failed := decodeOrganizationE2EData[organizationUsageResponse](t, response)
		assert.Equal(t, model.OrganizationUsageStatusFailed, failed.Status)
		assert.Contains(t, failed.Error, "cleared")
		require.NotNil(t, failed.Payload)
		assert.EqualValues(t, 420, failed.Payload.TotalQuota)
		assert.Equal(t, ready.SnapshotId, failed.PayloadSnapshotId)

		exported := performOrganizationE2ERequest(t, router, fixture, 1001, http.MethodGet, exportURL, nil)
		require.Equal(t, "text/csv; charset=utf-8", exported.Header().Get("Content-Type"))
		assert.Contains(t, exported.Body.String(), "旧版已发布")
		assert.Contains(t, exported.Body.String(), "计费额度,420")
		forbidden := performOrganizationE2ERequest(t, router, fixture, 1002, http.MethodGet, exportURL, nil)
		assert.False(t, decodeOrganizationE2EResponse(t, forbidden).Success)
	})

	// A member without billing-channel permission is scoped to their own
	// usage and must not receive channel facts through the snapshot.
	memberRegisterResponse := requireOrganizationE2ESuccess(t, performOrganizationE2ERequest(
		t, router, fixture, 1002, http.MethodGet, "/api/organization/current/billing/usage?"+billingWindow, nil,
	))
	memberRegistered := decodeOrganizationE2EData[organizationUsageResponse](t, memberRegisterResponse)
	require.NotEqual(t, registered.SnapshotId, memberRegistered.SnapshotId, "member scope is its own snapshot identity")
	buildRegisteredUsageSnapshots()

	memberReadyResponse := requireOrganizationE2ESuccess(t, performOrganizationE2ERequest(
		t, router, fixture, 1002, http.MethodGet, "/api/organization/current/billing/usage?"+billingWindow, nil,
	))
	memberReady := decodeOrganizationE2EData[organizationUsageResponse](t, memberReadyResponse)
	require.Equal(t, model.OrganizationUsageStatusReady, memberReady.Status)
	require.NotNil(t, memberReady.Payload)
	assert.Equal(t, int64(300), memberReady.Payload.TotalQuota, "member sees only their own usage")
	assert.Equal(t, 1, memberReady.Payload.MemberCount)
	assert.Empty(t, memberReady.Payload.Channels, "members must not receive channel usage")
	assert.False(t, memberReady.Payload.ChannelsTruncated)
	memberTracked := requireOrganizationE2ESuccess(t, performOrganizationE2ERequest(t, router, fixture, 1002, http.MethodGet,
		fmt.Sprintf("/api/organization/current/billing/usage?%s&snapshot_id=%d", billingWindow, memberReady.SnapshotId), nil))
	assert.Empty(t, decodeOrganizationE2EData[organizationUsageResponse](t, memberTracked).Payload.Channels)
	forbiddenTrack := performOrganizationE2ERequest(t, router, fixture, 1002, http.MethodGet,
		fmt.Sprintf("/api/organization/current/billing/usage?%s&snapshot_id=%d", billingWindow, ready.SnapshotId), nil)
	assert.False(t, decodeOrganizationE2EResponse(t, forbiddenTrack).Success)
	// Supplying another scope's snapshot id cannot rebuild it or leak its payload.
	memberRecalculation := requireOrganizationE2ESuccess(t, performOrganizationE2ERequest(t, router, fixture, 1002,
		http.MethodPost, "/api/organization/current/billing/usage/recalculate?"+billingWindow,
		map[string]any{"expected_snapshot_id": ready.SnapshotId, "expected_revision": ready.Revision}))
	memberOnly := decodeOrganizationE2EData[organizationUsageResponse](t, memberRecalculation)
	assert.Equal(t, memberReady.SnapshotId, memberOnly.SnapshotId)
	assert.Empty(t, memberOnly.Payload.Channels)
	protected, err := model.GetOrganizationUsageSnapshot(context.Background(), ready.SnapshotId)
	require.NoError(t, err)
	assert.Equal(t, ready.Revision, protected.Revision)
	assert.Equal(t, model.OrganizationUsageStatusReady, protected.Status)

	// The user-side cursor page applies the same member scope; channel facts
	// are stripped for callers without channel visibility.
	memberLogsResponse := requireOrganizationE2ESuccess(t, performOrganizationE2ERequest(
		t, router, fixture, 1002, http.MethodGet,
		"/api/organization/current/billing/logs/cursor?"+billingWindow+"&page_size=1", nil,
	))
	memberLogs := decodeOrganizationE2EData[model.OrganizationUsageLogPage](t, memberLogsResponse)
	require.Len(t, memberLogs.Items, 1)
	assert.Equal(t, 70, memberLogs.Items[0].Quota, "newest in-window member log first")
	assert.Zero(t, memberLogs.Items[0].ChannelId, "members must not receive channel facts through the cursor page")
	require.True(t, memberLogs.HasMore)
	require.NotEmpty(t, memberLogs.NextCursor)

	secondPageResponse := requireOrganizationE2ESuccess(t, performOrganizationE2ERequest(
		t, router, fixture, 1002, http.MethodGet,
		"/api/organization/current/billing/logs/cursor?"+billingWindow+"&page_size=1&cursor="+memberLogs.NextCursor, nil,
	))
	secondPage := decodeOrganizationE2EData[model.OrganizationUsageLogPage](t, secondPageResponse)
	require.Len(t, secondPage.Items, 1)
	assert.Equal(t, 230, secondPage.Items[0].Quota)
	assert.False(t, secondPage.HasMore, "logs outside the member window never enter the page")
	assert.Empty(t, secondPage.NextCursor)

	defaultEndResponse := requireOrganizationE2ESuccess(t, performOrganizationE2ERequest(t, router, fixture, 1002, http.MethodGet,
		"/api/organization/current/billing/logs/cursor?start_timestamp=1782864000&page_size=1&cursor="+memberLogs.NextCursor, nil))
	defaultEndPage := decodeOrganizationE2EData[model.OrganizationUsageLogPage](t, defaultEndResponse)
	assert.Equal(t, memberLogs.RangeEnd, defaultEndPage.RangeEnd)
	require.Len(t, defaultEndPage.Items, 1)
	assert.Equal(t, secondPage.Items[0].Id, defaultEndPage.Items[0].Id)

	// A cursor is bound to the exact range it was issued for.
	replayResponse := performOrganizationE2ERequest(
		t, router, fixture, 1002, http.MethodGet,
		"/api/organization/current/billing/logs/cursor?start_timestamp=1782864000&end_timestamp=1783425599&cursor="+memberLogs.NextCursor, nil,
	)
	require.Equal(t, http.StatusOK, replayResponse.Code)
	assert.False(t, decodeOrganizationE2EResponse(t, replayResponse).Success)

	// A billing viewer keeps channel facts on the same endpoint.
	viewerLogsResponse := requireOrganizationE2ESuccess(t, performOrganizationE2ERequest(
		t, router, fixture, 1001, http.MethodGet,
		"/api/organization/current/billing/logs/cursor?"+billingWindow+"&page_size=1", nil,
	))
	viewerLogs := decodeOrganizationE2EData[model.OrganizationUsageLogPage](t, viewerLogsResponse)
	require.Len(t, viewerLogs.Items, 1)
	assert.NotZero(t, viewerLogs.Items[0].ChannelId, "billing viewers keep channel facts")
}

func TestOrganizationUsageCurrentBucketBoundaries(t *testing.T) {
	beijing := common.BeijingBillingLocation
	now := time.Date(2026, 10, 18, 14, 2, 37, 0, beijing).Unix()
	day := time.Date(2026, 10, 18, 0, 0, 0, 0, beijing).Unix()
	for _, test := range []struct {
		name      string
		end, want int64
	}{
		{"open", 0, model.OrganizationUsageBucketTarget(now)},
		{"explicit today", day + 86400, model.OrganizationUsageBucketTarget(now)},
		{"already ended exact period", day + 12*3600, day + 12*3600},
	} {
		t.Run(test.name, func(t *testing.T) {
			request, ok := organizationUsageRequestAt(1, model.OrganizationBillingFilters{StartTimestamp: day, EndTimestamp: test.end}, now)
			require.True(t, ok)
			assert.Equal(t, test.want, request.EffectiveEnd)
			assert.Equal(t, test.end, request.RequestedEnd)
		})
	}
	monthEnd := time.Date(2026, 10, 1, 0, 0, 0, 0, beijing).Unix()
	historical, ok := organizationUsageRequestAt(1, model.OrganizationBillingFilters{EndTimestamp: monthEnd}, now)
	require.True(t, ok)
	assert.Equal(t, time.Date(2026, 9, 1, 0, 0, 0, 0, beijing).Unix(), historical.RangeStart)

	midnight := time.Date(2026, 11, 1, 0, 0, 0, 0, beijing).Unix()
	request, ok := organizationUsageRequestAt(1, model.OrganizationBillingFilters{}, midnight)
	require.True(t, ok)
	assert.Equal(t, midnight, request.RangeStart)
	assert.Equal(t, midnight, request.EffectiveEnd)
}
