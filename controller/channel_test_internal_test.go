package controller

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"sync/atomic"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/pkg/billingexpr"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/config"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/QuantumNous/new-api/types"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGetChannelDefaultBaseURLsUsesBuiltInDefaults(t *testing.T) {
	originalBaseURLs := constant.ChannelBaseURLs
	constant.ChannelBaseURLs = append([]string(nil), originalBaseURLs...)
	constant.ChannelBaseURLs[constant.ChannelTypeDeepSeek] = "https://deepseek.server.example"
	t.Cleanup(func() {
		constant.ChannelBaseURLs = originalBaseURLs
	})

	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/channel/default_base_urls", nil)
	GetChannelDefaultBaseURLs(c)

	require.Equal(t, http.StatusOK, recorder.Code)
	var response struct {
		Success bool           `json:"success"`
		Data    map[int]string `json:"data"`
	}
	require.NoError(t, common.Unmarshal(recorder.Body.Bytes(), &response))
	require.True(t, response.Success)
	assert.Equal(t, "https://deepseek.server.example", response.Data[constant.ChannelTypeDeepSeek])
	assert.Equal(t, "https://api.openai.com", response.Data[constant.ChannelTypeOpenAI])
	assert.NotContains(t, response.Data, constant.ChannelTypeAzure)
	assert.NotContains(t, response.Data, constant.ChannelTypeNewAPI)
	assert.NotContains(t, response.Data, constant.ChannelTypeTaskPlugin)
}

func TestValidateChannelProxy(t *testing.T) {
	tests := []struct {
		name    string
		proxy   string
		wantErr bool
	}{
		{name: "empty"},
		{name: "http", proxy: "http://proxy.example:8080"},
		{name: "https", proxy: "https://proxy.example:8443"},
		{name: "socks5", proxy: "socks5://proxy.example"},
		{name: "socks5h", proxy: "socks5h://proxy.example:1080/"},
		{name: "unsupported", proxy: "ftp://proxy.example", wantErr: true},
		{name: "path", proxy: "socks5://proxy.example:1080/path", wantErr: true},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			setting, err := common.Marshal(dto.ChannelSettings{Proxy: test.proxy})
			require.NoError(t, err)
			channel := &model.Channel{
				Type:    constant.ChannelTypeOpenAI,
				Setting: common.GetPointer(string(setting)),
			}

			err = validateChannel(channel, false)

			if test.wantErr {
				require.ErrorContains(t, err, "invalid channel proxy")
				return
			}
			require.NoError(t, err)
		})
	}
}

func TestValidateChannelRequiresNewAPIBaseURL(t *testing.T) {
	tests := []struct {
		name    string
		baseURL *string
		wantErr bool
	}{
		{name: "missing", wantErr: true},
		{name: "blank", baseURL: common.GetPointer("  "), wantErr: true},
		{name: "configured", baseURL: common.GetPointer("https://new-api.example")},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			channel := &model.Channel{
				Type:    constant.ChannelTypeNewAPI,
				BaseURL: test.baseURL,
			}

			err := validateChannel(channel, false)

			if test.wantErr {
				require.ErrorContains(t, err, "New API channel base URL cannot be empty")
				return
			}
			require.NoError(t, err)
		})
	}
}

func TestNewAPIChannelRegistration(t *testing.T) {
	apiType, ok := common.ChannelType2APIType(constant.ChannelTypeNewAPI)

	require.True(t, ok)
	assert.Equal(t, constant.APITypeNewAPI, apiType)
	assert.Equal(t, "New API", constant.GetChannelTypeName(constant.ChannelTypeNewAPI))
	require.Greater(t, len(constant.ChannelBaseURLs), constant.ChannelTypeNewAPI)
	assert.Empty(t, constant.ChannelBaseURLs[constant.ChannelTypeNewAPI])
}

func TestResponsesCompactChannelSupport(t *testing.T) {
	tests := []struct {
		name        string
		channelType int
		apiType     int
		want        bool
	}{
		{name: "OpenAI", channelType: constant.ChannelTypeOpenAI, apiType: constant.APITypeOpenAI, want: true},
		{name: "Azure", channelType: constant.ChannelTypeAzure, apiType: constant.APITypeOpenAI, want: true},
		{name: "Codex", channelType: constant.ChannelTypeCodex, apiType: constant.APITypeCodex, want: true},
		{name: "Advanced Custom", channelType: constant.ChannelTypeAdvancedCustom, apiType: constant.APITypeAdvancedCustom, want: true},
		{name: "Sub2API", channelType: constant.ChannelTypeSub2API, apiType: constant.APITypeSub2API, want: true},
		{name: "New API", channelType: constant.ChannelTypeNewAPI, apiType: constant.APITypeNewAPI, want: true},
		{name: "Anthropic", channelType: constant.ChannelTypeAnthropic, apiType: constant.APITypeAnthropic, want: false},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			assert.Equal(t, test.want, common.SupportsResponsesCompact(test.channelType, test.apiType))
		})
	}
}

