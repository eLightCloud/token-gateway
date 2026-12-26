package controller

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/middleware"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/relay"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relay/helper"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting"
	"github.com/QuantumNous/new-api/setting/config"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/QuantumNous/new-api/setting/ratio_setting"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestShouldRetryHonorsPinRetryMode(t *testing.T) {
	openaiErr := types.NewOpenAIError(errors.New("upstream"), types.ErrorCodeBadResponseStatusCode, http.StatusInternalServerError)

	c := newPinRetryContext()
	assert.True(t, service.ShouldRetryRelayError(c, openaiErr, 1))

	origin := newPinRetryContext()
	service.GetChannelConstraints(origin).AddPin(dto.ChannelPin{
		ChannelId: 2,
		Source:    dto.PinSourceOriginTask,
		Rank:      dto.PinRankOriginTask,
		RetryMode: dto.PinRetrySameChannel,
	})
	assert.True(t, service.ShouldRetryRelayError(origin, openaiErr, 1), "origin pin retries on the same channel")

	token := newPinRetryContext()
	service.GetChannelConstraints(token).AddPin(dto.ChannelPin{
		ChannelId: 1,
		Source:    dto.PinSourceToken,
		Rank:      dto.PinRankToken,
		RetryMode: dto.PinRetrySingleAttempt,
	})
	assert.Equal(t, service.PolicyDecision{Action: "stop", Reason: "pinned_channel", Source: "channel_constraint"}, service.DecideRelayRetry(token, openaiErr, 1), "token pin suppresses retry")
}

func TestShouldRetryTaskRelayHonorsPinRetryMode(t *testing.T) {
	taskErr := &dto.TaskError{StatusCode: http.StatusInternalServerError}

	c := newPinRetryContext()
	assert.Equal(t, "retry", decideTaskRetry(c, taskErr, 1).Action)

	origin := newPinRetryContext()
	service.GetChannelConstraints(origin).AddPin(dto.ChannelPin{
		ChannelId: 2,
		Source:    dto.PinSourceOriginTask,
		Rank:      dto.PinRankOriginTask,
		RetryMode: dto.PinRetrySameChannel,
	})
	assert.Equal(t, "retry", decideTaskRetry(origin, taskErr, 1).Action)

	token := newPinRetryContext()
	service.GetChannelConstraints(token).AddPin(dto.ChannelPin{
		ChannelId: 1,
		Source:    dto.PinSourceToken,
		Rank:      dto.PinRankToken,
		RetryMode: dto.PinRetrySingleAttempt,
	})
	assert.Equal(t, service.PolicyDecision{Action: "stop", Reason: "pinned_channel", Source: "channel_constraint"}, decideTaskRetry(token, taskErr, 1))
}

func TestSameChannelPinsMergeToStricterRetryMode(t *testing.T) {
	c := newPinRetryContext()
	constraints := service.GetChannelConstraints(c)
	constraints.AddPin(dto.ChannelPin{
		ChannelId: 7,
		Source:    dto.PinSourceOriginTask,
		Rank:      dto.PinRankOriginTask,
		RetryMode: dto.PinRetrySameChannel,
	})
	constraints.AddPin(dto.ChannelPin{
		ChannelId: 7,
		Source:    dto.PinSourceToken,
		Rank:      dto.PinRankToken,
		RetryMode: dto.PinRetrySingleAttempt,
	})
	pin, found, overridden := constraints.ResolvedPin()
	require.True(t, found)
	assert.Equal(t, 7, pin.ChannelId)
	assert.Equal(t, dto.PinRetrySingleAttempt, pin.RetryMode)
	assert.Empty(t, overridden)
	assert.False(t, service.ShouldRetryRelayError(c, types.NewOpenAIError(errors.New("upstream"), types.ErrorCodeBadResponseStatusCode, http.StatusInternalServerError), 1))
}

func newPinRetryContext() *gin.Context {
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
	return c
}

