package router

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/pkg/jsplugin"
	"github.com/QuantumNous/new-api/plugins"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestSeedanceAssetAPIAndVideoReferences(t *testing.T) {
	setupRelayRouterTestDB(t)
	require.NoError(t, i18n.Init())
	require.NoError(t, model.DB.AutoMigrate(&model.Channel{}, &model.SeedanceChannelAssetGroup{}, &model.SeedanceAsset{}))
	users := map[string]int{}
	for _, key := range []string{"assetalice", "assetbob"} {
		u := model.User{Username: key, AffCode: key, Status: common.UserStatusEnabled, Group: "default", Quota: 100}
		require.NoError(t, model.DB.Create(&u).Error)
		require.NoError(t, model.DB.Create(&model.Token{UserId: u.Id, Key: key, Status: common.TokenStatusEnabled, ExpiredTime: -1, UnlimitedQuota: true}).Error)
		users[key] = u.Id
	}
	var groupCalls, createCalls, totalCalls atomic.Int32
	provider := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		totalCalls.Add(1)
		groupID := "group-private"
		switch r.Header.Get("Authorization") {
		case "Bearer second-secret":
			groupID = "group-second"
		case "Bearer vendor-secret", "Bearer rotated-vendor-secret":
		default:
			t.Errorf("unexpected material provider credential")
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		assert.Equal(t, http.MethodPost, r.Method)
		assert.Equal(t, "/v1/video", r.URL.Path)
		assert.Equal(t, "2024-01-01", r.URL.Query().Get("Version"))
		var input map[string]string
		if !assert.NoError(t, common.DecodeJson(r.Body, &input)) {
			return
		}
		assert.Equal(t, "default", input["ProjectName"])
		var result map[string]string
		switch action := r.URL.Query().Get("Action"); action {
		case "CreateAssetGroup":
			groupCalls.Add(1)
			assert.Equal(t, "AIGC", input["GroupType"])
			result = map[string]string{"Id": groupID}
		case "GetAssetGroup":
			if input["Id"] != groupID {
				w.WriteHeader(http.StatusForbidden)
				fmt.Fprint(w, `{"ResponseMetadata":{"RequestId":"group-denied","Error":{"Code":"AccessDenied"}},"Result":null}`)
				return
			}
			result = map[string]string{"Id": groupID, "ProjectName": "default", "GroupType": "AIGC"}
		case "CreateAsset":
			id := createCalls.Add(1)
			assert.Equal(t, groupID, input["GroupId"])
			assert.Equal(t, "Image", input["AssetType"])
			result = map[string]string{"Id": fmt.Sprintf("asset-private-%d", id)}
		case "GetAsset":
			result = map[string]string{"Id": input["Id"], "Name": "reference", "GroupId": groupID, "ProjectName": "default", "AssetType": "Image", "Status": "Active"}
		case "UpdateAsset", "DeleteAsset":
			if input["Name"] == "reject" {
				fmt.Fprint(w, `{"ResponseMetadata":{"Error":{"Code":"InvalidParameter","Message":"vendor-secret"}},"Result":null}`)
				return
			}
			result = map[string]string{"Id": input["Id"]}
		default:
			t.Errorf("unexpected upstream action %s", action)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		body, e := common.Marshal(map[string]any{"ResponseMetadata": map[string]string{"RequestId": "fixture"}, "Result": result})
		assert.NoError(t, e)
		_, _ = w.Write(body)
	}))
	defer provider.Close()
	ch := model.Channel{Group: "default", Type: constant.ChannelTypeDoubaoVideo, Key: "vendor-secret", Status: common.ChannelStatusEnabled, BaseURL: &provider.URL, Models: "studio-Seedance-3.0"}
	ch.SetSetting(dto.ChannelSettings{SeedanceAssetProtocol: "kopix"})
	require.NoError(t, ch.Insert())
	client, err := service.GetHttpClientWithProxySettings("", ch.GetSetting())
	require.NoError(t, err)
	original := client.Transport
	client.Transport = provider.Client().Transport
	t.Cleanup(func() { client.Transport = original })
	engine := gin.New()
	SetTaskRouter(engine)
	const assets = "/v1/seedance/assets"
	call := func(method, route, key, body string, want int) string {
		req := httptest.NewRequest(method, route, strings.NewReader(body))
		if key != "" {
			req.Header.Set("Authorization", "Bearer "+key)
		}
		req.Header.Set("Content-Type", "application/json")
		resp := httptest.NewRecorder()
		engine.ServeHTTP(resp, req)
		require.Equal(t, want, resp.Code, resp.Body.String())
		for _, secret := range []string{"vendor-secret", "second-secret", "asset-private-", "group-private", "group-second", "GroupId", "UpstreamID", "channel_id"} {
			assert.NotContains(t, resp.Body.String(), secret)
		}
		return resp.Body.String()
	}
	call("GET", assets, "", "", 401)
	call("POST", assets+"?Action=CreateAssetGroup", "assetalice", "{}", 400)
	call("POST", assets, "assetalice", `{"url":"data:image/png;base64,YQ==","GroupId":"foreign"}`, 400)
	call("GET", "/v1/seedance/asset-groups", "assetalice", "", 404)
	const upload = `{"url":"data:image/png;base64,YQ==","name":"reference"}`
	// The upstream create is non-idempotent. A transient ownership write
	// failure must retry only the local insert.
	failFirstWrite := true
	require.NoError(t, model.DB.Callback().Create().Before("gorm:create").Register("test:asset_insert", func(tx *gorm.DB) {
		if _, ok := tx.Statement.Dest.(*model.SeedanceAsset); ok && failFirstWrite {
			failFirstWrite = false
			tx.AddError(errors.New("temporary asset store failure"))
		}
	}))
	t.Cleanup(func() { _ = model.DB.Callback().Create().Remove("test:asset_insert") })
	var asset model.SeedanceAsset
	require.NoError(t, common.UnmarshalJsonStr(call("POST", assets, "assetalice", upload, 201), &asset))
	require.True(t, strings.HasPrefix(asset.PublicID, "ast_"))
	require.Equal(t, "Processing", asset.Status)
	call("POST", assets, "assetbob", upload, 201)
	assert.EqualValues(t, 1, groupCalls.Load())
	assert.False(t, failFirstWrite)
	assert.EqualValues(t, 2, createCalls.Load())
	own := assets + "/" + asset.PublicID
	before := totalCalls.Load()
	call("DELETE", own, "assetalice", `{"GroupId":"foreign"}`, 400)
	for _, method := range []string{"GET", "PATCH", "DELETE"} {
		body := ""
		if method == http.MethodPatch {
			body = `{"name":"other"}`
		}
		call(method, own, "assetbob", body, 404)
	}
	assert.Equal(t, before, totalCalls.Load())
	var list struct {
		Total int
		Items []model.SeedanceAsset
	}
	require.NoError(t, common.UnmarshalJsonStr(call("GET", assets+"?status=Processing", "assetalice", "", 200), &list))
	require.Equal(t, 1, list.Total)
	require.Len(t, list.Items, 1)
	require.Equal(t, asset.PublicID, list.Items[0].PublicID)
	const secondModel = "studio-Seedance-4.0"
	second := model.Channel{Group: "default", Type: ch.Type, Key: "second-secret", Status: ch.Status, BaseURL: ch.BaseURL, Models: ch.Models + "," + secondModel + ",chat-only", Setting: ch.Setting}
	require.NoError(t, second.Insert())
	private := model.Channel{Group: "private", Type: ch.Type, Key: "vendor-secret", Status: ch.Status, BaseURL: ch.BaseURL, Models: "private-Seedance", Setting: ch.Setting}
	require.NoError(t, private.Insert())
	limitedKey := "assetlimited"
	require.NoError(t, model.DB.Create(&model.Token{UserId: users["assetalice"], Key: limitedKey, Status: common.TokenStatusEnabled, ExpiredTime: -1, UnlimitedQuota: true, ModelLimitsEnabled: true, ModelLimits: secondModel}).Error)
	assert.Contains(t, call("POST", assets, "assetalice", upload, 400), "asset.model_required")
	withModel := `{"url":"data:image/png;base64,YQ==","model":`
	call("POST", assets, "assetalice", withModel+`"chat-only"}`, 503)
	call("POST", assets, "assetalice", withModel+`"private-Seedance"}`, 503)
	call("POST", assets, limitedKey, withModel+`"studio-Seedance-3.0"}`, 403)
	call("GET", own, limitedKey, "", 403)
	call("POST", assets, "assetbob", withModel+`"studio-Seedance-3.0","same_channel_as":"`+asset.PublicID+`"}`, 404)
	call("POST", assets, "assetalice", withModel+`"studio-Seedance-4.0","same_channel_as":"`+asset.PublicID+`"}`, 409)
	// A Processing asset is sufficient for upload placement. Video use waits for Active.
	var anchored, otherAsset model.SeedanceAsset
	require.NoError(t, common.UnmarshalJsonStr(call("POST", assets, "assetalice", withModel+`"studio-Seedance-3.0","same_channel_as":"`+asset.PublicID+`"}`, 201), &anchored))
	require.NoError(t, common.UnmarshalJsonStr(call("POST", assets, limitedKey, withModel+`"studio-Seedance-4.0"}`, 201), &otherAsset))
	saved, err := model.GetSeedanceAsset(t.Context(), users["assetalice"], anchored.PublicID)
	require.NoError(t, err)
	assert.Equal(t, ch.Id, saved.ChannelID)
	saved, err = model.GetSeedanceAsset(t.Context(), users["assetalice"], otherAsset.PublicID)
	require.NoError(t, err)
	assert.Equal(t, second.Id, saved.ChannelID)
	assert.EqualValues(t, 2, groupCalls.Load())
	assert.Contains(t, call("GET", assets+"/"+otherAsset.PublicID, limitedKey, "", 200), `"Active"`)
	ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
	ctx.Request = httptest.NewRequest("POST", "/", nil)
	ctx.Set("id", users["assetalice"])
	reference := json.RawMessage(`{"model":"studio-Seedance-3.0","content":[{"type":"text","text":"asset://leave-this-in-the-prompt"},{"type":"image_url","image_url":{"url":"asset://` + asset.PublicID + `"}}],"seed":9007199254740993}`)
	_, err = service.SeedanceRequestAssetChannel(ctx, reference)
	require.ErrorIs(t, err, service.ErrSeedanceAssetInactive)
	assert.Contains(t, call("GET", own, "assetalice", "", 200), `"Active"`)
	channelID, err := service.SeedanceRequestAssetChannel(ctx, reference)
	require.NoError(t, err)
	assert.Equal(t, ch.Id, channelID)
	mixed := json.RawMessage(`{"content":[{"image_url":{"url":"asset://` + asset.PublicID + `"}},{"image_url":{"url":"asset://` + otherAsset.PublicID + `"}}]}`)
	_, err = service.SeedanceRequestAssetChannel(ctx, mixed)
	require.ErrorIs(t, err, service.ErrSeedanceAssetChannel)
	_, err = service.ResolveSeedanceAssetReferences(ctx, reference, ch.Id+1)
	require.ErrorIs(t, err, service.ErrSeedanceAssetChannel)
	resolved, err := service.ResolveSeedanceAssetReferences(ctx, reference, ch.Id)
	require.NoError(t, err)
	assert.Equal(t, strings.Replace(string(reference), asset.PublicID, "asset-private-1", 1), string(resolved.(json.RawMessage)))
	ctx.Set("id", users["assetbob"])
	_, err = service.SeedanceRequestAssetChannel(ctx, reference)
	require.Equal(t, 404, service.SeedanceAssetErrorStatus(err))
	_, err = service.SeedanceRequestAssetChannel(ctx, resolved)
	require.Equal(t, 404, service.SeedanceAssetErrorStatus(err))
	call("PATCH", own, "assetalice", `{"name":"reject"}`, 502)
	assert.Contains(t, call("PATCH", own, "assetalice", `{"name":"new-name"}`, 200), "new-name")
	assert.Empty(t, call("DELETE", own, "assetalice", "", 204))
	call("GET", own, "assetalice", "", 404)

	// Two channels sharing one Kopix account receive the same physical group.
	// The second claim must fail before any remote asset upload.
	duplicate := model.Channel{Group: "default", Type: ch.Type, Key: ch.Key, Status: ch.Status, BaseURL: ch.BaseURL, Models: "studio-Seedance-5.0"}
	duplicate.SetSetting(ch.GetSetting())
	require.NoError(t, duplicate.Insert())
	before = createCalls.Load()
	call("POST", assets, "assetalice", withModel+`"studio-Seedance-5.0"}`, 409)
	assert.Equal(t, before, createCalls.Load())
	status, err := service.InspectSeedanceAssetChannel(t.Context(), duplicate.Id)
	require.NoError(t, err)
	assert.Equal(t, "conflict", status.State)

	// The same account can rotate credentials. A different account cannot
	// silently take over the binding, even when the channel ID does not change.
	require.NoError(t, model.DB.Model(&ch).Update("key", "rotated-vendor-secret").Error)
	anchoredPath := assets + "/" + anchored.PublicID
	call("GET", anchoredPath, "assetalice", "", 200)
	require.NoError(t, model.DB.Model(&ch).Update("key", "second-secret").Error)
	call("GET", anchoredPath, "assetalice", "", 502)
	status, err = service.InspectSeedanceAssetChannel(t.Context(), ch.Id)
	require.NoError(t, err)
	assert.Equal(t, "error", status.State)
	assert.Equal(t, "group-denied", status.LastRequestID)
}