func TestMultiprotocolGatewayEndpointTypes(t *testing.T) {
	want := []constant.EndpointType{
		constant.EndpointTypeOpenAI,
		constant.EndpointTypeOpenAIResponse,
		constant.EndpointTypeOpenAIResponseCompact,
		constant.EndpointTypeAnthropic,
		constant.EndpointTypeGemini,
		constant.EndpointTypeOpenAIAlphaSearch,
	}

	assert.Equal(t, want, common.GetEndpointTypesByChannelType(constant.ChannelTypeNewAPI, "gpt-5"))
	assert.Equal(t, want, common.GetEndpointTypesByChannelType(constant.ChannelTypeSub2API, "gpt-5"))
}

func TestCopyChannelRejectsInvalidLegacyProxySettings(t *testing.T) {
	db := setupModelListControllerTestDB(t)
	settingBytes, err := common.Marshal(dto.ChannelSettings{
		Proxy: "socks5://proxy.example/legacy-path",
	})
	require.NoError(t, err)
	setting := string(settingBytes)
	origin := &model.Channel{
		Type:    constant.ChannelTypeOpenAI,
		Name:    "legacy proxy channel",
		Key:     "test-key",
		Models:  "gpt-test",
		Group:   "default",
		Setting: &setting,
	}
	require.NoError(t, db.Create(origin).Error)

	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Params = gin.Params{{Key: "id", Value: fmt.Sprintf("%d", origin.Id)}}
	ctx.Request = httptest.NewRequest(http.MethodPost, "/api/channel/copy", nil)

	CopyChannel(ctx)

	assert.Contains(t, recorder.Body.String(), "invalid channel settings")
	var channelCount int64
	require.NoError(t, db.Model(&model.Channel{}).Count(&channelCount).Error)
	assert.Equal(t, int64(1), channelCount)
}

func TestDeleteChannelResetsProxyCacheWhenPreReadFails(t *testing.T) {
	db := setupModelListControllerTestDB(t)
	require.NoError(t, db.AutoMigrate(&model.Log{}, &model.AuditLog{}))
	service.ResetProxyClientCache()
	t.Cleanup(service.ResetProxyClientCache)

	proxyURL := "http://proxy.example:8080"
	beforeDelete, err := service.GetHttpClientWithProxy(proxyURL)
	require.NoError(t, err)

	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Params = gin.Params{{Key: "id", Value: "999999"}}
	ctx.Request = httptest.NewRequest(http.MethodDelete, "/api/channel/999999", nil)

	DeleteChannel(ctx)

	assert.Contains(t, recorder.Body.String(), `"success":true`)
	afterDelete, err := service.GetHttpClientWithProxy(proxyURL)
	require.NoError(t, err)
	assert.NotSame(t, beforeDelete, afterDelete)
}

func TestDeleteChannelBatchReportsAndAuditsActualDeletedCount(t *testing.T) {
	db := setupModelListControllerTestDB(t)
	require.NoError(t, db.AutoMigrate(&model.Log{}, &model.AuditLog{}))
	channel := &model.Channel{Name: "existing", Key: "test-key"}
	require.NoError(t, db.Create(channel).Error)

	requestBody, err := common.Marshal(ChannelBatch{Ids: []int{channel.Id, 999999}})
	require.NoError(t, err)
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(http.MethodDelete, "/api/channel/batch", bytes.NewReader(requestBody))
	ctx.Request.Header.Set("Content-Type", "application/json")

	DeleteChannelBatch(ctx)

	var response struct {
		Success bool  `json:"success"`
		Data    int64 `json:"data"`
	}
	require.NoError(t, common.Unmarshal(recorder.Body.Bytes(), &response))
	assert.True(t, response.Success)
	assert.Equal(t, int64(1), response.Data)

	var auditLog model.AuditLog
	require.NoError(t, db.Order("id desc").First(&auditLog).Error)
	var auditData struct {
		Operation struct {
			Params map[string]any `json:"params"`
		} `json:"op"`
	}
	encodedAudit, err := common.Marshal(auditLog.Other)
	require.NoError(t, err)
	require.NoError(t, common.Unmarshal(encodedAudit, &auditData))
	assert.Equal(t, float64(1), auditData.Operation.Params["count"])
}