func TestRequestPolicyConfigReturnsSettingsWithoutMigration(t *testing.T) {
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	GetRequestPolicy(ctx)
	assert.Equal(t, http.StatusOK, recorder.Code)
	var response struct {
		Success bool           `json:"success"`
		Data    map[string]any `json:"data"`
	}
	require.NoError(t, common.Unmarshal(recorder.Body.Bytes(), &response))
	assert.True(t, response.Success)
	assert.Contains(t, response.Data, "options")
	assert.NotContains(t, response.Data, "migration")
	assert.NotContains(t, response.Data, "differences")
}

func TestChannelAffinityRetryPriorities(t *testing.T) {
	require.NoError(t, i18n.Init())
	for _, dialect := range []struct{ kind, env string }{{"sqlite", ""}, {"mysql", "TEST_MYSQL_DSN"}, {"postgres", "TEST_POSTGRES_DSN"}} {
		t.Run(dialect.kind, func(t *testing.T) {
			dsn := ""
			if dialect.env != "" {
				dsn = os.Getenv(dialect.env)
				if dsn == "" {
					t.Skipf("%s not configured", dialect.env)
				}
			}
			db := modelManagementDB(t, dialect.kind, dsn)
			require.NoError(t, db.AutoMigrate(&model.ResellerConfigHead{}, &model.ResellerModelConfig{}, &model.RealtimePricingState{}, &model.RealtimePricingHead{}, &model.RealtimePricingRule{}, &model.OrganizationMember{}))
			require.NoError(t, db.Create(&model.User{Id: 100, Username: "routing", Status: common.UserStatusEnabled, Group: "default"}).Error)
			previousRatios := ratio_setting.GroupRatio2JSONString()
			previousRetryTimes := common.RetryTimes
			previousGroups := setting.UserUsableGroups2JSONString()
			previousMaxGroups := setting.GetMaxTokenAutoGroups()
			affinity := operation_setting.GetChannelAffinitySetting()
			previousAffinity := *affinity
			t.Cleanup(func() {
				common.RetryTimes = previousRetryTimes
				require.NoError(t, ratio_setting.UpdateGroupRatioByJSONString(previousRatios))
				*affinity = previousAffinity
				require.NoError(t, setting.UpdateUserUsableGroupsByJSONString(previousGroups))
				require.NoError(t, setting.UpdateMaxTokenAutoGroups(fmt.Sprint(previousMaxGroups)))
			})
			require.NoError(t, setting.UpdateUserUsableGroupsByJSONString(`{"default":"Default","vip":"VIP","empty":"Empty"}`))
			require.NoError(t, setting.UpdateMaxTokenAutoGroups("2"))
			require.NoError(t, ratio_setting.UpdateGroupRatioByJSONString(`{"default":1,"vip":2,"empty":1}`))
			const modelName = "affinity-retry-test"
			for _, spec := range []struct {
				id       int
				priority int64
				group    string
			}{{24, 4, "default"}, {27, 3, "default"}, {30, 2, "default"}, {34, 4, "vip"}, {37, 3, "vip"}} {
				channel := model.Channel{
					Id: spec.id, Name: fmt.Sprintf("channel-%d", spec.id), Type: constant.ChannelTypeOpenAI,
					Key: "test-only", Status: common.ChannelStatusEnabled, Models: modelName, Group: spec.group,
					Priority: common.GetPointer(spec.priority), Weight: common.GetPointer(uint(1)),
				}
				require.NoError(t, db.Create(&channel).Error)
				require.NoError(t, channel.AddAbilities(db))
			}
			for _, id := range []int{50, 51} {
				ch := model.Channel{Id: id, Type: constant.ChannelTypeOpenAI, Name: fmt.Sprint(id), Group: "default", Models: "same-priority", Status: common.ChannelStatusEnabled, Key: "first\nsecond", ChannelInfo: model.ChannelInfo{IsMultiKey: true, MultiKeySize: 2, MultiKeyMode: constant.MultiKeyModePolling}}
				require.NoError(t, db.Create(&ch).Error)
				require.NoError(t, ch.AddAbilities(db))
			}
			for _, phase := range []string{"legacy", "active"} {
				require.NoError(t, db.Save(&model.RealtimePricingState{ID: 1, Phase: phase}).Error)
				for _, cached := range []bool{false, true} {
					common.MemoryCacheEnabled = cached
					model.InitChannelCache()
					t.Run(fmt.Sprintf("%s/cache=%t/equal_priority", phase, cached), func(t *testing.T) {
						*affinity = operation_setting.ChannelAffinitySetting{}
						ctx := newPinRetryContext()
						ctx.Set("id", 100)
						retry := &service.RetryParam{Ctx: ctx, TokenGroup: "default", ModelName: "same-priority"}
						selected, _, selectionErr := service.SelectChannelForRequest(ctx, retry.ModelName, retry)
						require.Nil(t, selectionErr)
						require.NotNil(t, selected)
						require.Nil(t, middleware.SetupContextForSelectedChannel(ctx, selected, retry.ModelName))
						key := common.GetContextKeyString(ctx, constant.ContextKeyChannelKey)
						info := &relaycommon.RelayInfo{UserId: 100, OriginModelName: retry.ModelName, UsingGroup: "default"}
						require.Nil(t, service.PreparePersonalRequestPricing(ctx, info))
						first, err := getChannel(ctx, info, retry)
						require.Nil(t, err)
						assert.Equal(t, selected.Id, first.Id)
						assert.True(t, first.ChannelInfo.IsMultiKey)
						assert.NotEmpty(t, key)
						assert.Equal(t, key, common.GetContextKeyString(ctx, constant.ContextKeyChannelKey))
					})
					for _, tc := range []struct {
						name, mode     string
						binding, fixed int
						retries        int
						autoGroups     []string
						crossGroup     bool
						want           []int
					}{
						{name: "fixed channel", mode: "off", fixed: 30, want: []int{30}},
						{name: "ordinary routing", mode: "off", retries: 2, want: []int{24, 27, 30}},
						{name: "affinity miss", mode: "prefer", retries: 2, want: []int{24, 27, 30}},
						{name: "affinity hit", mode: "prefer", binding: 27, retries: 2, want: []int{27, 24, 27}},
						{name: "no retry budget", mode: "prefer", binding: 27, want: []int{27}},
						{name: "one retry", mode: "prefer", binding: 27, retries: 1, want: []int{27, 24}},
						{name: "preferred highest", mode: "prefer", binding: 24, want: []int{24}},
						{name: "strict highest", mode: "strict", binding: 24, want: []int{24}},
						{name: "strict session", mode: "strict", binding: 27, retries: 2, want: []int{27}},
						{name: "auto group", mode: "prefer", binding: 27, retries: 1, autoGroups: []string{"default", "vip"}, want: []int{27, 24}},
						{name: "cross group", mode: "prefer", binding: 27, retries: 1, autoGroups: []string{"default", "vip"}, crossGroup: true, want: []int{27, 24, 34, 37}},
						{name: "skip empty group", mode: "prefer", binding: 27, retries: 1, autoGroups: []string{"empty", "default"}, want: []int{27, 24, 27}},
					} {
						t.Run(fmt.Sprintf("%s/cache=%t/%s", phase, cached, tc.name), func(t *testing.T) {
							common.RetryTimes = tc.retries
							*affinity = operation_setting.ChannelAffinitySetting{
								Enabled: true, DefaultTTLSeconds: 60, MaxEntries: 100,
								Rules: []operation_setting.ChannelAffinityRule{{
									Name: t.Name(), ModelRegex: []string{"^" + modelName + "$"}, SessionMode: tc.mode,
									KeySources: []operation_setting.ChannelAffinityKeySource{{Type: "request_header", Key: "X-Session"}},
								}},
							}
							ctx := newPinRetryContext()
							ctx.Set("id", 100)
							ctx.Request.Header.Set("X-Session", t.Name())
							group := "default"
							common.SetContextKey(ctx, constant.ContextKeyUserGroup, "default")
							if tc.autoGroups != nil {
								group = "auto"
								common.SetContextKey(ctx, constant.ContextKeyTokenAutoGroups, tc.autoGroups)
								common.SetContextKey(ctx, constant.ContextKeyTokenCrossGroupRetry, tc.crossGroup)
							}
							if tc.fixed != 0 {
								service.GetChannelConstraints(ctx).AddPin(dto.ChannelPin{ChannelId: tc.fixed, Source: dto.PinSourceToken, Rank: dto.PinRankToken, RetryMode: dto.PinRetrySingleAttempt})
							}
							if tc.binding != 0 {
								_, found := service.GetPreferredChannelByAffinity(ctx, modelName, group)
								require.False(t, found)
								service.RecordChannelAffinity(ctx, tc.binding)
								t.Cleanup(func() { service.ClearCurrentChannelAffinityCache(ctx) })
							}
							// HTTP distribution and the relay loop use separate RetryParam values.
							channel, _, selectionErr := service.SelectChannelForRequest(ctx, modelName, &service.RetryParam{Ctx: ctx, TokenGroup: group, ModelName: modelName})
							require.Nil(t, selectionErr)
							require.NotNil(t, channel)
							require.Equal(t, tc.want[0], channel.Id)
							require.Nil(t, middleware.SetupContextForSelectedChannel(ctx, channel, modelName))
							info := &relaycommon.RelayInfo{UserId: 100, OriginModelName: modelName, UsingGroup: group, TokenGroup: group}
							require.Nil(t, service.PreparePersonalRequestPricing(ctx, info))
							require.Equal(t, phase == "active", info.PersonalPricing != nil)
							info.PriceData.GroupRatioInfo = helper.HandleGroupRatio(ctx, info)
							retry := &service.RetryParam{Ctx: ctx, TokenGroup: group, ModelName: modelName}
							upstreamErr := types.NewOpenAIError(errors.New("upstream failure"), types.ErrorCodeBadResponseStatusCode, http.StatusInternalServerError)
							var attempts []int
							for ; retry.GetRetry() <= common.RetryTimes; retry.IncreaseRetry() {
								// Legacy retries can start without initialized channel metadata.
								channel, channelErr := getChannel(ctx, info, retry)
								if tc.crossGroup && len(attempts) == len(tc.want) {
									require.NotNil(t, channelErr)
									assert.Equal(t, types.ErrorCodeGetChannelFailed, channelErr.GetErrorCode())
									break
								}
								require.Nil(t, channelErr)
								assert.Equal(t, channel.Id, ctx.GetInt("channel_id"))
								if channel.Id >= 34 {
									assert.Equal(t, "vip", info.UsingGroup)
									assert.Equal(t, 2.0, info.PriceData.GroupRatioInfo.GroupRatio)
								} else {
									assert.Equal(t, "default", info.UsingGroup)
									assert.Equal(t, 1.0, info.PriceData.GroupRatioInfo.GroupRatio)
								}
								service.AppendUsedChannel(ctx, channel.Id)
								attempts = append(attempts, channel.Id)
								require.LessOrEqual(t, len(attempts), len(tc.want), "retry budget must not increase")
								if service.DecideRelayRetry(ctx, upstreamErr, common.RetryTimes-retry.GetRetry()).Action != "retry" {
									break
								}
							}
							assert.Equal(t, tc.want, attempts)
							assert.Equal(t, fmt.Sprint(tc.want[0]), ctx.GetStringSlice("use_channel")[0])
						})
					}
				}
			}
		})
	}
}

