package router

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/middleware"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/pkg/jsplugin"
	"github.com/QuantumNous/new-api/plugins"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/ratio_setting"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestVideoSubmissionUpstreamErrors(t *testing.T) {
	const videoModel = "doubao-seedance-2-0-260128"
	const imageModel = "doubao-seedream-5-0-lite-260128"
	const hailuoModel = "T2V-01"
	const nativePath = "/doubao/api/v3/contents/generations/tasks"
	h := newRelayHarness(t)
	require.NoError(t, model.DB.AutoMigrate(&model.SeedanceEnhanceConfig{}))
	previousErrorLog := constant.ErrorLogEnabled
	constant.ErrorLogEnabled = true
	t.Cleanup(func() { constant.ErrorLogEnabled = previousErrorLog })
	previousPrices := ratio_setting.ModelPrice2JSONString()
	require.NoError(t, ratio_setting.UpdateModelPriceByJSONString(`{"`+videoModel+`":0.01,"`+imageModel+`":0.01,"`+hailuoModel+`":0.01}`))
	t.Cleanup(func() { require.NoError(t, ratio_setting.UpdateModelPriceByJSONString(previousPrices)) })
	ch := h.newChannel(constant.ChannelTypeDoubaoVideo, "test-video-key")
	ch.Models = videoModel + "," + imageModel
	h.install(t, ch)

	engine := gin.New()
	engine.Use(middleware.RequestId())
	SetVideoRouter(engine)
	SetTaskRouter(engine)
	SetTaskPluginProtocolRouter(engine)
	doubao, ok := jsplugin.DefaultRegistry.Get("doubao")
	require.True(t, ok)
	hailuo, ok := jsplugin.DefaultRegistry.Get("hailuo")
	require.True(t, ok)
	registry := jsplugin.NewRegistry()
	require.NoError(t, registry.ReplaceOverrides([]*jsplugin.LoadedPlugin{doubao, hailuo}))
	require.NoError(t, registry.SetGenerationPreparer(newPluginGenerationBuilder(engine.Routes(), nil, productionPluginRouteHandlers).prepare))
	engine.NoRoute((&pluginRouteDispatcher{registry: registry}).dispatch)

	prompt := strings.Repeat("A lighthouse at dawn. ", 300) + "Last frame."
	for _, tc := range []struct {
		name, path, reply string
		status            int
	}{
		{"native server error", nativePath, `{"error":{"message":"SQLSTATE 22001: Data too long for column 'prompt' at row 1; stack: vendor-private.go:125"}}`, http.StatusInternalServerError},
		{"OpenAI video server error", "/v1/videos", "SQLSTATE 22001: Data too long for column 'prompt' at row 1\nstack: vendor-private.go:125", http.StatusInternalServerError},
		{"legacy video server error", "/v1/video/generations", `{"message":"SQLSTATE 22001: Data too long for column 'prompt' at row 1; stack: vendor-private.go:125"}`, http.StatusInternalServerError},
		{"Responses server error", "/v1/responses", `{"error":{"message":"SQLSTATE 22001: Data too long for column 'prompt' at row 1; stack: vendor-private.go:125"}}`, http.StatusInternalServerError},
		{"native prompt limit", nativePath, `{"error":{"code":"prompt_too_long","message":"The prompt is too long."}}`, http.StatusBadRequest},
		{"OpenAI video prompt limit", "/v1/videos", "The prompt is too long.", http.StatusUnprocessableEntity},
		{"business rejection in HTTP 200", "/v1/videos", `{"error":{"code":"prompt_too_long","message":"The prompt is too long."}}`, http.StatusOK},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h.upstream.reset()
			h.upstream.respond = func(w http.ResponseWriter, _ int, _ capturedRequest) {
				if strings.HasPrefix(tc.reply, "{") {
					w.Header().Set("Content-Type", "application/json")
				}
				w.WriteHeader(tc.status)
				_, _ = io.WriteString(w, tc.reply)
			}
			input := gin.H{"model": videoModel}
			switch tc.path {
			case nativePath:
				input["content"] = []gin.H{{"type": "text", "text": prompt}}
			case "/v1/responses":
				input["input"] = prompt
				input["background"] = true
			default:
				input["prompt"] = prompt
			}
			body, err := common.Marshal(input)
			require.NoError(t, err)
			req := httptest.NewRequest(http.MethodPost, tc.path, bytes.NewReader(body))
			req.Header.Set("Authorization", "Bearer "+relayTestToken)
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Accept-Language", "en")
			recorder := httptest.NewRecorder()
			engine.ServeHTTP(recorder, req)
			h.waitIdle(t)

			sent := h.upstream.captured()
			require.NotEmpty(t, sent, recorder.Body.String())
			for _, attempt := range sent {
				var upstreamBody struct{ Content []struct{ Text string } }
				require.NoError(t, common.UnmarshalJsonStr(attempt.Body, &upstreamBody))
				require.Len(t, upstreamBody.Content, 1)
				require.Equal(t, prompt, upstreamBody.Content[0].Text)
			}
			wantStatus := tc.status
			if tc.status == http.StatusOK {
				wantStatus = http.StatusBadRequest
			}
			require.Equal(t, wantStatus, recorder.Code, recorder.Body.String())
			var response struct {
				Code    string
				Message string
				Error   struct {
					Code    string
					Message string
				}
			}
			require.NoError(t, common.Unmarshal(recorder.Body.Bytes(), &response))
			code, message := response.Code, response.Message
			if tc.path == nativePath || tc.path == "/v1/responses" {
				code, message = response.Error.Code, response.Error.Message
			}
			if tc.status == http.StatusInternalServerError {
				wantCode := "upstream_error"
				if tc.path == nativePath {
					wantCode = "InternalServiceError"
				}
				assert.Equal(t, wantCode, code)
				assert.Contains(t, strings.ToLower(message), "upstream video service")
				requestID := recorder.Header().Get(common.RequestIdKey)
				require.NotEmpty(t, requestID)
				assert.Contains(t, message, requestID)
				filter := model.LogFilter{Type: model.LogTypeError, RequestId: requestID}
				userLogs, _, err := model.GetUserLogs(h.userID, filter, 0, 10)
				require.NoError(t, err)
				require.NotEmpty(t, userLogs)
				for _, entry := range userLogs {
					assert.Equal(t, message, entry.Content)
					assert.NotContains(t, entry.Other, "SQLSTATE")
				}
				adminLogs, _, err := model.GetAllLogs(filter, 0, 10)
				require.NoError(t, err)
				require.NotEmpty(t, adminLogs)
				model.FormatAdminLogs(adminLogs)
				assert.Contains(t, adminLogs[0].Content, "SQLSTATE")
			} else {
				wantCode := "prompt_too_long"
				if tc.path == nativePath {
					wantCode = "InvalidParameter"
				}
				assert.Equal(t, wantCode, code)
				assert.Contains(t, strings.ToLower(message), "prompt")
				assert.Contains(t, strings.ToLower(message), "too long")
			}
			for _, private := range []string{"SQLSTATE", "column 'prompt'", "vendor-private.go", "A lighthouse"} {
				assert.NotContains(t, recorder.Body.String(), private)
			}
		})
	}
	t.Run("historical terminal task", func(t *testing.T) {
		task := &model.Task{
			TaskID: "task_stored_failure", UserId: h.userID, ChannelId: ch.Id, Group: "default",
			Platform: "doubao", Action: constant.TaskActionTextToVideo, Status: model.TaskStatusFailure,
			Properties:  model.Properties{OriginModelName: videoModel},
			PrivateData: model.TaskPrivateData{PluginState: []byte(`{"stack":"private-state"}`), Execution: &model.TaskExecutionSnapshot{RequestID: "original-video-submit-id"}},
		}
		task.SetData(gin.H{"status": "failed", "error": gin.H{"message": "The prompt is too long."},
			"debug": gin.H{"trace": "private-trace"}, "result_url": "https://private-result.invalid"})
		require.NoError(t, model.DB.Create(task).Error)
		for _, tc := range []struct{ reason, message string }{
			{"", "too long"},
			{"HTTP 500 internal vendor-private failure", "Upstream video service error (request id: original-video-submit-id)"},
			{"internal vendor-private detail", "The video task failed."},
		} {
			task.FailReason = tc.reason
			if strings.HasPrefix(tc.reason, "internal") {
				task.SetData(gin.H{"status": "failed", "message": "failed", "debug": gin.H{"trace": "private-trace: SELECT password FROM secrets"}})
			}
			require.NoError(t, model.DB.Save(task).Error)
			for _, path := range []string{"/v1/tasks/" + task.TaskID, "/v1/videos/" + task.TaskID,
				"/v1/video/generations/" + task.TaskID, nativePath + "/" + task.TaskID, "/v1/responses/resp_stored_failure"} {
				req := httptest.NewRequest(http.MethodGet, path, nil)
				req.Header.Set("Authorization", "Bearer "+relayTestToken)
				req.Header.Set("Accept-Language", "en")
				recorder := httptest.NewRecorder()
				engine.ServeHTTP(recorder, req)
				require.Equal(t, http.StatusOK, recorder.Code, "%s: %s", path, recorder.Body.String())
				assert.Contains(t, recorder.Body.String(), tc.message, path)
				for _, private := range []string{"private-trace", "private-state", "private-result", "vendor-private", "SELECT password"} {
					assert.NotContains(t, recorder.Body.String(), private, path)
				}
			}
		}
		var stored model.Task
		require.NoError(t, model.DB.First(&stored, task.ID).Error)
		assert.Equal(t, task.FailReason, stored.FailReason)
		assert.Contains(t, string(stored.Data), "private-trace")
		assert.Contains(t, string(stored.PrivateData.PluginState), "private-state")

		// The producer supports both media types. A video-looking model alias
		// on an explicitly identified image job must not change its response.
		task.Action = "text_to_image"
		task.FailReason = "Image dimensions must be positive"
		require.NoError(t, model.DB.Save(task).Error)
		req := httptest.NewRequest(http.MethodGet, "/v1/tasks/"+task.TaskID, nil)
		req.Header.Set("Authorization", "Bearer "+relayTestToken)
		recorder := httptest.NewRecorder()
		engine.ServeHTTP(recorder, req)
		require.Equal(t, http.StatusOK, recorder.Code)
		assert.Contains(t, recorder.Body.String(), task.FailReason)
	})
	t.Run("native image action with a video model name", func(t *testing.T) {
		h.upstream.reset()
		h.upstream.respond = func(w http.ResponseWriter, _ int, _ capturedRequest) {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = io.WriteString(w, "image generation failed")
		}
		submit := func(name string) *httptest.ResponseRecorder {
			req := httptest.NewRequest(http.MethodPost, "/doubao/api/v3/images/generations", strings.NewReader(`{"model":"`+name+`","prompt":"A lighthouse."}`))
			req.Header.Set("Authorization", "Bearer "+relayTestToken)
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Accept-Language", "en")
			recorder := httptest.NewRecorder()
			engine.ServeHTTP(recorder, req)
			h.waitIdle(t)
			return recorder
		}

		// The local plugin restricts this route to Seedream models.
		rejected := submit(videoModel)
		require.Equal(t, http.StatusBadRequest, rejected.Code, rejected.Body.String())
		assert.Contains(t, rejected.Body.String(), "InvalidParameter")
		assert.Contains(t, rejected.Body.String(), "is not allowed on this route")
		require.Empty(t, h.upstream.captured())

		// An explicit image action overrides a video model for error handling,
		// even for older plugins without the route's model restriction.
		ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
		ctx.Set(jsplugin.ContextKeyPinnedPlugin, jsplugin.PinnedPlugin{Generation: registry.Generation(), Plugin: doubao})
		info := &relaycommon.RelayInfo{OriginModelName: videoModel, TaskRelayInfo: &relaycommon.TaskRelayInfo{}}
		require.True(t, service.IsVideoSubmission(ctx, info))
		info.Action = "text_to_image"
		assert.False(t, service.IsVideoSubmission(ctx, info))

		recorder := submit(imageModel)
		sent := h.upstream.captured()
		require.NotEmpty(t, sent, recorder.Body.String())
		assert.Equal(t, "/api/v3/images/generations", sent[0].URL)
		require.Equal(t, http.StatusInternalServerError, recorder.Code, recorder.Body.String())
		assert.Contains(t, recorder.Body.String(), "Task request failed")
	})
	t.Run("Hailuo v1 native error status", func(t *testing.T) {
		channel := h.newChannel(constant.ChannelTypeMiniMax, "test-hailuo-key")
		channel.Models = hailuoModel
		h.install(t, channel)
		for _, tc := range []struct {
			name, upstreamMessage, publicMessage string
			httpStatus, nativeCode               int
		}{
			{"server failure", "SQLSTATE 22001: Data too long for column 'prompt'", "Upstream video service error", http.StatusInternalServerError, 1013},
			{"business rejection", "prompt is too long: vendor-private diagnostic", "too long", http.StatusOK, 2013},
		} {
			t.Run(tc.name, func(t *testing.T) {
				h.upstream.reset()
				reply, err := common.Marshal(gin.H{"base_resp": gin.H{"status_code": tc.nativeCode, "status_msg": tc.upstreamMessage}})
				require.NoError(t, err)
				h.upstream.respond = func(w http.ResponseWriter, _ int, _ capturedRequest) {
					w.Header().Set("Content-Type", "application/json")
					w.WriteHeader(tc.httpStatus)
					_, _ = w.Write(reply)
				}
				req := httptest.NewRequest(http.MethodPost, "/hailuo/v1/video_generation", strings.NewReader(`{"model":"`+hailuoModel+`","prompt":"A lighthouse."}`))
				req.Header.Set("Authorization", "Bearer "+relayTestToken)
				req.Header.Set("Content-Type", "application/json")
				req.Header.Set("Accept-Language", "en")
				recorder := httptest.NewRecorder()
				engine.ServeHTTP(recorder, req)
				h.waitIdle(t)
				require.NotEmpty(t, h.upstream.captured(), recorder.Body.String())
				require.Equal(t, tc.httpStatus, recorder.Code, recorder.Body.String())
				var response struct {
					Base struct {
						Code    int    `json:"status_code"`
						Message string `json:"status_msg"`
					} `json:"base_resp"`
				}
				require.NoError(t, common.Unmarshal(recorder.Body.Bytes(), &response))
				assert.Equal(t, tc.nativeCode, response.Base.Code)
				assert.Contains(t, response.Base.Message, tc.publicMessage)
				assert.NotContains(t, recorder.Body.String(), "SQLSTATE")
				assert.NotContains(t, recorder.Body.String(), "vendor-private")
				if tc.httpStatus == http.StatusInternalServerError {
					requestID := recorder.Header().Get(common.RequestIdKey)
					require.NotEmpty(t, requestID)
					assert.Contains(t, response.Base.Message, requestID)
				}
			})
		}
	})
}