func TestResolveChannelTestUserIDUsesRequestUser(t *testing.T) {
	gin.SetMode(gin.TestMode)
	ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
	ctx.Set("id", 2)

	userID, err := resolveChannelTestUserID(ctx)

	require.NoError(t, err)
	require.Equal(t, 2, userID)
}

func TestChannelTestEstimate(t *testing.T) {
	cached := &dto.Usage{
		PromptTokens: 100, CompletionTokens: 20, TotalTokens: 120,
		PromptTokensDetails: dto.InputTokenDetails{CachedTokens: 40},
	}
	for _, tc := range []struct {
		name  string
		expr  string
		usage *dto.Usage
		want  *int
	}{
		{name: "legacy ratios with cache", usage: cached, want: common.GetPointer(260)},
		{name: "expression excludes cache from ordinary input", expr: `tier("base", p * 4 + cr + c * 8)`, usage: cached, want: common.GetPointer(220)},
		{name: "fixed request without tokens", expr: `tier("request", fixed(0.01))`, usage: &dto.Usage{}, want: common.GetPointer(5000)},
		{name: "explicit free request", expr: `tier("free", fixed(0))`, usage: cached, want: common.GetPointer(0)},
		{name: "missing token usage", usage: &dto.Usage{}},
		{name: "invalid cache write", usage: &dto.Usage{PromptTokens: 12, PromptTokensDetails: dto.InputTokenDetails{CacheWriteTokens: -1}}},
		{name: "invalid combined count", expr: `tier("request", fixed(0.01))`, usage: &dto.Usage{PromptTokens: common.MaxQuota, CompletionTokens: 1}},
		{name: "evaluation failed", expr: `p > 0 ? tier("error", param("missing") * p) : tier("request", fixed(0.01))`, usage: cached},
		{name: "saturated charge", usage: &dto.Usage{PromptTokens: common.MaxQuota, TotalTokens: common.MaxQuota}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			info := &relaycommon.RelayInfo{IsChannelTest: true, OriginModelName: "test-model"}
			info.PriceData.GroupRatioInfo.GroupRatio = 1
			if tc.expr == "" {
				info.PriceData.ModelRatio = 2
				info.PriceData.CompletionRatio = 3
				info.PriceData.CacheRatio = 0.25
			} else {
				info.TieredBillingSnapshot = &billingexpr.BillingSnapshot{
					BillingMode: "tiered_expr", ExprString: tc.expr, ExprHash: billingexpr.ExprHashString(tc.expr),
					QuotaPerUnit: 500_000, GroupRatio: 1,
				}
			}
			assert.Equal(t, tc.want, service.EstimateChannelTestUsage(c, info, tc.usage).EstimatedQuota)
		})
	}
}

func TestChannelTestDiagnosticsDoNotChargeAccount(t *testing.T) {
	previousQuota := common.QuotaPerUnit
	common.QuotaPerUnit = 500_000
	t.Cleanup(func() { common.QuotaPerUnit = previousQuota })
	for _, dialect := range []struct{ kind, env string }{{"sqlite", ""}, {"mysql", "TEST_MYSQL_DSN"}, {"postgres", "TEST_POSTGRES_DSN"}} {
		t.Run(dialect.kind, func(t *testing.T) {
			if dialect.env != "" && os.Getenv(dialect.env) == "" {
				t.Skip("set " + dialect.env + " to run this database")
			}
			checkChannelTestDiagnostics(t, dialect.kind, os.Getenv(dialect.env))
		})
	}
}