func TestListModelsSupportsOpenAIAndGeminiAuthentication(t *testing.T) {
	setupRelayRouterTestDB(t)

	user := model.User{
		Username: "models-user",
		Status:   common.UserStatusEnabled,
		Group:    "default",
		Quota:    100,
	}
	require.NoError(t, model.DB.Create(&user).Error)
	require.NoError(t, model.DB.Create(&model.Token{
		UserId:         user.Id,
		Key:            "modelstestkey",
		Status:         common.TokenStatusEnabled,
		ExpiredTime:    -1,
		UnlimitedQuota: true,
	}).Error)

	engine := gin.New()
	SetRelayRouter(engine)

	tests := []struct {
		name           string
		path           string
		headerName     string
		expectedObject string
		expectedField  string
	}{
		{
			name:           "OpenAI bearer token",
			path:           "/v1/models",
			headerName:     "Authorization",
			expectedObject: "list",
			expectedField:  "data",
		},
		{
			name:          "Gemini API key header",
			path:          "/v1/models",
			headerName:    "x-goog-api-key",
			expectedField: "models",
		},
		{
			name:          "Gemini API key query",
			path:          "/v1/models?key=modelstestkey",
			expectedField: "models",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			request := httptest.NewRequest(http.MethodGet, test.path, nil)
			if test.headerName != "" {
				value := "modelstestkey"
				if test.headerName == "Authorization" {
					value = "Bearer " + value
				}
				request.Header.Set(test.headerName, value)
			}

			engine.ServeHTTP(recorder, request)

			require.Equal(t, http.StatusOK, recorder.Code)
			var payload map[string]any
			require.NoError(t, common.Unmarshal(recorder.Body.Bytes(), &payload))
			assert.Contains(t, payload, test.expectedField)
			assert.NotContains(t, payload, "error")
			if test.expectedObject != "" {
				assert.Equal(t, test.expectedObject, payload["object"])
			}
		})
	}
}