func TestGetOpenAIVideoRouteRendersJimengTask(t *testing.T) {
	gin.SetMode(gin.TestMode)

	previousDB := model.DB
	previousDatabaseType := common.MainDatabaseType()
	previousLogDatabaseType := common.LogDatabaseType()
	previousSQLitePath := common.SQLitePath
	previousMasterNode := common.IsMasterNode
	previousRedisEnabled := common.RedisEnabled
	common.SQLitePath = t.TempDir() + "/router-video.db"
	common.IsMasterNode = false
	common.RedisEnabled = false
	t.Setenv("SQL_DSN", os.Getenv("TEST_VIDEO_SQL_DSN"))
	require.NoError(t, model.InitDB())
	database := model.DB
	require.NoError(t, database.AutoMigrate(&model.User{}, &model.Token{}, &model.Channel{}, &model.Task{}, &model.ResellerIdentity{}, &model.ResellerAccount{}))
	t.Cleanup(func() {
		sqlDB, closeErr := database.DB()
		require.NoError(t, closeErr)
		require.NoError(t, sqlDB.Close())
		model.DB = previousDB
		common.SetDatabaseTypes(previousDatabaseType, previousLogDatabaseType)
		common.SQLitePath = previousSQLitePath
		common.IsMasterNode = previousMasterNode
		common.RedisEnabled = previousRedisEnabled
	})

	require.NoError(t, database.Create(&model.User{
		Id:          91,
		Username:    "jimeng-fetch-user",
		Role:        common.RoleCommonUser,
		Status:      common.UserStatusEnabled,
		Quota:       100,
		Group:       "default",
		AuthVersion: 1,
	}).Error)
	require.NoError(t, database.Create(&model.Token{
		Id:             1,
		UserId:         91,
		Key:            "jimengfetch",
		Status:         common.TokenStatusEnabled,
		Name:           "jimeng fetch",
		ExpiredTime:    -1,
		UnlimitedQuota: true,
	}).Error)
	require.NoError(t, database.Create(&model.Channel{
		Id:     17,
		Type:   constant.ChannelTypeJimeng,
		Key:    "unused",
		Status: common.ChannelStatusEnabled,
		Name:   "jimeng fetch",
		Models: "jimeng_vgfm_t2v_l20",
		Group:  "default",
	}).Error)

	task := &model.Task{
		CreatedAt: 1710000000,
		UpdatedAt: 1710000060,
		TaskID:    "task_jimeng_public",
		Platform:  constant.TaskPlatform("jimeng"),
		UserId:    91,
		Group:     "default",
		ChannelId: 17,
		Status:    model.TaskStatusSuccess,
		Progress:  "100%",
		PrivateData: model.TaskPrivateData{
			ResultURL: "data:video/mp4;base64,ZGF0YQ==",
		},
	}
	task.SetData(map[string]any{
		"code": 10000,
		"data": map[string]any{
			"status":    "done",
			"task_id":   "jimeng-private-1",
			"video_url": "https://cdn.example/video.mp4",
		},
		"message": "success",
	})
	require.NoError(t, database.Create(task).Error)

	engine := gin.New()
	SetVideoRouter(engine)
	SetTaskPluginProtocolRouter(engine)
	request := httptest.NewRequest(http.MethodGet, "/v1/videos/task_jimeng_public", nil)
	request.Header.Set("Authorization", "Bearer sk-jimengfetch")
	recorder := httptest.NewRecorder()

	engine.ServeHTTP(recorder, request)

	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	var response struct {
		ID          string `json:"id"`
		Object      string `json:"object"`
		Status      string `json:"status"`
		Progress    int    `json:"progress"`
		CreatedAt   int64  `json:"created_at"`
		CompletedAt int64  `json:"completed_at"`
	}
	require.NoError(t, common.Unmarshal(recorder.Body.Bytes(), &response))
	assert.Equal(t, "task_jimeng_public", response.ID)
	assert.Equal(t, "video", response.Object)
	assert.Equal(t, "completed", response.Status)
	assert.Equal(t, 100, response.Progress)
	assert.Equal(t, int64(1710000000), response.CreatedAt)
	assert.Equal(t, int64(1710000060), response.CompletedAt)
	assert.NotContains(t, recorder.Body.String(), "cdn.example")
	assert.NotContains(t, recorder.Body.String(), "jimeng-private-1")

	for _, testCase := range []struct {
		name          string
		authorization string
		query         string
		wantStatus    int
	}{
		{name: "missing credential rejected", wantStatus: http.StatusUnauthorized},
		{name: "access rejected", query: "?access=not-a-video-credential", wantStatus: http.StatusUnauthorized},
		{name: "bearer accepted", authorization: "Bearer sk-jimengfetch", wantStatus: http.StatusOK},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			request := httptest.NewRequest(
				http.MethodGet,
				"/v1/videos/task_jimeng_public/content"+testCase.query,
				nil,
			)
			if testCase.authorization != "" {
				request.Header.Set("Authorization", testCase.authorization)
			}
			recorder := httptest.NewRecorder()
			engine.ServeHTTP(recorder, request)
			assert.Equal(t, testCase.wantStatus, recorder.Code, recorder.Body.String())
			if testCase.wantStatus == http.StatusOK {
				assert.Equal(t, "data", recorder.Body.String())
			}
		})
	}

	t.Run("legacy route keeps results and hides reseller channel metadata", func(t *testing.T) {
		fetch := func(taskID string) *httptest.ResponseRecorder {
			request := httptest.NewRequest(http.MethodGet, "/v1/video/generations/"+taskID, nil)
			request.Header.Set("Authorization", "Bearer sk-jimengfetch")
			recorder := httptest.NewRecorder()
			engine.ServeHTTP(recorder, request)
			return recorder
		}
		ordinary := fetch(task.TaskID)
		require.Equal(t, http.StatusOK, ordinary.Code, ordinary.Body.String())
		assert.Contains(t, ordinary.Body.String(), `"channel_id":17`)
		assert.Contains(t, ordinary.Body.String(), "jimeng-private-1")

		agent := model.User{Username: "jimeng-fetch-agent", AffCode: "fetch-agent", Role: common.RoleCommonUser, Status: common.UserStatusEnabled, ResellerKind: "agent"}
		require.NoError(t, database.Create(&agent).Error)
		require.NoError(t, database.Create(&model.ResellerAccount{UserID: agent.Id, Enabled: true}).Error)
		require.NoError(t, database.Model(&model.User{}).Where("id = ?", task.UserId).Update("reseller_kind", "agent_customer").Error)
		require.NoError(t, database.Create(&model.ResellerIdentity{UserID: task.UserId, Kind: "agent_customer", AgentUserID: agent.Id, Activation: "active"}).Error)

		failed := *task
		failed.ID, failed.TaskID, failed.Status = 0, "task_jimeng_failed", model.TaskStatusFailure
		failed.PrivateData.ResultURL = ""
		failed.FailReason = "private upstream failure on channel 17"
		require.NoError(t, database.Create(&failed).Error)
		legacy := *task
		legacy.ID, legacy.TaskID = 0, "task_jimeng_legacy"
		legacy.PrivateData.ResultURL = ""
		legacy.FailReason = "https://cdn.example/legacy.mp4"
		require.NoError(t, database.Create(&legacy).Error)
		stale := legacy
		stale.ID, stale.TaskID, stale.FailReason = 0, "task_jimeng_stale", failed.FailReason
		require.NoError(t, database.Create(&stale).Error)
		foreign := *task
		foreign.ID, foreign.TaskID, foreign.UserId = 0, "task_jimeng_foreign", agent.Id
		require.NoError(t, database.Create(&foreign).Error)

		for _, own := range []*model.Task{task, &failed, &legacy, &stale} {
			response := fetch(own.TaskID)
			require.Equal(t, http.StatusOK, response.Code, response.Body.String())
			var result struct {
				Code string
				Data map[string]any
			}
			require.NoError(t, common.Unmarshal(response.Body.Bytes(), &result))
			assert.Equal(t, "success", result.Code)
			assert.Equal(t, own.TaskID, result.Data["task_id"])
			assert.Equal(t, string(own.Status), result.Data["status"])
			for _, key := range []string{"channel_id", "platform", "group", "properties", "data"} {
				assert.NotContains(t, result.Data, key)
			}
			switch own.TaskID {
			case task.TaskID, legacy.TaskID:
				assert.Equal(t, own.GetResultURL(), result.Data["result_url"])
			case failed.TaskID:
				assert.Equal(t, "Task failed", result.Data["fail_reason"])
				assert.NotContains(t, result.Data, "result_url")
			case stale.TaskID:
				assert.NotContains(t, result.Data, "result_url")
				assert.NotContains(t, response.Body.String(), stale.FailReason)
			}
		}
		response := fetch(foreign.TaskID)
		assert.Equal(t, http.StatusBadRequest, response.Code, response.Body.String())
		assert.Contains(t, response.Body.String(), "task_not_exist")
	})
}