func TestRequestPolicyRoutingDatabaseMatrix(t *testing.T) {
	require.NoError(t, i18n.Init())
	for _, dialect := range []struct{ kind, env string }{{"sqlite", ""}, {"mysql", "TEST_MYSQL_DSN"}, {"postgres", "TEST_POSTGRES_DSN"}} {
		t.Run(dialect.kind, func(t *testing.T) {
			dsn := ""
			if dialect.env != "" {
				dsn = os.Getenv(dialect.env)
				if dsn == "" {
					t.Skipf("%s not configured", dialect.env)
				}
			}
			db := modelManagementDB(t, dialect.kind, dsn)
			previousGroups := setting.UserUsableGroups2JSONString()
			previousRatios, err := common.Marshal(ratio_setting.GetGroupRatioCopy())
			require.NoError(t, err)
			require.NoError(t, setting.UpdateUserUsableGroupsByJSONString(`{"default":"Default"}`))
			require.NoError(t, ratio_setting.UpdateGroupRatioByJSONString(`{"default":1}`))
			t.Cleanup(func() {
				require.NoError(t, setting.UpdateUserUsableGroupsByJSONString(previousGroups))
				require.NoError(t, ratio_setting.UpdateGroupRatioByJSONString(string(previousRatios)))
			})
			// Channel 1 holds the session binding but is no longer usable.
			channels := []model.Channel{
				{Id: 1, Name: "A", Type: 1, Key: "test-only", Status: common.ChannelStatusAutoDisabled, Models: "policy-test", Group: "default", Priority: common.GetPointer(int64(10))},
				{Id: 2, Name: "B", Type: 1, Key: "test-only", Status: common.ChannelStatusEnabled, Models: "policy-test", Group: "default", Priority: common.GetPointer(int64(5))},
			}
			for i := range channels {
				require.NoError(t, db.Create(&channels[i]).Error)
				require.NoError(t, channels[i].AddAbilities(db))
			}
			affinity := operation_setting.GetChannelAffinitySetting()
			previousAffinity := *affinity
			t.Cleanup(func() { *affinity = previousAffinity })
			for _, cached := range []bool{false, true} {
				for _, keep := range []bool{false, true} {
					for _, tc := range []struct {
						globalMode, ruleMode string
						blocked              bool
					}{
						{"strict", "inherit", true},
						{"prefer", "strict", true},
						{"prefer", "inherit", false},
						{"strict", "prefer", false},
					} {
						t.Run(fmt.Sprintf("cache=%t/keep=%t/global=%s/rule=%s", cached, keep, tc.globalMode, tc.ruleMode), func(t *testing.T) {
							common.MemoryCacheEnabled = cached
							model.InitChannelCache()
							snapshot, err := model.BuildRequestPolicy(map[string]string{
								"channel_affinity_setting.enabled":                  "true",
								"channel_affinity_setting.session_mode":             tc.globalMode,
								"channel_affinity_setting.keep_on_channel_disabled": fmt.Sprint(keep),
								"channel_affinity_setting.rules":                    fmt.Sprintf(`[{"name":"session","model_regex":[".*"],"key_sources":[{"type":"request_header","key":"X-Session"}],"session_mode":%q}]`, tc.ruleMode),
							})
							require.NoError(t, err)
							*affinity = snapshot.Affinity
							seed := newPinRetryContext()
							seed.Request.Header.Set("X-Session", t.Name())
							_, found := service.GetPreferredChannelByAffinity(seed, "policy-test", "default")
							require.False(t, found)
							seed.Set("channel_id", 1)
							service.RecordChannelAffinity(seed, 1)
							t.Cleanup(func() { service.ClearCurrentChannelAffinityCache(seed) })
							bound, found := service.GetPreferredChannelByAffinity(seed, "policy-test", "default")
							require.True(t, found)
							require.Equal(t, 1, bound)

							request := newPinRetryContext()
							request.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(`{"model":"policy-test"}`))
							request.Request.Header.Set("Content-Type", "application/json")
							request.Request.Header.Set("X-Session", t.Name())
							common.SetContextKey(request, constant.ContextKeyUsingGroup, "default")
							middleware.Distribute()(request)
							events := service.RequestPolicy(request).Events()
							assert.True(t, slices.ContainsFunc(events, func(event service.PolicyEvent) bool { return event.Decision.Reason == "session_rule_matched" }), "decision events are recorded for every request")
							bound, found = service.GetPreferredChannelByAffinity(seed, "policy-test", "default")
							if tc.blocked {
								assert.Equal(t, http.StatusServiceUnavailable, request.Writer.Status())
								assert.True(t, request.IsAborted())
								assert.Equal(t, keep, found, "binding retention is independent of strict request handling")
								if found {
									assert.Equal(t, 1, bound)
								}
								return
							}
							assert.False(t, request.IsAborted())
							assert.Equal(t, 2, common.GetContextKeyInt(request, constant.ContextKeyChannelId), "prefer falls back to the next eligible channel")
							require.True(t, found)
							assert.Equal(t, 2, bound, "a successful fallback rebinds the session")
						})
					}
				}
			}
		})
	}
}