func TestGeminiRelayHandsLongRunningPredictionToPluginRoute(t *testing.T) {
	setupRelayRouterTestDB(t)
	require.NoError(t, i18n.Init())
	user := model.User{Username: "veo-user", Status: common.UserStatusEnabled, Group: "default", Quota: 100}
	require.NoError(t, model.DB.Create(&user).Error)
	require.NoError(t, model.DB.Create(&model.Token{UserId: user.Id, Key: "veotestkey", Status: common.TokenStatusEnabled, ExpiredTime: -1, UnlimitedQuota: true}).Error)

	engine := gin.New()
	SetRelayRouter(engine)
	source, err := plugins.Source("google")
	require.NoError(t, err)
	registry := jsplugin.NewRegistry()
	_, err = registry.RegisterFactory(source, jsplugin.Options{Key: "google"})
	require.NoError(t, err)
	// The plugin route authenticates as in production, then names itself.
	handlers := func(generation *jsplugin.RoutingGeneration, group jsplugin.RouteGroup) []gin.HandlerFunc {
		production := productionPluginRouteHandlers(generation, group)
		return []gin.HandlerFunc{production[0], production[1], production[2], func(c *gin.Context) {
			c.String(http.StatusOK, "plugin %s for user %d", group.Bindings[0].Plugin.Meta.Key, c.GetInt("id"))
		}}
	}
	require.NoError(t, registry.SetGenerationPreparer(newPluginGenerationBuilder(engine.Routes(), nil, handlers).prepare))
	require.Empty(t, registry.RoutingErrors())
	previousRegistry := defaultPluginDispatcher.registry
	defaultPluginDispatcher.registry = registry
	t.Cleanup(func() { defaultPluginDispatcher.registry = previousRegistry })
	engine.NoRoute(defaultPluginDispatcher.dispatch)

	for _, testCase := range []struct {
		method   string
		path     string
		toPlugin bool
	}{
		{method: http.MethodPost, path: "/v1beta/models/veo-3.1-generate-preview:predictLongRunning", toPlugin: true},
		{method: http.MethodGet, path: "/v1beta/models/veo-3.1-generate-preview/operations/task_sample", toPlugin: true},
		{method: http.MethodPost, path: "/v1beta/models/gemini-2.5-flash:generateContent"},
	} {
		t.Run(testCase.path, func(t *testing.T) {
			request := httptest.NewRequest(testCase.method, testCase.path, strings.NewReader(`{}`))
			request.Header.Set("x-goog-api-key", "veotestkey")
			recorder := httptest.NewRecorder()
			engine.ServeHTTP(recorder, request)

			if testCase.toPlugin {
				assert.Equal(t, fmt.Sprintf("plugin google for user %d", user.Id), recorder.Body.String())
				return
			}
			// The relay looks for a Gemini channel serving the model; there is none.
			assert.Equal(t, http.StatusNotFound, recorder.Code)
			assert.Contains(t, recorder.Body.String(), `"code":"model_not_found"`)
		})
	}
}

