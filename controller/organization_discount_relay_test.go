package controller

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	hostdto "github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/middleware"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/QuantumNous/new-api/setting"
	"github.com/QuantumNous/new-api/setting/config"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/QuantumNous/new-api/setting/ratio_setting"
	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
	"sync/atomic"
)

func seedRetiredOrganizationDiscount(t *testing.T, db *gorm.DB, userID, channelID, ratioScaled int) *model.OrganizationDiscountSnapshot {
	t.Helper()
	org := model.Organization{Name: "relay-discount", Status: model.OrganizationStatusEnabled}
	require.NoError(t, db.Create(&org).Error)
	key := strconv.Itoa(userID)
	member := model.OrganizationMember{OrganizationId: org.Id, UserId: userID, Role: model.OrganizationRoleMember, CurrentKey: &key}
	require.NoError(t, db.Create(&member).Error)
	encoded, err := common.Marshal(map[int]int{channelID: ratioScaled})
	require.NoError(t, err)
	snapshot := &model.OrganizationDiscountSnapshot{OrganizationId: org.Id, ChannelDiscounts: string(encoded)}
	require.NoError(t, db.Create(snapshot).Error)
	require.NoError(t, db.Model(&org).Update("current_discount_snapshot_id", snapshot.Id).Error)
	t.Cleanup(func() {
		require.NoError(t, db.Where("organization_id = ?", org.Id).Delete(&model.OrganizationMember{}).Error)
		require.NoError(t, db.Where("organization_id = ?", org.Id).Delete(&model.OrganizationDiscountSnapshot{}).Error)
		require.NoError(t, db.Delete(&org).Error)
	})
	return snapshot
}

func TestPersonalBillingHTTPRelay(t *testing.T) {
	terminal := `{"type":"response.completed","response":{"id":"personal-http","status":"completed","usage":{"input_tokens":1000,"output_tokens":10,"total_tokens":1010}}}`
	fixture := newResponsesWSBillingTest(t, `tier("request", fixed(0.002))`, func(*websocket.Conn, *http.Request) {}, terminal)
	agentID := seedPersonalRelayAccount(t, fixture, "0.9", 950)
	reached := make(chan int64, 1)
	fixture.httpUpstream = func(w http.ResponseWriter, r *http.Request) {
		var current model.User
		if !assert.NoError(t, model.DB.First(&current, fixture.user.Id).Error) {
			return
		}
		reached <- current.Quota
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = fmt.Fprintf(w, "data: %s\n\n", terminal)
	}
	request, err := http.NewRequest(http.MethodPost, fixture.gatewayURL+"/v1/responses", strings.NewReader(`{"model":"ws-billing","input":"hello","stream":true}`))
	require.NoError(t, err)
	request.Header.Set("Authorization", "Bearer sk-"+fixture.token.Key)
	request.Header.Set("Content-Type", "application/json")
	response, err := (&http.Client{Timeout: 10 * time.Second}).Do(request)
	require.NoError(t, err)
	body, err := io.ReadAll(response.Body)
	require.NoError(t, err)
	require.NoError(t, response.Body.Close())
	require.Equal(t, http.StatusOK, response.StatusCode, string(body))
	select {
	case quota := <-reached:
		assert.EqualValues(t, 50, quota)
	case <-time.After(time.Second):
		t.Fatal("authorized upstream was not called")
	}
	<-fixture.httpDone
	fixture.closeAndWait(t)
	var user model.User
	require.NoError(t, model.DB.First(&user, fixture.user.Id).Error)
	assert.EqualValues(t, 50, user.Quota)
	var before model.ResellerAccount
	require.NoError(t, model.DB.First(&before, "user_id = ?", agentID).Error)
	assert.EqualValues(t, 10000, before.Balance, "consumer delay does not block the request")
	processed, err := model.ProcessResellerEvents(100)
	require.NoError(t, err)
	assert.Equal(t, 2, processed)
	var account model.ResellerAccount
	require.NoError(t, model.DB.First(&account, "user_id = ?", agentID).Error)
	assert.EqualValues(t, 9200, account.Balance)
	assert.Zero(t, account.Reserved)
	logs, _, err := model.GetUserLogs(fixture.user.Id, model.LogFilter{Type: model.LogTypeConsume}, 0, 20)
	require.NoError(t, err)
	require.Len(t, logs, 1)
	assert.Zero(t, logs[0].ChannelId)
	var other map[string]any
	require.NoError(t, common.UnmarshalJsonStr(logs[0].Other, &other))
	assert.Equal(t, 0.9, other["personal_ratio"])
	assert.NotContains(t, other, "admin_info")
	visible, err := resellerVisibleLogs(fixture.user.Id, logs)
	require.NoError(t, err)
	projected, err := common.Marshal(visible)
	require.NoError(t, err)
	assert.NotContains(t, string(projected), "channel_id")
	assert.NotContains(t, string(projected), "channel_name")
	const publicFailure = "Upstream video service error (request id: video-1)"
	taskViews, err := resellerVisibleTasks(fixture.user.Id, []*hostdto.TaskDto{
		{ChannelId: fixture.channel.Id, FailReason: "channel-private failure"},
		{TaskID: "video", FailReason: "channel-private failure"},
	}, map[string]string{"video": publicFailure})
	require.NoError(t, err)
	projected, err = common.Marshal(taskViews)
	require.NoError(t, err)
	assert.NotContains(t, string(projected), "channel")
	assert.Contains(t, string(projected), publicFailure)
	legacyViews, err := resellerVisibleMidjourney(fixture.user.Id, []*model.Midjourney{{ChannelId: fixture.channel.Id, Properties: `{"channel_id":99,"key":"synthetic-private-key"}`, FailReason: "channel-private failure"}})
	require.NoError(t, err)
	projected, err = common.Marshal(legacyViews)
	require.NoError(t, err)
	assert.NotContains(t, string(projected), "channel")
	assert.NotContains(t, string(projected), "synthetic-private-key")
	ranges, err := model.PersonalRatioRanges(fixture.user.Id, map[string]string{"default": "Default"})
	require.NoError(t, err)
	require.Len(t, ranges, 1)
	assert.Equal(t, "0.9", ranges[0].Min)
	projected, err = common.Marshal(ranges)
	require.NoError(t, err)
	assert.NotContains(t, string(projected), "channel")
}