func TestChannelAffinityMissingSelection(t *testing.T) {
	require.NoError(t, i18n.Init())
	ctx := newPinRetryContext()
	channel, err := getChannel(ctx, &relaycommon.RelayInfo{UsingGroup: "default", OriginModelName: "example"}, &service.RetryParam{Ctx: ctx})
	require.Nil(t, channel)
	require.NotNil(t, err)
	assert.Equal(t, http.StatusServiceUnavailable, err.StatusCode)
	assert.Zero(t, service.RequestPolicy(ctx).Attempts)
}

func TestChannelAffinityRealtimePricingHTTP(t *testing.T) {
	const name = "ws-billing"
	for _, tc := range []struct {
		name, path, header, credential                string
		channelType                                   int
		format                                        types.RelayFormat
		first, response, historyPath, next, statePath string
	}{
		{
			name: "Gemini", path: "/v1beta/models/ws-billing:generateContent", header: "x-goog-api-key", credential: "bound",
			channelType: constant.ChannelTypeGemini, format: types.RelayFormatGemini,
			first:       `{"contents":[{"role":"user","parts":[{"text":"hello"}]}]}`,
			response:    `{"candidates":[{"content":{"role":"model","parts":[{"functionCall":{"name":"read","args":{}},"thoughtSignature":"AQI="}]},"finishReason":"STOP"}],"usageMetadata":{"promptTokenCount":1,"candidatesTokenCount":1,"totalTokenCount":2}}`,
			historyPath: "candidates.0.content",
			next:        `{"contents":[{"role":"user","parts":[{"text":"hello"}]},%s,{"role":"user","parts":[{"functionResponse":{"name":"read","response":{"ok":true}}}]}]}`,
			statePath:   "contents.1.parts.0.thoughtSignature",
		},
		{
			name: "GPT Responses", path: "/v1/responses", header: "Authorization", credential: "Bearer bound",
			channelType: constant.ChannelTypeOpenAI, format: types.RelayFormatOpenAIResponses,
			first:       `{"model":"ws-billing","input":"hello","store":false}`,
			response:    `{"id":"resp_1","object":"response","status":"completed","model":"ws-billing","output":[{"type":"reasoning","id":"rs_1","summary":[],"encrypted_content":"AQI="}],"usage":{"input_tokens":1,"output_tokens":1,"total_tokens":2}}`,
			historyPath: "output.0",
			next:        `{"model":"ws-billing","store":false,"input":[{"role":"user","content":"hello"},%s,{"role":"user","content":"continue"}]}`,
			statePath:   "input.1.encrypted_content",
		},
		{
			name: "GPT Chat", path: "/v1/chat/completions", header: "Authorization", credential: "Bearer bound",
			channelType: constant.ChannelTypeOpenAI, format: types.RelayFormatOpenAI,
			first:       `{"model":"ws-billing","messages":[{"role":"user","content":"hello"}]}`,
			response:    `{"id":"chatcmpl-1","object":"chat.completion","model":"ws-billing","choices":[{"index":0,"message":{"role":"assistant","content":"ok","reasoning_content":"AQI="},"finish_reason":"stop"}],"usage":{"prompt_tokens":1,"completion_tokens":1,"total_tokens":2}}`,
			historyPath: "choices.0.message",
			next:        `{"model":"ws-billing","messages":[{"role":"user","content":"hello"},%s,{"role":"user","content":"continue"}]}`,
			statePath:   "messages.1.reasoning_content",
		},
		{
			name: "Claude", path: "/v1/messages", header: "x-api-key", credential: "bound",
			channelType: constant.ChannelTypeAnthropic, format: types.RelayFormatClaude,
			first:       `{"model":"ws-billing","max_tokens":2048,"messages":[{"role":"user","content":"hello"}]}`,
			response:    `{"id":"msg_1","type":"message","role":"assistant","model":"ws-billing","content":[{"type":"thinking","thinking":"step","signature":"AQI="},{"type":"text","text":"ok"}],"stop_reason":"end_turn","usage":{"input_tokens":1,"output_tokens":1}}`,
			historyPath: "content",
			next:        `{"model":"ws-billing","max_tokens":2048,"messages":[{"role":"user","content":"hello"},{"role":"assistant","content":%s},{"role":"user","content":"continue"}]}`,
			statePath:   "messages.1.content.0.signature",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fixture := newResponsesWSBillingTest(t, `tier("request", fixed(0.0001))`, func(*websocket.Conn, *http.Request) {})
			fixture.closeAndWait(t)
			// Keep the global affinity cache independent of the fixture's temporary Redis.
			common.RedisEnabled, common.RDB = false, nil
			require.NoError(t, config.GlobalConfig.LoadFromDB(map[string]string{"perf_metrics_setting.enabled": "false"}))
			require.NoError(t, model.DB.AutoMigrate(&model.ChannelBillAttempt{}, &model.ResellerFundingSnapshot{}, &model.ResellerIdentity{}, &model.ResellerAccount{}, &model.ResellerConfigRevision{}, &model.ResellerRequest{}, &model.ResellerEvent{}, &model.ResellerBillingReceipt{}, &model.ResellerProjection{}))
			state := model.RealtimePricingState{ID: 1, Phase: "active"}
			require.NoError(t, model.DB.Create(&state).Error)
			t.Cleanup(func() { require.NoError(t, model.DB.Delete(&state).Error) })
			affinity := operation_setting.GetChannelAffinitySetting()
			previous := *affinity
			t.Cleanup(func() { *affinity = previous })
			*affinity = operation_setting.ChannelAffinitySetting{Enabled: true, SwitchOnSuccess: true, DefaultTTLSeconds: 60, Rules: []operation_setting.ChannelAffinityRule{{
				Name: t.Name(), ModelRegex: []string{"^" + name + "$"}, SessionMode: "strict", KeySources: []operation_setting.ChannelAffinityKeySource{{Type: "request_header", Key: "X-Session"}},
			}}}
			// A second selection would always choose the higher-priority channel.
			var boundID int
			for index, key := range []string{"bound", "higher"} {
				ch := model.Channel{Name: key, Key: key, Group: "default", Status: common.ChannelStatusEnabled, Models: name, Type: tc.channelType, BaseURL: fixture.channel.BaseURL, Priority: common.GetPointer(int64(index + 1))}
				require.NoError(t, model.DB.Create(&ch).Error)
				t.Cleanup(func() {
					require.NoError(t, model.DB.Where("channel_id = ?", ch.Id).Delete(&model.Ability{}).Error)
					require.NoError(t, model.DB.Delete(&ch).Error)
				})
				require.NoError(t, ch.AddAbilities(model.DB))
				if index == 0 {
					boundID = ch.Id
				}
			}
			probe := newPinRetryContext()
			probe.Request.Header.Set("X-Session", t.Name())
			_, found := service.GetPreferredChannelByAffinity(probe, name, "default")
			require.False(t, found)
			t.Cleanup(func() { service.ClearCurrentChannelAffinityCache(probe) })
			service.RecordChannelAffinity(probe, boundID)

			type delivery struct{ credential, state string }
			sent := make(chan delivery, 2)
			fixture.httpUpstream = func(w http.ResponseWriter, r *http.Request) {
				body, err := io.ReadAll(r.Body)
				assert.NoError(t, err)
				sent <- delivery{r.Header.Get(tc.header), gjson.GetBytes(body, tc.statePath).String()}
				w.Header().Set("Content-Type", "application/json")
				_, _ = io.WriteString(w, tc.response)
			}
			route := tc.path
			if tc.format == types.RelayFormatGemini {
				route = "/v1beta/models/*path"
			}
			engine := gin.New()
			engine.POST(route, middleware.TokenAuth(), middleware.Distribute(), func(c *gin.Context) {
				c.Set(common.RequestIdKey, c.GetHeader("X-Test-Request"))
				assert.Equal(t, boundID, c.GetInt("channel_id"))
				Relay(c, tc.format)
				assert.Equal(t, []string{fmt.Sprint(boundID)}, c.GetStringSlice("use_channel"))
			})
			body := tc.first
			for turn := range 2 {
				req := httptest.NewRequest(http.MethodPost, tc.path, strings.NewReader(body))
				req.Header.Set("Content-Type", "application/json")
				req.Header.Set("Authorization", "Bearer sk-"+fixture.token.Key)
				req.Header.Set("X-Session", t.Name())
				requestID := common.NewRequestId()
				req.Header.Set("X-Test-Request", requestID)
				response := httptest.NewRecorder()
				engine.ServeHTTP(response, req)
				require.Equal(t, http.StatusOK, response.Code, response.Body.String())
				require.Len(t, sent, 1)
				got := <-sent
				require.Equal(t, tc.credential, got.credential)
				var charges []model.Log
				require.NoError(t, model.LOG_DB.Where("request_id = ? AND type = ?", requestID, model.LogTypeConsume).Find(&charges).Error)
				require.Len(t, charges, 1)
				assert.Equal(t, boundID, charges[0].ChannelId)
				assert.EqualValues(t, boundID, gjson.Get(charges[0].Other, "admin_info.channel_affinity.channel_id").Int())
				assert.Equal(t, 50, charges[0].Quota)
				bound, ok := service.GetPreferredChannelByAffinity(probe, name, "default")
				require.True(t, ok)
				assert.Equal(t, boundID, bound)
				if turn == 0 {
					history := gjson.GetBytes(response.Body.Bytes(), tc.historyPath)
					require.True(t, history.Exists())
					body = fmt.Sprintf(tc.next, history.Raw)
				} else {
					assert.Equal(t, "AQI=", got.state)
				}
			}
		})
	}
}