func TestGetOpenAIVideoRouteHandsNativeXAITaskToPluginQuery(t *testing.T) {
	setupRelayRouterTestDB(t)
	require.NoError(t, model.DB.AutoMigrate(&model.Channel{}, &model.Task{}))
	require.NoError(t, model.DB.Create(&model.User{Id: 92, Username: "xai-fetch-user", Status: common.UserStatusEnabled, Group: "default", Quota: 100}).Error)
	require.NoError(t, model.DB.Create(&model.Token{UserId: 92, Key: "xaifetch", Status: common.TokenStatusEnabled, ExpiredTime: -1, UnlimitedQuota: true}).Error)
	for taskID, requestPath := range map[string]string{"task_xai_native": "/v1/videos/generations", "task_xai_pinned": "/xai/v1/videos/generations", "task_xai_openai": "/v1/videos"} {
		task := &model.Task{
			CreatedAt:  1710000000,
			UpdatedAt:  1710000060,
			TaskID:     taskID,
			Platform:   constant.TaskPlatform("xai"),
			UserId:     92,
			Group:      "default",
			Status:     model.TaskStatusSuccess,
			Progress:   "100%",
			Properties: model.Properties{OriginModelName: "grok-imagine-video"},
			PrivateData: model.TaskPrivateData{
				UpstreamTaskID: "xai-private-1",
				Execution: &model.TaskExecutionSnapshot{
					RequestPath: requestPath,
					TaskPlugin:  &model.TaskPluginSnapshot{Key: "xai"},
				},
			},
		}
		task.SetData(map[string]any{
			"request_id": "xai-private-1",
			"status":     "done",
			"model":      "grok-imagine-video",
			"video":      map[string]any{"url": "https://cdn.example/xai.mp4", "duration": 8},
		})
		require.NoError(t, model.DB.Create(task).Error)
	}

	engine := gin.New()
	SetVideoRouter(engine)
	SetTaskPluginProtocolRouter(engine)
	source, err := plugins.Source("xai")
	require.NoError(t, err)
	registry := jsplugin.NewRegistry()
	_, err = registry.RegisterFactory(source, jsplugin.Options{Key: "xai"})
	require.NoError(t, err)
	require.NoError(t, registry.SetGenerationPreparer(newPluginGenerationBuilder(engine.Routes(), nil, productionPluginRouteHandlers).prepare))
	require.Empty(t, registry.RoutingErrors())
	previousRegistry := defaultPluginDispatcher.registry
	defaultPluginDispatcher.registry = registry
	t.Cleanup(func() { defaultPluginDispatcher.registry = previousRegistry })

	for _, testCase := range []struct {
		taskID     string
		wantStatus string
		wantObject any
	}{
		// Submitted on the xAI route: xAI's own query response.
		{taskID: "task_xai_native", wantStatus: "done"},
		// The same under /xai.
		{taskID: "task_xai_pinned", wantStatus: "done"},
		// Submitted through POST /v1/videos: the OpenAI video object.
		{taskID: "task_xai_openai", wantStatus: "completed", wantObject: "video"},
	} {
		t.Run(testCase.taskID, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodGet, "/v1/videos/"+testCase.taskID, nil)
			request.Header.Set("Authorization", "Bearer sk-xaifetch")
			recorder := httptest.NewRecorder()
			engine.ServeHTTP(recorder, request)

			require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
			var response map[string]any
			require.NoError(t, common.Unmarshal(recorder.Body.Bytes(), &response))
			assert.Equal(t, testCase.wantStatus, response["status"])
			assert.Equal(t, testCase.wantObject, response["object"])
			assert.NotContains(t, recorder.Body.String(), "xai-private-1")
		})
	}
}