func seedPersonalRelayAccount(t *testing.T, fixture *responsesWSBillingTest, customerRatio string, quota int64, modelNames ...string) int {
	t.Helper()
	modelName := "ws-billing"
	if len(modelNames) > 0 {
		modelName = modelNames[0]
	}
	require.NoError(t, model.DB.AutoMigrate(&model.ResellerFundingSnapshot{}, &model.ResellerIdentity{}, &model.ResellerAccount{}, &model.ResellerConfigRevision{}, &model.ResellerRequest{}, &model.ResellerEvent{}, &model.ResellerBillingReceipt{}, &model.ResellerProjection{}))
	root := model.User{Username: fmt.Sprintf("personal-root-%d", fixture.user.Id), Role: common.RoleRootUser, Status: common.UserStatusEnabled, AffCode: fmt.Sprintf("personal-root-%d", fixture.user.Id)}
	agent := model.User{Username: fmt.Sprintf("personal-agent-%d", fixture.user.Id), Role: common.RoleCommonUser, Status: common.UserStatusEnabled, ResellerKind: "agent", AffCode: fmt.Sprintf("personal-agent-%d", fixture.user.Id)}
	require.NoError(t, model.DB.Create(&root).Error)
	require.NoError(t, model.DB.Create(&agent).Error)
	require.NoError(t, model.DB.Create(&model.ResellerIdentity{UserID: agent.Id, Kind: "agent", Activation: "active"}).Error)
	require.NoError(t, model.DB.Create(&model.ResellerAccount{UserID: agent.Id, Enabled: true, Balance: 10000}).Error)
	require.NoError(t, model.DB.Model(fixture.user).Updates(map[string]any{"reseller_kind": "agent_customer", "quota": quota, "status": common.UserStatusEnabled, "group": "default"}).Error)
	require.NoError(t, model.DB.Create(&model.ResellerIdentity{UserID: fixture.user.Id, Kind: "agent_customer", AgentUserID: agent.Id, Activation: "active"}).Error)
	input := model.ResellerConfigInput{Items: []model.ResellerConfigItem{{Model: modelName, ChannelID: fixture.channel.Id, Authorized: true, Ratio: "0.8"}}}
	_, err := model.SaveResellerConfig(root.Id, agent.Id, true, input)
	require.NoError(t, err)
	input.Items[0].Ratio = customerRatio
	if customerRatio == "1" {
		input.Items[0].RatioConfigured = common.GetPointer(true)
	}
	_, err = model.SaveResellerConfig(agent.Id, fixture.user.Id, false, input)
	require.NoError(t, err)

	return agent.Id
}