func TestChannelAffinityTaskRetry(t *testing.T) {
	db := modelManagementDB(t, "sqlite", "")
	previous := common.RetryTimes
	common.RetryTimes = 1
	t.Cleanup(func() { common.RetryTimes = previous })
	channels := []model.Channel{
		{Id: 10, Name: "first", Priority: common.GetPointer(int64(2))},
		{Id: 20, Name: "fallback", Priority: common.GetPointer(int64(1))},
	}
	for i := range channels {
		ch := &channels[i]
		ch.Type, ch.Key, ch.Group, ch.Models, ch.Status = constant.ChannelTypeOpenAI, "test-only", "default", "routing-task", common.ChannelStatusEnabled
		require.NoError(t, db.Create(ch).Error)
		require.NoError(t, ch.AddAbilities(db))
	}
	for _, tc := range []struct {
		name   string
		locked bool
		want   []int
	}{
		{"ordinary", false, []int{10, 20}},
		{"origin task", true, []int{10, 10}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := taskSubmissionTestContext()
			info := &relaycommon.RelayInfo{OriginModelName: "routing-task", UsingGroup: "default", TokenGroup: "default", TaskRelayInfo: &relaycommon.TaskRelayInfo{}}
			require.Nil(t, middleware.SetupContextForSelectedChannel(c, &channels[0], info.OriginModelName))
			if tc.locked {
				info.LockedChannel = &channels[0]
				service.GetChannelConstraints(c).AddPin(dto.ChannelPin{ChannelId: 10, Source: dto.PinSourceOriginTask, Rank: dto.PinRankOriginTask, RetryMode: dto.PinRetrySameChannel})
			}
			var attempts []int
			_, taskErr := executeTaskSubmissionTestWith(c, info, func(c *gin.Context, _ *relaycommon.RelayInfo) (*relay.TaskSubmitResult, *dto.TaskError) {
				assert.Empty(t, c.GetString(common.UpstreamRequestIdKey))
				c.Set(common.UpstreamRequestIdKey, "task-attempt")
				attempts = append(attempts, c.GetInt("channel_id"))
				return nil, &dto.TaskError{StatusCode: http.StatusTooManyRequests, LocalError: true, Message: "throttled"}
			})
			require.NotNil(t, taskErr)
			assert.Equal(t, http.StatusTooManyRequests, taskErr.StatusCode)
			assert.Equal(t, tc.want, attempts)
		})
	}
}