func checkChannelTestDiagnostics(t *testing.T, kind, dsn string) {
	t.Helper()
	db := modelManagementDB(t, kind, dsn)
	require.NoError(t, db.AutoMigrate(&model.ChannelBillAttempt{}, &model.ChannelBillDay{}, &model.Log{}))
	user := &model.User{Username: "test-operator", Status: common.UserStatusEnabled, Group: "default", Quota: 12345}
	require.NoError(t, db.Create(user).Error)
	require.NoError(t, config.GlobalConfig.LoadFromDB(map[string]string{
		"billing_setting.billing_mode": `{"test-chat":"tiered_expr"}`,
		"billing_setting.billing_expr": `{"test-chat":"tier(\"base\", p * 2 + c * 4)"}`,
	}))
	service.InitHttpClient()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Stream bool `json:"stream"`
		}
		assert.NoError(t, common.DecodeJson(r.Body, &body))
		if body.Stream {
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = fmt.Fprintln(w, `data: {"id":"test","model":"test-chat","choices":[{"delta":{"content":"hi"}}]}`)
			_, _ = fmt.Fprintln(w, `data: {"id":"test","model":"test-chat","choices":[],"usage":{"prompt_tokens":7,"completion_tokens":1,"total_tokens":8}}`)
			_, _ = fmt.Fprintln(w, "data: [DONE]")
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/failed/v1/chat/completions" {
			w.WriteHeader(http.StatusBadGateway)
			_, _ = w.Write([]byte(`{"error":{"message":"unavailable","type":"upstream_error"}}`))
			return
		}
		if r.URL.Path == "/fallback/v1/chat/completions" {
			_, _ = w.Write([]byte(`{"model":"test-chat","choices":[{"message":{"content":"hi"}}],"usage":{"completion_tokens":4}}`))
			return
		}
		_, _ = w.Write([]byte(`{"model":"test-chat","choices":[{"message":{"content":"hi"}}],"usage":{"prompt_tokens":12,"completion_tokens":3,"total_tokens":15,"cost":12.34}}`))
	}))
	defer server.Close()
	channel := &model.Channel{Id: 17, Type: constant.ChannelTypeOpenAI, Models: "test-chat", Key: "test-key", BaseURL: &server.URL}
	result := testChannel(t.Context(), channel, user.Id, "test-chat", "", false)
	require.NoError(t, result.localErr)
	viewer, _ := gin.CreateTestContext(httptest.NewRecorder())
	log := result.usageLog(viewer)
	require.NotNil(t, log)
	require.NotEmpty(t, log.RequestID)
	assert.Equal(t, common.GetPointer(18), log.EstimatedQuota)
	assert.Zero(t, log.ChargedQuota)
	assert.Empty(t, log.ProviderCostUSD)
	var attempt model.ChannelBillAttempt
	require.NoError(t, db.Where("request = ?", log.RequestID).First(&attempt).Error)
	assert.Equal(t, "test_completed", attempt.Outcome)
	assert.EqualValues(t, 12, attempt.Prompt)
	assert.EqualValues(t, 3, attempt.Completion)

	stream := testChannel(t.Context(), channel, user.Id, "test-chat", "", true)
	require.NoError(t, stream.localErr)
	streamLog := stream.usageLog(viewer)
	require.NotNil(t, streamLog)
	assert.NotEqual(t, log.RequestID, streamLog.RequestID)
	assert.Equal(t, common.GetPointer(9), streamLog.EstimatedQuota)
	assert.False(t, streamLog.TokensEstimated)

	channel.BaseURL = common.GetPointer(server.URL + "/fallback")
	fallback := testChannel(t.Context(), channel, user.Id, "test-chat", "", false)
	require.NoError(t, fallback.localErr)
	fallbackLog := fallback.usageLog(viewer)
	require.NotNil(t, fallbackLog)
	assert.True(t, fallbackLog.TokensEstimated)
	assert.Nil(t, fallbackLog.PromptTokens)
	assert.Equal(t, common.GetPointer(4), fallbackLog.CompletionTokens)
	assert.Nil(t, fallbackLog.EstimatedQuota)

	channel.BaseURL = common.GetPointer(server.URL + "/failed")
	failed := testChannel(t.Context(), channel, user.Id, "test-chat", "", false)
	require.Error(t, failed.localErr)
	failedLog := failed.usageLog(viewer)
	require.NotNil(t, failedLog)
	assert.Zero(t, failedLog.ChargedQuota)
	assert.Nil(t, failedLog.EstimatedQuota)
	assert.Nil(t, failedLog.PromptTokens)
	var failedAttempt model.ChannelBillAttempt
	require.NoError(t, db.Where("request = ?", failedLog.RequestID).First(&failedAttempt).Error)
	assert.Equal(t, "upstream_error", failedAttempt.Outcome)

	var after model.User
	require.NoError(t, db.First(&after, user.Id).Error)
	assert.Equal(t, user.Quota, after.Quota)
	assert.Zero(t, after.UsedQuota)
	var customerLogs int64
	require.NoError(t, db.Model(&model.Log{}).Where("type = ?", model.LogTypeConsume).Count(&customerLogs).Error)
	assert.Zero(t, customerLogs)
}