func TestPersonalBillingHTTPProtocols(t *testing.T) {
	for _, protocol := range []struct {
		name, path, request, response, contentType string
		format                                     types.RelayFormat
	}{
		{"chat JSON", "/v1/chat/completions", `{"model":"ws-billing","messages":[{"role":"user","content":"hello"}]}`, `{"id":"chat-qa","object":"chat.completion","model":"gpt-4o","choices":[{"index":0,"message":{"role":"assistant","content":"hello"},"finish_reason":"stop"}],"usage":{"prompt_tokens":1,"completion_tokens":1,"total_tokens":2}}`, "application/json", types.RelayFormatOpenAI},
		{"chat SSE", "/v1/chat/completions", `{"model":"ws-billing","messages":[{"role":"user","content":"hello"}],"stream":true}`, "data: {\"id\":\"chat-qa\",\"model\":\"gpt-4o\",\"choices\":[{\"index\":0,\"delta\":{\"content\":\"hello\"}}]}\n\ndata: {\"id\":\"chat-qa\",\"model\":\"gpt-4o\",\"choices\":[{\"index\":0,\"delta\":{},\"finish_reason\":\"stop\"}],\"usage\":{\"prompt_tokens\":1,\"completion_tokens\":1,\"total_tokens\":2}}\n\ndata: [DONE]\n\n", "text/event-stream", types.RelayFormatOpenAI},
		{"image JSON", "/v1/images/generations", `{"model":"ws-billing","prompt":"a square","n":1}`, `{"created":1,"data":[{"b64_json":"synthetic-image"}]}`, "application/json", types.RelayFormatOpenAIImage},
		{"embedding JSON", "/v1/embeddings", `{"model":"ws-billing","input":"hello"}`, `{"object":"list","model":"gpt-4o","data":[{"object":"embedding","index":0,"embedding":[0.1]}],"usage":{"prompt_tokens":1,"total_tokens":1}}`, "application/json", types.RelayFormatEmbedding},
		{"Claude JSON", "/v1/messages", `{"model":"ws-billing","max_tokens":10,"messages":[{"role":"user","content":"hello"}]}`, `{"id":"msg-synthetic","type":"message","role":"assistant","model":"gpt-4o","content":[{"type":"text","text":"hello"}],"usage":{"input_tokens":1,"output_tokens":1},"stop_reason":"end_turn"}`, "application/json", types.RelayFormatClaude},
		{"Gemini JSON", "/v1beta/models/ws-billing:generateContent", `{"contents":[{"role":"user","parts":[{"text":"hello"}]}]}`, `{"candidates":[{"content":{"role":"model","parts":[{"text":"hello"}]},"finishReason":"STOP"}],"usageMetadata":{"promptTokenCount":1,"candidatesTokenCount":1,"totalTokenCount":2}}`, "application/json", types.RelayFormatGemini},
		{"rerank JSON", "/v1/rerank", `{"model":"ws-billing","query":"hello","documents":["hello world"]}`, `{"id":"rerank-synthetic","results":[{"index":0,"relevance_score":0.9}],"meta":{"billed_units":{"search_units":1}}}`, "application/json", types.RelayFormatRerank},

		{"audio speech", "/v1/audio/speech", `{"model":"ws-billing","input":"hello","voice":"alloy"}`, "synthetic-audio", "audio/mpeg", types.RelayFormatOpenAIAudio},
	} {
		for _, scenario := range []string{"success", "insufficient before send", "upstream failure refund", "default ratio"} {
			t.Run(protocol.name+"/"+scenario, func(t *testing.T) {
				fixture := newResponsesWSBillingTest(t, `tier("request", fixed(0.002))`, func(*websocket.Conn, *http.Request) {})
				ratio := "0.9"
				initial := int64(950)
				charge := int64(900)
				if scenario == "default ratio" {
					ratio = ""
					initial = 1100
					charge = 800
				}
				if scenario == "insufficient before send" {
					initial = 800
				}
				agentID := seedPersonalRelayAccount(t, fixture, ratio, initial)
				routePath := protocol.path
				switch protocol.format {
				case types.RelayFormatClaude:
					require.NoError(t, model.DB.Model(fixture.channel).Update("type", constant.ChannelTypeAnthropic).Error)
				case types.RelayFormatGemini:
					routePath = "/v1beta/models/*path"
					require.NoError(t, model.DB.Model(fixture.channel).Update("type", constant.ChannelTypeGemini).Error)
				case types.RelayFormatRerank:
					require.NoError(t, model.DB.Model(fixture.channel).Update("type", constant.ChannelTypeCohere).Error)
				}
				fixture.engine.POST(routePath, middleware.TokenAuth(), middleware.Distribute(), func(c *gin.Context) { defer func() { fixture.httpDone <- struct{}{} }(); Relay(c, protocol.format) })
				var reached atomic.Int32
				fixture.httpUpstream = func(w http.ResponseWriter, _ *http.Request) {
					reached.Add(1)
					if scenario == "upstream failure refund" {
						w.Header().Set("Content-Type", "application/json")
						w.WriteHeader(400)
						_, _ = io.WriteString(w, `{"error":{"message":"synthetic upstream rejection","type":"invalid_request_error"}}`)
						return
					}
					w.Header().Set("Content-Type", protocol.contentType)
					_, _ = io.WriteString(w, protocol.response)
				}
				request, err := http.NewRequest(http.MethodPost, fixture.gatewayURL+protocol.path, strings.NewReader(protocol.request))
				require.NoError(t, err)
				request.Header.Set("Authorization", "Bearer sk-"+fixture.token.Key)
				request.Header.Set("Content-Type", "application/json")
				response, err := (&http.Client{Timeout: 10 * time.Second}).Do(request)
				require.NoError(t, err)
				body, err := io.ReadAll(response.Body)
				require.NoError(t, err)
				require.NoError(t, response.Body.Close())
				select {
				case <-fixture.httpDone:
				case <-time.After(time.Second):
					t.Fatal("relay handler did not finish")
				}
				fixture.closeAndWait(t)
				var user model.User
				require.NoError(t, model.DB.First(&user, fixture.user.Id).Error)
				for range 2 {
					_, err := model.ProcessResellerEvents(100)
					require.NoError(t, err)
				}
				var account model.ResellerAccount
				require.NoError(t, model.DB.First(&account, "user_id = ?", agentID).Error)
				switch scenario {
				case "insufficient before send":
					assert.Equal(t, http.StatusForbidden, response.StatusCode, string(body))
					assert.Zero(t, reached.Load())
					assert.Equal(t, initial, user.Quota)
					assert.EqualValues(t, 10000, account.Balance)
				case "upstream failure refund":
					assert.Equal(t, http.StatusBadRequest, response.StatusCode, string(body))
					assert.EqualValues(t, 1, reached.Load())
					assert.Equal(t, initial, user.Quota)
					assert.EqualValues(t, 10000, account.Balance)
				default:
					assert.Equal(t, http.StatusOK, response.StatusCode, string(body))
					assert.EqualValues(t, 1, reached.Load())
					assert.Equal(t, initial-charge, user.Quota)
					assert.EqualValues(t, 9200, account.Balance)
				}
				assert.Zero(t, account.Reserved)
			})
		}
	}
}