func setupRelayRouterTestDB(t *testing.T) {
	t.Helper()

	gin.SetMode(gin.TestMode)
	originalIsMasterNode := common.IsMasterNode
	originalRedisEnabled := common.RedisEnabled
	originalSQLitePath := common.SQLitePath
	originalMainDatabaseType := common.MainDatabaseType()
	originalLogDatabaseType := common.LogDatabaseType()
	originalSQLDSN, hadSQLDSN := os.LookupEnv("SQL_DSN")

	common.IsMasterNode = false
	common.RedisEnabled = false
	// Match the gateway's default SQLite behavior for concurrent relay writes.
	common.SQLitePath = filepath.Join(t.TempDir(), "relay.db") + "?_pragma=busy_timeout(30000)&_pragma=journal_mode(WAL)&_txlock=immediate"
	common.SetDatabaseTypes(common.DatabaseTypeSQLite, common.DatabaseTypeSQLite)
	require.NoError(t, os.Setenv("SQL_DSN", "local"))
	require.NoError(t, model.InitDB())
	model.LOG_DB = model.DB
	require.NoError(t, model.DB.AutoMigrate(&model.User{}, &model.Token{}, &model.Ability{},
		&model.ResellerConfigHead{}, &model.ResellerModelConfig{}, &model.RealtimePricingState{}))

	t.Cleanup(func() {
		if sqlDB, err := model.DB.DB(); err == nil {
			_ = sqlDB.Close()
		}
		common.IsMasterNode = originalIsMasterNode
		common.RedisEnabled = originalRedisEnabled
		common.SQLitePath = originalSQLitePath
		common.SetDatabaseTypes(originalMainDatabaseType, originalLogDatabaseType)
		if hadSQLDSN {
			require.NoError(t, os.Setenv("SQL_DSN", originalSQLDSN))
		} else {
			require.NoError(t, os.Unsetenv("SQL_DSN"))
		}
	})
}