func TestChannelTestUsageLogProviderCostVisibility(t *testing.T) {
	info := &relaycommon.RelayInfo{
		IsChannelTest: true, RequestId: "test-request", OriginModelName: "test-model",
		PriceData: types.PriceData{ModelRatio: 1, CompletionRatio: 2, GroupRatioInfo: types.GroupRatioInfo{GroupRatio: 1}},
	}
	usage := &dto.Usage{PromptTokens: 10, CompletionTokens: 2, TotalTokens: 12}
	cost := &model.ChannelBillCost{Source: "provider", Original: "0.00000123456789", Currency: "USD", Reference: "private-receipt"}
	for _, tc := range []struct {
		name    string
		role    int
		session bool
		cost    *model.ChannelBillCost
		visible bool
	}{
		{"root session", common.RoleRootUser, true, cost, true},
		{"root without session", common.RoleRootUser, false, cost, false},
		{"admin session", common.RoleAdminUser, true, cost, false},
		{"non-USD receipt", common.RoleRootUser, true, &model.ChannelBillCost{Source: "provider", Original: cost.Original, Currency: "CNY"}, false},
		{"estimated cost", common.RoleRootUser, true, &model.ChannelBillCost{Source: "estimate", Original: cost.Original, Currency: "USD"}, false},
		{"no provider receipt", common.RoleRootUser, true, nil, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			c.Set("id", 7)
			c.Set("role", tc.role)
			if tc.session {
				c.Set("session_id", "test-session")
				c.Set("session_version", int64(1))
				c.Set("auth_version", int64(1))
			} else {
				c.Set("access_token_identity", service.AuthIdentity{UserID: 7, SessionID: "pat", SessionVersion: 1, UserAuthVersion: 1})
			}
			result := testResult{context: c, info: info, usage: usage, cost: tc.cost}
			data, err := common.Marshal(result.usageLog(c))
			require.NoError(t, err)
			var log map[string]any
			require.NoError(t, common.Unmarshal(data, &log))
			assert.Subset(t, log, map[string]any{
				"request_id": "test-request", "prompt_tokens": float64(10), "completion_tokens": float64(2),
				"estimated_quota": float64(14), "charged_quota": float64(0),
			})
			assert.NotContains(t, string(data), cost.Reference)
			if tc.visible {
				assert.Equal(t, cost.Original, log["provider_cost_usd"])
			} else {
				assert.NotContains(t, log, "provider_cost_usd")
				assert.NotContains(t, string(data), cost.Original)
			}
		})
	}
}

func TestSelectChannelsForAutomaticTestPassiveRecoveryOnlyUsesAutoDisabled(t *testing.T) {
	channels := []*model.Channel{
		{Id: 1, Status: common.ChannelStatusEnabled},
		{Id: 2, Status: common.ChannelStatusAutoDisabled},
		{Id: 3, Status: common.ChannelStatusManuallyDisabled},
	}

	selected := selectChannelsForAutomaticTest(channels, operation_setting.ChannelTestModePassiveRecovery)

	require.Len(t, selected, 1)
	require.Equal(t, 2, selected[0].Id)
}

func TestSelectChannelsForAutomaticTestScheduledSkipsManualDisabled(t *testing.T) {
	channels := []*model.Channel{
		{Id: 1, Status: common.ChannelStatusEnabled},
		{Id: 2, Status: common.ChannelStatusAutoDisabled},
		{Id: 3, Status: common.ChannelStatusManuallyDisabled},
	}

	selected := selectChannelsForAutomaticTest(channels, operation_setting.ChannelTestModeScheduledAll)

	require.Len(t, selected, 2)
	require.Equal(t, 1, selected[0].Id)
	require.Equal(t, 2, selected[1].Id)
}