func TestPersonalBillingResponsesWebSocket(t *testing.T) {
	for _, scenario := range []string{"success", "insufficient", "failure refund", "ratio one"} {
		t.Run(scenario, func(t *testing.T) {
			var calls atomic.Int32
			terminal := `{"type":"response.completed","response":{"id":"personal-ws","status":"completed","model":"ws-billing","output":[],"usage":{"input_tokens":1000,"output_tokens":10,"total_tokens":1010}}}`
			if scenario == "failure refund" {
				terminal = `{"type":"error","status":400,"error":{"type":"invalid_request_error","message":"Synthetic rejection"}}`
			}
			fixture := newResponsesWSBillingTest(t, `tier("request", fixed(0.002))`, func(ws *websocket.Conn, _ *http.Request) {
				if _, _, err := ws.ReadMessage(); err != nil {
					return
				}
				calls.Add(1)
				if err := ws.WriteMessage(websocket.TextMessage, []byte(terminal)); !assert.NoError(t, err) {
					return
				}
				_, _, _ = ws.ReadMessage()
			})
			ratio, initial, charge := "0.9", int64(950), int64(900)
			if scenario == "ratio one" {
				ratio, initial, charge = "1", 1100, 1000
			}
			if scenario == "insufficient" {
				initial, charge = 850, 0
			}
			if scenario == "failure refund" {
				charge = 0
			}
			agentID := seedPersonalRelayAccount(t, fixture, ratio, initial)
			require.NoError(t, fixture.client.WriteMessage(websocket.TextMessage, []byte(`{"type":"response.create","model":"ws-billing","input":"synthetic"}`)))
			event := readResponsesWSTestEvent(t, fixture.client)
			if scenario == "success" || scenario == "ratio one" {
				assert.Equal(t, "response.completed", event["type"])
			} else {
				assert.Equal(t, "error", event["type"])
			}
			fixture.closeAndWait(t)
			var user model.User
			require.NoError(t, model.DB.First(&user, fixture.user.Id).Error)
			assert.Equal(t, initial-charge, user.Quota)
			_, err := model.ProcessResellerEvents(100)
			require.NoError(t, err)
			var account model.ResellerAccount
			require.NoError(t, model.DB.First(&account, "user_id = ?", agentID).Error)
			wantA := int64(10000)
			if charge > 0 {
				wantA -= 800
			}
			assert.Equal(t, wantA, account.Balance)
			assert.Zero(t, account.Reserved)
			if scenario == "insufficient" {
				assert.Zero(t, calls.Load())
			} else {
				assert.EqualValues(t, 1, calls.Load())
			}
		})
	}
}

func TestPersonalBillingRealtime(t *testing.T) {
	for _, scenario := range []string{"success", "insufficient", "zero usage", "ratio one"} {
		t.Run(scenario, func(t *testing.T) {
			var calls atomic.Int32
			fixture := newResponsesWSBillingTest(t, `tier("base", p * 2)`, func(ws *websocket.Conn, _ *http.Request) {
				calls.Add(1)
				event := `{"type":"response.done","response":{"status":"completed","usage":{"total_tokens":1000,"input_tokens":1000,"output_tokens":0,"input_token_details":{"text_tokens":1000},"output_token_details":{"text_tokens":0}}}}`
				if scenario == "zero usage" {
					event = `{"type":"session.created","session":{"id":"synthetic-session"}}`
				}
				if !assert.NoError(t, ws.WriteMessage(websocket.TextMessage, []byte(event))) {
					return
				}
				_, _, _ = ws.ReadMessage()
			})
			// Realtime rejects fixed expressions by contract; use the original built-in
			// token engine here, without changing how it prices ordinary requests.
			require.NoError(t, config.GlobalConfig.LoadFromDB(map[string]string{"billing_setting.billing_mode": `{}`, "billing_setting.billing_expr": `{}`}))
			previous := ratio_setting.ModelPrice2JSONString()
			previousRatios := ratio_setting.ModelRatio2JSONString()
			require.NoError(t, ratio_setting.UpdateModelRatioByJSONString(`{"ws-billing":1}`))
			t.Cleanup(func() { require.NoError(t, ratio_setting.UpdateModelRatioByJSONString(previousRatios)) })
			require.NoError(t, ratio_setting.UpdateModelPriceByJSONString(`{}`))
			t.Cleanup(func() { require.NoError(t, ratio_setting.UpdateModelPriceByJSONString(previous)) })
			ratio, initial, charge := "0.9", int64(950), int64(900)
			if scenario == "ratio one" {
				ratio, initial, charge = "1", 1100, 1000
			}
			if scenario == "insufficient" {
				initial, charge = -1, 0
			}
			if scenario == "zero usage" {
				charge = 0
			}
			agentID := seedPersonalRelayAccount(t, fixture, ratio, initial)
			done := make(chan struct{})
			fixture.engine.GET("/v1/realtime", middleware.TokenAuth(), middleware.Distribute(), func(c *gin.Context) {
				defer close(done)
				c.Set(common.RequestIdKey, "personal-realtime")
				Relay(c, types.RelayFormatOpenAIRealtime)
			})
			client, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(fixture.gatewayURL, "http")+"/v1/realtime?model=ws-billing", http.Header{"Authorization": []string{"Bearer sk-" + fixture.token.Key}})
			require.NoError(t, err)
			require.NoError(t, client.SetReadDeadline(time.Now().Add(5*time.Second)))
			_, _, err = client.ReadMessage()
			require.NoError(t, err)
			require.NoError(t, client.Close())
			select {
			case <-done:
			case <-time.After(5 * time.Second):
				t.Fatal("realtime handler did not finish")
			}
			fixture.closeAndWait(t)
			var user model.User
			require.NoError(t, model.DB.First(&user, fixture.user.Id).Error)
			assert.Equal(t, initial-charge, user.Quota)
			_, err = model.ProcessResellerEvents(100)
			require.NoError(t, err)
			var account model.ResellerAccount
			require.NoError(t, model.DB.First(&account, "user_id = ?", agentID).Error)
			wantA := int64(10000)
			if charge > 0 {
				wantA -= 800
			}
			assert.Equal(t, wantA, account.Balance)
			assert.Zero(t, account.Reserved)
			if scenario == "insufficient" {
				assert.Zero(t, calls.Load())
			} else {
				assert.EqualValues(t, 1, calls.Load())
			}
		})
	}
}