func TestSelectChannelsForAutomaticTestAutoBanOnlyUsesEligibleChannels(t *testing.T) {
	autoBanEnabled := 1
	autoBanDisabled := 0
	channels := []*model.Channel{
		{Id: 1, Status: common.ChannelStatusEnabled, AutoBan: &autoBanEnabled},
		{Id: 2, Status: common.ChannelStatusEnabled, AutoBan: &autoBanDisabled},
		{Id: 3, Status: common.ChannelStatusAutoDisabled, AutoBan: &autoBanEnabled},
		{Id: 4, Status: common.ChannelStatusManuallyDisabled, AutoBan: &autoBanEnabled},
		{Id: 5, Status: common.ChannelStatusEnabled},
	}

	selected := selectChannelsForAutomaticTest(channels, operation_setting.ChannelTestModeAutoBanOnly)

	require.Len(t, selected, 2)
	require.Equal(t, 1, selected[0].Id)
	require.Equal(t, 3, selected[1].Id)
}

func TestRunChannelTestWorkersHonorsConfiguredConcurrency(t *testing.T) {
	originalInterval := common.RequestInterval
	common.RequestInterval = 0
	t.Cleanup(func() { common.RequestInterval = originalInterval })

	channels := []*model.Channel{
		{Id: 1, Status: common.ChannelStatusEnabled},
		{Id: 2, Status: common.ChannelStatusEnabled},
		{Id: 3, Status: common.ChannelStatusEnabled},
		{Id: 4, Status: common.ChannelStatusEnabled},
	}
	started := make(chan struct{}, len(channels))
	release := make(chan struct{})
	var active atomic.Int32
	var maxActive atomic.Int32
	progress := make([]int, 0, len(channels)+1)
	summaryResult := make(chan channelTestSummary, 1)

	go func() {
		summaryResult <- runChannelTestWorkers(
			context.Background(),
			channels,
			2,
			func(_ context.Context, _ *model.Channel) channelTestSummary {
				current := active.Add(1)
				defer active.Add(-1)
				for {
					observed := maxActive.Load()
					if current <= observed || maxActive.CompareAndSwap(observed, current) {
						break
					}
				}
				started <- struct{}{}
				<-release
				return channelTestSummary{Tested: 1, Succeeded: 1}
			},
			func(processed, _ int) {
				progress = append(progress, processed)
			},
		)
	}()

	<-started
	<-started
	select {
	case <-started:
		t.Fatal("started more channel tests than the configured concurrency")
	default:
	}
	close(release)

	summary := <-summaryResult

	assert.Equal(t, int32(2), maxActive.Load())
	assert.Equal(t, channelTestSummary{Tested: 4, Succeeded: 4}, summary)
	assert.Equal(t, []int{0, 1, 2, 3, 4}, progress)
}

func TestRunChannelTestWorkersStopsAfterCancellation(t *testing.T) {
	originalInterval := common.RequestInterval
	common.RequestInterval = 0
	t.Cleanup(func() { common.RequestInterval = originalInterval })

	ctx, cancel := context.WithCancel(context.Background())
	channels := []*model.Channel{
		{Id: 1, Status: common.ChannelStatusEnabled},
		{Id: 2, Status: common.ChannelStatusEnabled},
		{Id: 3, Status: common.ChannelStatusEnabled},
		{Id: 4, Status: common.ChannelStatusEnabled},
	}
	started := make(chan struct{}, len(channels))
	progress := make([]int, 0, 1)
	summaryResult := make(chan channelTestSummary, 1)

	go func() {
		summaryResult <- runChannelTestWorkers(
			ctx,
			channels,
			2,
			func(ctx context.Context, _ *model.Channel) channelTestSummary {
				started <- struct{}{}
				<-ctx.Done()
				return channelTestSummary{Tested: 1, Succeeded: 1}
			},
			func(processed, _ int) {
				progress = append(progress, processed)
			},
		)
	}()

	<-started
	<-started
	cancel()

	summary := <-summaryResult

	select {
	case <-started:
		t.Fatal("started another channel test after cancellation")
	default:
	}
	assert.Equal(t, channelTestSummary{Tested: 2, Succeeded: 2}, summary)
	assert.Equal(t, []int{0}, progress)
}

func TestTestAllChannelsRejectsExistingActiveTask(t *testing.T) {
	db := setupModelListControllerTestDB(t)
	require.NoError(t, db.AutoMigrate(&model.SystemTask{}, &model.SystemTaskLock{}))

	existing, err := model.CreateSystemTask(model.SystemTaskTypeChannelTest, nil, nil)
	require.NoError(t, err)

	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(http.MethodPost, "/api/channel/test", nil)

	TestAllChannels(ctx)

	require.Equal(t, http.StatusConflict, recorder.Code)
	require.Contains(t, recorder.Body.String(), existing.TaskID)
	require.Contains(t, recorder.Body.String(), "A channel test task is already running or queued")
}