func TestRealtimePricingHTTPRelay(t *testing.T) {
	for _, tc := range []struct {
		name, userRatio, organizationRatio, source string
		legacyRatio, expected                      int
	}{
		{"organization inherited", "", "0.8", "organization", 500000, 800},
		{"personal override over discount", "2", "0.5", "user", 500000, 2000},
		{"personal override over markup", "0.2", "1.5", "user", 1500000, 200},
		{"explicit base", "1", "0.8", "user", 500000, 1000},
		{"personal markup", "5", "0.8", "user", 500000, 5000},
		{"system fallback", "", "", "system", 1500000, 1000},
	} {
		t.Run(tc.name, func(t *testing.T) {
			terminal := `{"type":"response.completed","response":{"id":"realtime-pricing","status":"completed","usage":{"input_tokens":1000,"output_tokens":10,"total_tokens":1010}}}`
			fixture := newResponsesWSBillingTest(t, `tier("request", fixed(0.002))`, func(*websocket.Conn, *http.Request) {}, terminal)
			require.NoError(t, model.DB.AutoMigrate(&model.ResellerFundingSnapshot{}, &model.ResellerIdentity{}, &model.ResellerAccount{}, &model.ResellerConfigRevision{}, &model.ResellerRequest{}, &model.ResellerEvent{}, &model.ResellerBillingReceipt{}, &model.ResellerProjection{}))
			root := model.User{Username: "realtime-root", Role: common.RoleRootUser, Status: common.UserStatusEnabled, AffCode: "realtime-root"}
			require.NoError(t, model.DB.Create(&root).Error)
			legacy := seedRetiredOrganizationDiscount(t, model.DB, fixture.user.Id, fixture.channel.Id, tc.legacyRatio)
			_, err := model.MigrateRealtimePricing(root.Id, "freeze")
			require.NoError(t, err)
			_, err = model.MigrateRealtimePricing(root.Id, "activate")
			require.NoError(t, err)
			input := model.RealtimePricingInput{Items: []model.RealtimePricingItem{{Model: "ws-billing", Ratio: tc.organizationRatio, ChannelIDs: []int{fixture.channel.Id}}}}
			if tc.organizationRatio != "" {
				_, err = model.SaveRealtimePricing(root.Id, "organization", legacy.OrganizationId, input)
				require.NoError(t, err)
			}
			if tc.userRatio != "" {
				input.Items[0].Ratio = tc.userRatio
				_, err = model.SaveRealtimePricing(root.Id, "user", fixture.user.Id, input)
				require.NoError(t, err)
			}
			require.NoError(t, model.DB.Model(fixture.token).Update("remain_quota", tc.expected+50).Error)
			initial := int64(tc.expected + 50)
			require.NoError(t, model.DB.Model(fixture.user).Update("quota", initial).Error)
			called := make(chan int64, 1)
			fixture.httpUpstream = func(w http.ResponseWriter, r *http.Request) {
				var user model.User
				require.NoError(t, model.DB.First(&user, fixture.user.Id).Error)
				called <- user.Quota
				w.Header().Set("Content-Type", "text/event-stream")
				_, _ = fmt.Fprintf(w, "data: %s\n\n", terminal)
			}
			request, err := http.NewRequest(http.MethodPost, fixture.gatewayURL+"/v1/responses", strings.NewReader(`{"model":"ws-billing","input":"hello","stream":true}`))
			require.NoError(t, err)
			request.Header.Set("Authorization", "Bearer sk-"+fixture.token.Key)
			request.Header.Set("Content-Type", "application/json")
			response, err := (&http.Client{Timeout: 10 * time.Second}).Do(request)
			require.NoError(t, err)
			body, err := io.ReadAll(response.Body)
			require.NoError(t, err)
			require.NoError(t, response.Body.Close())
			require.Equal(t, http.StatusOK, response.StatusCode, string(body))
			assert.EqualValues(t, 50, <-called, "upstream sees discounted reservation")
			<-fixture.httpDone
			fixture.closeAndWait(t)
			var user model.User
			require.NoError(t, model.DB.First(&user, fixture.user.Id).Error)
			assert.EqualValues(t, 50, user.Quota)
			assert.EqualValues(t, tc.expected, user.UsedQuota)
			var token model.Token
			require.NoError(t, model.DB.First(&token, fixture.token.Id).Error)
			assert.EqualValues(t, 50, token.RemainQuota)
			assert.EqualValues(t, tc.expected, token.UsedQuota)
			var log model.Log
			require.NoError(t, model.LOG_DB.Where("user_id = ? AND type = ?", user.Id, model.LogTypeConsume).First(&log).Error)
			assert.Equal(t, tc.expected, log.Quota)
			var other map[string]any
			require.NoError(t, common.UnmarshalJsonStr(log.Other, &other))
			assert.Equal(t, tc.source, other["pricing_source"])
			assert.EqualValues(t, 1000, other["base_quota"])
			if admin, ok := other["admin_info"].(map[string]any); ok {
				assert.NotContains(t, admin, "organization_discount")
			}
		})
	}
}

func TestPersonalBillingHTTPAutoGroupRetryReservesSelectedGroup(t *testing.T) {
	for _, tc := range []struct {
		name, groupRatios, pricing string
		balance, charge            int64
		status, vipCalls           int
	}{
		{"higher reservation rejected", `{"default":1,"vip":2}`, "reseller", 1200, 0, http.StatusForbidden, 0},
		{"free to paid reservation rejected", `{"default":0,"vip":2}`, "reseller", 1200, 0, http.StatusForbidden, 0},
		{"higher reservation paid before send", `{"default":1,"vip":2}`, "reseller", 1800, 1600, http.StatusOK, 1},
		{"legacy free to paid denied before forwarding", `{"default":0,"vip":2}`, "legacy", 1800, 0, http.StatusForbidden, 0},
		{"legacy free to paid reserves before forwarding", `{"default":0,"vip":2}`, "legacy", 2500, 2000, http.StatusOK, 1},
		{"original price retry refunds unaffordable top-up", `{"default":1,"vip":1}`, "discounts", 900, 0, http.StatusForbidden, 0},
		{"original price retry reserves and settles full price", `{"default":1,"vip":1}`, "discounts", 1100, 1000, http.StatusOK, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fixture := newResponsesWSBillingTest(t, `tier("request", fixed(0.002))`, func(*websocket.Conn, *http.Request) {})
			configureTokenAutoGroupsTest(t, "2", `["default","vip"]`)
			require.NoError(t, setting.UpdateUserUsableGroupsByJSONString(`{"auto":"Auto","default":"Default","vip":"VIP"}`))
			require.NoError(t, ratio_setting.UpdateGroupRatioByJSONString(tc.groupRatios))
			require.NoError(t, config.GlobalConfig.LoadFromDB(map[string]string{"billing_setting.billing_mode": "{}"}))
			savedPrices, savedRetries := ratio_setting.ModelPrice2JSONString(), common.RetryTimes
			t.Cleanup(func() {
				common.RetryTimes = savedRetries
				require.NoError(t, ratio_setting.UpdateModelPriceByJSONString(savedPrices))
			})
			common.RetryTimes = 1
			require.NoError(t, ratio_setting.UpdateModelPriceByJSONString(`{"ws-billing":0.002}`))
			token, err := model.GetTokenByKey(fixture.token.Key, true)
			require.NoError(t, err)
			token.Group, token.CrossGroupRetry = "auto", true
			require.NoError(t, token.Update())

			expensive := &model.Channel{Name: "expensive", Key: "expensive-key", Type: fixture.channel.Type, Group: "vip", Models: "ws-billing", BaseURL: fixture.channel.BaseURL, Status: common.ChannelStatusEnabled}
			require.NoError(t, model.DB.Create(expensive).Error)
			require.NoError(t, model.DB.Create(&model.Ability{ChannelId: expensive.Id, Model: "ws-billing", Group: "vip", Enabled: true}).Error)
			t.Cleanup(func() {
				require.NoError(t, model.DB.Where("channel_id = ?", expensive.Id).Delete(&model.Ability{}).Error)
				require.NoError(t, model.DB.Delete(expensive).Error)
			})
			switch tc.pricing {
			case "legacy":
				previousFree := operation_setting.GetQuotaSetting().EnableFreeModelPreConsume
				operation_setting.GetQuotaSetting().EnableFreeModelPreConsume = false
				t.Cleanup(func() { operation_setting.GetQuotaSetting().EnableFreeModelPreConsume = previousFree })
				require.NoError(t, model.DB.Model(fixture.user).Update("quota", tc.balance).Error)
			case "discounts":
				db := model.DB
				require.NoError(t, db.AutoMigrate(&model.ResellerFundingSnapshot{}, &model.ResellerIdentity{}, &model.ResellerRequest{}, &model.ResellerEvent{}, &model.ResellerBillingReceipt{}, &model.ResellerProjection{}))
				root := model.User{Username: "retry-root", AffCode: "retry-root", Role: common.RoleRootUser, Status: common.UserStatusEnabled}
				require.NoError(t, db.Create(&root).Error)
				require.NoError(t, db.Create(&model.RealtimePricingState{ID: 1, Phase: "active"}).Error)
				require.NoError(t, db.Model(fixture.user).Update("quota", tc.balance).Error)
				_, err = model.SaveRealtimePricing(root.Id, "user", fixture.user.Id, model.RealtimePricingInput{
					Mode:  model.PricingModeDiscounts,
					Items: []model.RealtimePricingItem{{Model: "ws-billing", Scope: "model", Ratio: "0.8", OriginalPriceChannelIDs: []int{expensive.Id}}},
				})
				require.NoError(t, err)
			case "reseller":
				agentID := seedPersonalRelayAccount(t, fixture, "0.8", tc.balance)
				items := []model.ResellerConfigItem{
					{Model: "ws-billing", ChannelID: fixture.channel.Id, Authorized: true, Ratio: "0.8"},
					{Model: "ws-billing", ChannelID: expensive.Id, Authorized: true, Ratio: "0.8"},
				}
				var root model.User
				require.NoError(t, model.DB.Where("role = ?", common.RoleRootUser).First(&root).Error)
				_, err = model.SaveResellerConfig(root.Id, agentID, true, model.ResellerConfigInput{ExpectedRevision: 1, Items: items})
				require.NoError(t, err)
				_, err = model.SaveResellerConfig(agentID, fixture.user.Id, false, model.ResellerConfigInput{ExpectedRevision: 1, Items: items})
				require.NoError(t, err)
			}

			var cheapCalls, vipCalls atomic.Int32
			fixture.httpUpstream = func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get("Authorization") != "Bearer expensive-key" {
					cheapCalls.Add(1)
					if tc.pricing == "discounts" {
						var user model.User
						if assert.NoError(t, model.DB.First(&user, fixture.user.Id).Error) {
							assert.Equal(t, tc.balance-800, user.Quota)
						}
					}
					http.Error(w, "retry in next group", http.StatusServiceUnavailable)
					return
				}
				vipCalls.Add(1)
				var user model.User
				if assert.NoError(t, model.DB.First(&user, fixture.user.Id).Error) {
					assert.Equal(t, tc.balance-tc.charge, user.Quota, "actual group charge is reserved before upstream receives the attempt")
				}
				w.Header().Set("Content-Type", "text/event-stream")
				_, _ = fmt.Fprint(w, "data: {\"type\":\"response.completed\",\"response\":{\"id\":\"retry\",\"status\":\"completed\",\"usage\":{\"input_tokens\":10,\"output_tokens\":1,\"total_tokens\":11}}}\n\ndata: [DONE]\n\n")
			}

			request, err := http.NewRequest(http.MethodPost, fixture.gatewayURL+"/v1/responses", strings.NewReader(`{"model":"ws-billing","input":"hello","stream":true}`))
			require.NoError(t, err)
			request.Header.Set("Authorization", "Bearer sk-"+fixture.token.Key)
			request.Header.Set("Content-Type", "application/json")
			response, err := (&http.Client{Timeout: 10 * time.Second}).Do(request)
			require.NoError(t, err)
			body, err := io.ReadAll(response.Body)
			require.NoError(t, err)
			require.NoError(t, response.Body.Close())
			if tc.pricing == "legacy" {
				require.Positive(t, cheapCalls.Load(), string(body))
			} else {
				require.EqualValues(t, 2, cheapCalls.Load(), string(body))
			}
			<-fixture.httpDone
			assert.EqualValues(t, tc.vipCalls, vipCalls.Load())
			assert.Equal(t, tc.status, response.StatusCode, string(body))
			var user model.User
			require.NoError(t, model.DB.First(&user, fixture.user.Id).Error)
			assert.Equal(t, tc.balance-tc.charge, user.Quota)
			if tc.pricing == "discounts" && tc.vipCalls > 0 {
				var log model.Log
				require.NoError(t, model.LOG_DB.Where("user_id = ? AND type = ?", user.Id, model.LogTypeConsume).First(&log).Error)
				assert.Equal(t, expensive.Id, log.ChannelId)
				assert.EqualValues(t, tc.charge, log.Quota)
				var other map[string]any
				require.NoError(t, common.UnmarshalJsonStr(log.Other, &other))
				assert.EqualValues(t, 1, other["personal_ratio"])
				assert.Equal(t, "system", other["pricing_source"])
			}
		})
	}
}

func TestRealtimePricingBlockedPoolRejectsBeforeDispatch(t *testing.T) {
	require.NoError(t, i18n.Init())
	fixture := newResponsesWSBillingTest(t, `tier("request", fixed(0.002))`, func(*websocket.Conn, *http.Request) {})
	db := model.DB
	require.NoError(t, db.AutoMigrate(&model.ResellerIdentity{}))
	root := model.User{Username: "pool-root", AffCode: "pool-root", Role: common.RoleRootUser, Status: common.UserStatusEnabled}
	require.NoError(t, db.Create(&root).Error)
	require.NoError(t, db.Create(&model.RealtimePricingState{ID: 1, Phase: "active"}).Error)
	org := seedRetiredOrganizationDiscount(t, db, fixture.user.Id, fixture.channel.Id, 900000)
	_, err := model.SaveRealtimePricing(root.Id, "organization", org.OrganizationId, model.RealtimePricingInput{
		Mode:  model.PricingModeDiscounts,
		Items: []model.RealtimePricingItem{{Model: "ws-billing", Scope: "model", Ratio: "0.8", ExcludedChannelIDs: []int{fixture.channel.Id}}},
	})
	require.NoError(t, err)
	_, err = model.SaveRealtimePricing(root.Id, "user", fixture.user.Id, model.RealtimePricingInput{
		Mode:  model.PricingModeDiscounts,
		Items: []model.RealtimePricingItem{{Model: "ws-billing", Scope: "model", Ratio: "0.5"}},
	})
	require.NoError(t, err)

	var calls atomic.Int32
	fixture.httpUpstream = func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusOK)
	}
	request := httptest.NewRequest(http.MethodPost, "/v1/responses", strings.NewReader(`{"model":"ws-billing","input":"hello"}`))
	request.Header.Set("Authorization", "Bearer sk-"+fixture.token.Key)
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	fixture.engine.ServeHTTP(response, request)
	require.Equal(t, http.StatusServiceUnavailable, response.Code, response.Body.String())
	assert.Contains(t, response.Body.String(), "pricing_channel_unavailable")
	assert.Zero(t, calls.Load())

	require.NoError(t, fixture.client.WriteMessage(websocket.TextMessage, []byte(`{"type":"response.create","model":"ws-billing","input":"hello"}`)))
	event := readResponsesWSTestEvent(t, fixture.client)
	require.Equal(t, "error", event["type"])
	assert.Equal(t, "pricing_channel_unavailable", event["error"].(map[string]any)["code"])
	fixture.closeAndWait(t)
	assert.Zero(t, fixture.connections.Load())
	var user model.User
	var token model.Token
	require.NoError(t, db.First(&user, fixture.user.Id).Error)
	require.NoError(t, db.First(&token, fixture.token.Id).Error)
	assert.EqualValues(t, 100000, user.Quota)
	assert.EqualValues(t, 3000, token.RemainQuota)
	assert.Zero(t, user.UsedQuota)
	assert.Zero(t, token.UsedQuota)
}

func TestRealtimePricingRejectsWebSocketChannelAfterScopeChange(t *testing.T) {
	require.NoError(t, i18n.Init())
	var received atomic.Int32
	fixture := newResponsesWSBillingTest(t, `tier("request", fixed(0.002))`, func(ws *websocket.Conn, _ *http.Request) {
		for {
			if _, _, err := ws.ReadMessage(); err != nil {
				return
			}
			received.Add(1)
			if err := ws.WriteMessage(websocket.TextMessage, []byte(`{"type":"response.completed","response":{"id":"scope-change","status":"completed","model":"ws-billing","output":[],"usage":{"input_tokens":1,"output_tokens":1,"total_tokens":2}}}`)); err != nil {
				return
			}
		}
	})
	db := model.DB
	require.NoError(t, db.AutoMigrate(&model.ResellerIdentity{}, &model.ResellerRequest{}, &model.ResellerBillingReceipt{}, &model.ResellerFundingSnapshot{}, &model.ResellerEvent{}, &model.ResellerProjection{}))
	root := model.User{Username: "scope-change-root", AffCode: "scope-change-root", Role: common.RoleRootUser, Status: common.UserStatusEnabled}
	require.NoError(t, db.Create(&root).Error)
	require.NoError(t, db.Create(&model.RealtimePricingState{ID: 1, Phase: "active"}).Error)
	payload := []byte(`{"type":"response.create","model":"ws-billing","input":"synthetic"}`)
	require.NoError(t, fixture.client.WriteMessage(websocket.TextMessage, payload))
	require.Equal(t, "response.completed", readResponsesWSTestEvent(t, fixture.client)["type"])

	alternate := model.Channel{Name: "new-pricing-scope", Models: "ws-billing", Group: "default", Status: common.ChannelStatusEnabled}
	require.NoError(t, db.Create(&alternate).Error)
	_, err := model.SaveRealtimePricing(root.Id, "user", fixture.user.Id, model.RealtimePricingInput{
		Items: []model.RealtimePricingItem{{Model: "ws-billing", Ratio: "1", ChannelIDs: []int{alternate.Id}}},
	})
	require.NoError(t, err)
	require.NoError(t, fixture.client.WriteMessage(websocket.TextMessage, payload))
	event := readResponsesWSTestEvent(t, fixture.client)
	require.Equal(t, "error", event["type"])
	require.Equal(t, "pricing_channel_unavailable", event["error"].(map[string]any)["code"])
	fixture.closeAndWait(t)
	assert.EqualValues(t, 1, received.Load())
}
