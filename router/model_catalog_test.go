package router

import (
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relay/helper"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/config"
	"github.com/QuantumNous/new-api/setting/model_visibility"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/mysql"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func TestModelCatalogVisibility(t *testing.T) {
	dialect, dsn := os.Getenv("CATALOG_TEST_DIALECT"), os.Getenv("CATALOG_TEST_DSN")
	var driver gorm.Dialector
	switch dialect {
	case "", "sqlite":
		driver = sqlite.Open(filepath.Join(t.TempDir(), "catalog.db"))
	case "mysql":
		require.NotEmpty(t, dsn)
		driver = mysql.Open(dsn)
	case "postgres":
		require.NotEmpty(t, dsn)
		driver = postgres.Open(dsn)
	default:
		t.Fatalf("unsupported catalog test database %q", dialect)
	}

	db, err := gorm.Open(driver, &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	require.NoError(t, err)
	conn, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, conn.Close()) })
	if driver.Name() == "sqlite" {
		conn.SetMaxOpenConns(1)
	}
	var version string
	versionQuery := "SELECT version()"
	if driver.Name() == "sqlite" {
		versionQuery = "SELECT sqlite_version()"
	}
	require.NoError(t, db.Raw(versionQuery).Scan(&version).Error)
	t.Logf("catalog database=%s version=%s", driver.Name(), version)
	require.NoError(t, db.AutoMigrate(
		&model.Option{}, &model.SystemTask{}, &model.User{}, &model.UserSession{}, &model.UserAccessToken{}, &model.AuditLog{},
		&model.UserSecurityState{}, &model.TwoFA{}, &model.ResellerIdentity{}, &model.ResellerAccount{},
		&model.ResellerConfigHead{}, &model.ResellerModelConfig{}, &model.RealtimePricingState{}, &model.RealtimePricingHead{},
		&model.RealtimePricingRule{}, &model.RealtimePricingHistory{}, &model.Organization{}, &model.OrganizationMember{},
		&model.Channel{}, &model.Ability{}, &model.Model{}, &model.Vendor{}, &model.QuotaData{},
	))

	previousDB, previousLogDB := model.DB, model.LOG_DB
	previousMain, previousLog := common.MainDatabaseType(), common.LogDatabaseType()
	previousSecret, previousRedis := common.SessionSecret, common.RedisEnabled
	previousOptions := common.OptionMap
	previousConfig := config.GlobalConfig.ExportAllConfigs()
	visibilityDefaults := map[string]string{
		model_visibility.DomesticOnlyOption:        "true",
		model_visibility.DiscountedOnlyOption:      "true",
		model_visibility.DomesticVendorNamesOption: "[]",
		model_visibility.VendorRegionsOption:       "{}",
	}
	previousVisibility := make(map[string]string)
	for key := range visibilityDefaults {
		previousVisibility[key] = previousConfig[key]
	}
	model.DB, model.LOG_DB = db, db
	common.SetDatabaseTypes(common.DatabaseType(driver.Name()), common.DatabaseType(driver.Name()))
	common.SessionSecret, common.RedisEnabled = "model-catalog-isolated-test-secret", false
	common.OptionMap = make(map[string]string)
	t.Setenv("SECURITY_COMPLETION_ENFORCED", "false")
	require.NoError(t, config.GlobalConfig.LoadFromDB(visibilityDefaults))
	model.InvalidatePricingCache()
	t.Cleanup(func() {
		model.DB, model.LOG_DB = previousDB, previousLogDB
		common.SetDatabaseTypes(previousMain, previousLog)
		common.SessionSecret, common.RedisEnabled = previousSecret, previousRedis
		common.OptionMap = previousOptions
		require.NoError(t, config.GlobalConfig.LoadFromDB(previousVisibility))
		model.InvalidatePricingCache()
	})
	model.InitOptionMap()

	createUser := func(name string, role int, kind string) (model.User, string) {
		t.Helper()
		user := model.User{
			Username: name, AffCode: name, Password: "catalog-test-password", Group: "default",
			Email: name + "@example.test", Role: role, Status: common.UserStatusEnabled,
			AuthVersion: 1, ResellerKind: kind,
		}
		require.NoError(t, db.Create(&user).Error)
		session := model.UserSession{
			SID: "catalog-" + name, UserID: user.Id, Version: 1, UserAuthVersion: 1, Status: model.UserSessionStatusActive,
			RefreshHash: "catalog-refresh-" + name, ExpiresAt: time.Now().Add(time.Hour).Unix(),
		}
		require.NoError(t, model.CreateUserSession(&session))
		token, _, err := service.IssueAccessToken(service.AuthIdentity{
			UserID: user.Id, SessionID: session.SID, UserAuthVersion: 1, SessionVersion: 1,
		})
		require.NoError(t, err)
		return user, token
	}

	root, rootToken := createUser("root", common.RoleRootUser, "")
	admin, adminToken := createUser("admin", common.RoleAdminUser, "")
	customer, customerToken := createUser("customer", common.RoleCommonUser, "")
	_, noDiscountToken := createUser("no-discount", common.RoleCommonUser, "")
	agent, agentToken := createUser("agent", common.RoleCommonUser, "agent")
	managed, managedToken := createUser("managed", common.RoleCommonUser, "agent_customer")
	require.NoError(t, db.Create(&[]model.UserSecurityState{
		{UserID: agent.Id, VerifiedEmail: agent.Email},
		{UserID: managed.Id, VerifiedEmail: managed.Email},
	}).Error)
	require.NoError(t, db.Create(&model.TwoFA{UserId: agent.Id, Secret: "catalog-fixture", IsEnabled: true}).Error)
	require.NoError(t, db.Create(&[]model.ResellerIdentity{
		{UserID: agent.Id, Kind: "agent", Activation: "active"},
		{UserID: managed.Id, Kind: "agent_customer", AgentUserID: agent.Id, Activation: "active"},
	}).Error)
	require.NoError(t, db.Create(&model.ResellerAccount{UserID: agent.Id, Enabled: true}).Error)

	const (
		domestic = "deepseek-catalog-fixture"
		foreign  = "gpt-catalog-fixture"
		unknown  = "unclassified-catalog-fixture"
	)
	channel := model.Channel{Name: "Catalog test", Group: "default", Models: strings.Join([]string{domestic, foreign, unknown}, ","), Type: constant.ChannelTypeOpenAI, Status: common.ChannelStatusEnabled}
	disabledChannel := model.Channel{Name: "Paused catalog test", Group: "default", Models: unknown, Type: constant.ChannelTypeOpenAI, Status: common.ChannelStatusManuallyDisabled}
	require.NoError(t, db.Create(&channel).Error)
	require.NoError(t, db.Create(&disabledChannel).Error)
	customVendor := model.Vendor{Name: "Custom catalog vendor", Status: 1}
	require.NoError(t, db.Create(&customVendor).Error)
	require.NoError(t, db.Create(&model.Model{ModelName: unknown, VendorID: customVendor.Id}).Error)
	const internalModel = "internal-catalog-fixture"
	require.NoError(t, db.Create(&model.Model{ModelName: internalModel, VendorID: customVendor.Id}).Error)
	require.NoError(t, db.Create(&model.Ability{Group: "catalog-internal", Model: internalModel, ChannelId: channel.Id, Enabled: true}).Error)

	require.NoError(t, db.Create(&[]model.Ability{
		{Group: "default", Model: domestic, ChannelId: channel.Id, Enabled: true},
		{Group: "default", Model: foreign, ChannelId: channel.Id, Enabled: true},
		{Group: "default", Model: unknown, ChannelId: channel.Id, Enabled: true},
		{Group: "default", Model: unknown, ChannelId: disabledChannel.Id, Enabled: true},
	}).Error)
	var authorization []model.ResellerModelConfig
	for _, name := range []string{domestic, foreign} {
		key := fmt.Sprintf("%x", sha256.Sum256([]byte(name)))
		authorization = append(authorization,
			model.ResellerModelConfig{UserID: agent.Id, Model: name, ModelKey: key, ChannelID: channel.Id, Authorized: true, Ratio: model.ResellerRatioScale},
			model.ResellerModelConfig{UserID: managed.Id, Model: name, ModelKey: key, ChannelID: channel.Id, Authorized: true, Ratio: model.ResellerRatioScale},
		)
	}
	require.NoError(t, db.Create(&authorization).Error)
	require.NoError(t, db.Create(&model.RealtimePricingState{ID: 1, Phase: "active"}).Error)
	org := model.Organization{Name: "Catalog organization", Status: model.OrganizationStatusEnabled}
	require.NoError(t, db.Create(&org).Error)
	require.NoError(t, db.Create(&model.OrganizationMember{OrganizationId: org.Id, UserId: customer.Id}).Error)

	savePrices := func(operator int, subject string, id int, items ...model.RealtimePricingItem) {
		t.Helper()
		_, err := model.SaveRealtimePricing(operator, subject, id, model.RealtimePricingInput{Items: items})
		require.NoError(t, err)
	}
	savePrices(root.Id, "organization", org.Id,
		model.RealtimePricingItem{Model: foreign, Ratio: "0.8", ChannelIDs: []int{channel.Id}},
		model.RealtimePricingItem{Model: domestic, Ratio: "0.8", ChannelIDs: []int{channel.Id}},
	)
	savePrices(root.Id, "user", customer.Id,
		model.RealtimePricingItem{Model: domestic, Ratio: "1", ChannelIDs: []int{channel.Id}},
		model.RealtimePricingItem{Model: unknown, Ratio: "0.7", ChannelIDs: []int{disabledChannel.Id}},
	)
	savePrices(agent.Id, "user", managed.Id, model.RealtimePricingItem{Model: foreign, Ratio: "0.9", ChannelIDs: []int{channel.Id}})

	suffix, err := common.GenerateRandomCharsKey(43)
	require.NoError(t, err)
	personalToken := model.AccessTokenPrefix + suffix
	pat := model.UserAccessToken{Name: "Catalog", TokenHash: model.AccessTokenFingerprint(personalToken), TokenHint: model.AccessTokenHint(personalToken)}
	require.NoError(t, pat.SetScopes([]string{"profile:read"}))
	require.NoError(t, model.CreateUserAccessToken(customer.Id, &pat, service.AccessTokenMaxPerUser))

	gin.SetMode(gin.TestMode)
	engine := gin.New()
	SetApiRouter(engine)
	call := func(t *testing.T, method, path, token string, body []byte) *httptest.ResponseRecorder {
		t.Helper()
		request := httptest.NewRequest(method, path, strings.NewReader(string(body)))
		if token != "" {
			request.Header.Set("Authorization", "Bearer "+token)
		}
		if body != nil {
			request.Header.Set("Content-Type", "application/json")
		}
		recorder := httptest.NewRecorder()
		engine.ServeHTTP(recorder, request)
		return recorder
	}
	writeOption := func(t *testing.T, token, key string, value any) *httptest.ResponseRecorder {
		t.Helper()
		body, err := common.Marshal(map[string]any{"key": key, "value": value})
		require.NoError(t, err)
		return call(t, http.MethodPut, "/api/option/", token, body)
	}
	saveOption := func(t *testing.T, key string, value any) {
		t.Helper()
		response := writeOption(t, rootToken, key, value)
		require.Equal(t, http.StatusOK, response.Code, response.Body.String())
		require.Contains(t, response.Body.String(), `"success":true`)
	}

	previousModelSquare := *operation_setting.GetModelSquareSetting()
	t.Cleanup(func() { *operation_setting.GetModelSquareSetting() = previousModelSquare })
	saveOption(t, "model_square_setting.sort_mode", operation_setting.ModelSquareSortManual)
	saveOption(t, "model_square_setting.sort_models", fmt.Sprintf(`[%q,%q,%q,%q]`, internalModel, foreign, domestic, unknown))

	const catalog = "/api/pricing/catalog"
	const original = "/api/pricing"
	assertCatalog := func(t *testing.T, token, wantMode string, wantNames ...string) {
		t.Helper()
		result := call(t, http.MethodGet, catalog, token, nil)
		require.Equal(t, http.StatusOK, result.Code, result.Body.String())
		var response struct {
			Success bool
			Data    []model.Pricing
			Vendors []model.PricingVendor
			Mode    string                   `json:"visibility_filter"`
			Order   service.ModelSquareOrder `json:"model_order"`
		}
		require.NoError(t, common.Unmarshal(result.Body.Bytes(), &response))
		require.True(t, response.Success, result.Body.String())
		names := make([]string, 0, len(response.Data))
		for _, item := range response.Data {
			names = append(names, item.ModelName)
		}
		assert.ElementsMatch(t, wantNames, names)
		wantOrder := make([]string, 0, len(wantNames))
		for _, name := range []string{foreign, domestic, unknown} {
			if slices.Contains(wantNames, name) {
				wantOrder = append(wantOrder, name)
			}
		}
		assert.Equal(t, wantOrder, response.Order.Recommended)
		assert.Equal(t, wantMode, response.Mode)
		assert.Equal(t, "private, no-store", result.Header().Get("Cache-Control"))
		if wantMode != "" {
			for _, vendor := range response.Vendors {
				assert.True(t, slices.ContainsFunc(response.Data, func(item model.Pricing) bool {
					return item.VendorID == vendor.ID
				}), "unexpected vendor %s", vendor.Name)
			}
		}
	}

	t.Run("default switches, valid and invalid option writes and vendor IDs", func(t *testing.T) {
		assertCatalog(t, "", "domestic", domestic)
		assertCatalog(t, customerToken, "discounted", foreign)
		assertCatalog(t, noDiscountToken, "discounted")
		denied := writeOption(t, adminToken, model_visibility.DomesticOnlyOption, false)
		assert.Equal(t, http.StatusForbidden, denied.Code)
		invalid := writeOption(t, rootToken, model_visibility.DomesticVendorNamesOption, `[false]`)
		assert.Contains(t, invalid.Body.String(), `"success":false`)
		assertCatalog(t, "", "domestic", domestic)
		saveOption(t, model_visibility.DomesticVendorNamesOption, `[" DeepSeek ","deepseek"," "]`)
		var option model.Option
		require.NoError(t, db.First(&option, &model.Option{Key: model_visibility.DomesticVendorNamesOption}).Error)
		assert.Equal(t, `["DeepSeek"]`, option.Value)
		assertCatalog(t, "", "domestic", domestic)
		require.NoError(t, db.Create(&model.Vendor{Name: "DeepSeek", Status: 1}).Error)
		model.InvalidatePricingCache()
		assertCatalog(t, "", "domestic", domestic)
	})

	t.Run("admins preview and override vendor regions while preserving legacy classifications", func(t *testing.T) {
		const endpoint = "/api/vendors/catalog-regions"
		require.NoError(t, db.Create(&[]model.Vendor{{Name: "Kimi"}, {Name: "aliyun-bailian"}}).Error)
		model.InvalidatePricingCache()
		saveOption(t, model_visibility.DomesticVendorNamesOption, `[" Custom catalog vendor "]`)
		t.Cleanup(func() { saveOption(t, model_visibility.DomesticVendorNamesOption, "[]") })
		assertCatalog(t, "", "domestic", domestic, unknown)
		list := call(t, http.MethodGet, endpoint, adminToken, nil)
		require.Equal(t, http.StatusOK, list.Code, list.Body.String())
		assert.Equal(t, "private, no-store", list.Header().Get("Cache-Control"))
		var response struct {
			Success bool
			Data    []struct {
				Name string
				model_visibility.VendorClassification
				Models []string
			}
		}
		require.NoError(t, common.Unmarshal(list.Body.Bytes(), &response))
		require.True(t, response.Success)
		for _, row := range response.Data {
			switch row.Name {
			case "OpenAI":
				assert.Equal(t, model_visibility.RegionOverseas, row.Region)
				assert.Equal(t, "built_in", row.Source)
				assert.Equal(t, []string{foreign}, row.Models)
			case "Kimi", "aliyun-bailian":
				assert.Equal(t, model_visibility.RegionDomestic, row.Region)
				assert.Equal(t, "built_in", row.Source)
				assert.Empty(t, row.Models)
			case customVendor.Name:
				assert.Equal(t, model_visibility.RegionDomestic, row.Region)
				assert.Equal(t, "legacy", row.Source)
				assert.Equal(t, []string{unknown}, row.Models)
			}
		}
		assert.Len(t, response.Data, 5)

		changeCustom := []byte(`{"name":" CUSTOM CATALOG VENDOR ","region":"unclassified"}`)
		changeOverseas := []byte(`{"name":"OpenAI","region":"domestic"}`)
		for _, credentials := range []struct {
			token  string
			status int
		}{
			{"", http.StatusUnauthorized},
			{customerToken, http.StatusForbidden},
			{agentToken, http.StatusForbidden},
			{personalToken, http.StatusForbidden},
		} {
			assert.Equal(t, credentials.status, call(t, http.MethodGet, endpoint, credentials.token, nil).Code)
			assert.Equal(t, credentials.status, call(t, http.MethodPut, endpoint, credentials.token, changeCustom).Code)
		}
		suffix, err := common.GenerateRandomCharsKey(43)
		require.NoError(t, err)
		readOnlyToken := model.AccessTokenPrefix + suffix
		readOnly := model.UserAccessToken{Name: "Vendor regions", TokenHash: model.AccessTokenFingerprint(readOnlyToken), TokenHint: model.AccessTokenHint(readOnlyToken)}
		require.NoError(t, readOnly.SetScopes([]string{"model:read"}))
		require.NoError(t, model.CreateUserAccessToken(admin.Id, &readOnly, service.AccessTokenMaxPerUser))
		assert.Equal(t, http.StatusOK, call(t, http.MethodGet, endpoint, readOnlyToken, nil).Code)
		assert.Equal(t, http.StatusForbidden, call(t, http.MethodPut, endpoint, readOnlyToken, changeCustom).Code)
		for _, invalid := range [][]byte{
			[]byte(`{"name":"OpenAI","region":"invalid"}`),
			[]byte(`{"name":"missing vendor","region":"domestic"}`),
		} {
			assert.Contains(t, call(t, http.MethodPut, endpoint, adminToken, invalid).Body.String(), `"success":false`)
		}
		assert.Contains(t, writeOption(t, rootToken, model_visibility.VendorRegionsOption, `{"openai":"domestic"}`).Body.String(), `"success":false`)

		saves := make(chan *httptest.ResponseRecorder, 2)
		go func() { saves <- call(t, http.MethodPut, endpoint, adminToken, changeCustom) }()
		go func() { saves <- call(t, http.MethodPut, endpoint, adminToken, changeOverseas) }()
		for range 2 {
			assert.Contains(t, (<-saves).Body.String(), `"success":true`)
		}
		require.NoError(t, config.GlobalConfig.LoadFromDB(visibilityDefaults))
		model.InitOptionMap()
		assertCatalog(t, "", "domestic", domestic, foreign)
		assertCatalog(t, customerToken, "discounted", foreign)
		list = call(t, http.MethodGet, endpoint, adminToken, nil)
		assert.Contains(t, list.Body.String(), `"automatic_region":"overseas","source":"override"`)
		for _, name := range []string{"OpenAI", customVendor.Name} {
			body, err := common.Marshal(map[string]string{"name": name, "region": "auto"})
			require.NoError(t, err)
			assert.Contains(t, call(t, http.MethodPut, endpoint, adminToken, body).Body.String(), `"success":true`)
		}
		assertCatalog(t, "", "domestic", domestic, unknown)
	})

	t.Run("four independent combinations and existing authorized directories", func(t *testing.T) {
		saveOption(t, model_visibility.DomesticVendorNamesOption, `["DeepSeek"]`)
		for _, visitorOnly := range []bool{true, false} {
			for _, customerOnly := range []bool{true, false} {
				saveOption(t, model_visibility.DomesticOnlyOption, visitorOnly)
				saveOption(t, model_visibility.DiscountedOnlyOption, customerOnly)
				if visitorOnly {
					assertCatalog(t, "", "domestic", domestic)
				} else {
					assertCatalog(t, "", "", domestic, foreign, unknown)
				}
				if customerOnly {
					assertCatalog(t, customerToken, "discounted", foreign)
					assertCatalog(t, managedToken, "discounted", foreign)
				} else {
					assertCatalog(t, customerToken, "", domestic, foreign, unknown)
					assertCatalog(t, managedToken, "", domestic, foreign)
					for _, token := range []string{customerToken, managedToken} {
						assert.JSONEq(t,
							call(t, http.MethodGet, original, token, nil).Body.String(),
							call(t, http.MethodGet, catalog, token, nil).Body.String())
					}
				}
				for _, token := range []string{adminToken, rootToken, agentToken} {
					assertCatalog(t, token, "", domestic, foreign, unknown)
				}
			}
		}
		assert.Equal(t, http.StatusForbidden, call(t, http.MethodGet, original, agentToken, nil).Code)
	})

	t.Run("legacy discount applies only on an eligible channel", func(t *testing.T) {
		saveOption(t, model_visibility.DiscountedOnlyOption, true)
		require.NoError(t, db.Model(&model.RealtimePricingState{}).Where("id = ?", 1).Update("phase", "legacy").Error)
		require.NoError(t, db.Create(&model.ResellerModelConfig{
			UserID: customer.Id, Model: domestic, ModelKey: fmt.Sprintf("%x", sha256.Sum256([]byte(domestic))),
			ChannelID: channel.Id, Authorized: true, Ratio: 800_000,
		}).Error)
		assertCatalog(t, customerToken, "discounted", domestic)
		require.NoError(t, db.Model(&model.RealtimePricingState{}).Where("id = ?", 1).Update("phase", "active").Error)
		saveOption(t, model_visibility.DiscountedOnlyOption, false)
	})

	t.Run("persisted false reloads and access rules use verified credentials", func(t *testing.T) {
		saveOption(t, model_visibility.DomesticOnlyOption, false)
		saveOption(t, model_visibility.DiscountedOnlyOption, false)
		require.NoError(t, config.GlobalConfig.LoadFromDB(visibilityDefaults))
		model.InitOptionMap()
		assertCatalog(t, "", "", domestic, foreign, unknown)
		assertCatalog(t, customerToken, "", domestic, foreign, unknown)

		saveOption(t, model_visibility.DiscountedOnlyOption, true)
		assertCatalog(t, personalToken, "discounted", foreign)
		saveOption(t, "HeaderNavModules", `{"pricing":{"enabled":true,"requireAuth":true}}`)
		unauthenticated := call(t, http.MethodGet, catalog, "", nil)
		assert.Equal(t, http.StatusUnauthorized, unauthenticated.Code)
		assert.Equal(t, "private, no-store", unauthenticated.Header().Get("Cache-Control"))
		assert.Equal(t, http.StatusUnauthorized, call(t, http.MethodGet, catalog, "invalid-credential", nil).Code)
		assertCatalog(t, customerToken, "discounted", foreign)
		assertCatalog(t, personalToken, "discounted", foreign)

		saveOption(t, "HeaderNavModules", `{"pricing":{"enabled":false}}`)
		disabled := call(t, http.MethodGet, catalog, "", nil)
		assert.Equal(t, http.StatusForbidden, disabled.Code)
		assert.Equal(t, "private, no-store", disabled.Header().Get("Cache-Control"))
		assert.Equal(t, http.StatusForbidden, call(t, http.MethodGet, catalog, agentToken, nil).Code)
		assertCatalog(t, rootToken, "", domestic, foreign, unknown)

		saveOption(t, "HeaderNavModules", `{"pricing":true}`)
		assertCatalog(t, agentToken, "", domestic, foreign, unknown)
		for _, path := range []string{"/api/perf-metrics/summary", "/api/perf-metrics"} {
			assert.Equal(t, http.StatusForbidden, call(t, http.MethodGet, path, agentToken, nil).Code)
		}
		require.NoError(t, db.Model(&model.ResellerAccount{}).Where("user_id = ?", agent.Id).Update("enabled", false).Error)
		assert.Equal(t, http.StatusForbidden, call(t, http.MethodGet, catalog, agentToken, nil).Code)
	})

	t.Run("a customer markup does not qualify even with an organization discount", func(t *testing.T) {
		saveOption(t, model_visibility.DiscountedOnlyOption, true)
		rule := &model.RealtimePricingRule{Subject: "user", SubjectID: customer.Id, Model: domestic}
		update := db.Model(&model.RealtimePricingRule{}).Where(rule).Update("ratio", 1_200_000)
		require.NoError(t, update.Error)
		require.EqualValues(t, 1, update.RowsAffected)
		t.Cleanup(func() {
			require.NoError(t, db.Model(&model.RealtimePricingRule{}).Where(rule).Update("ratio", model.ResellerRatioScale).Error)
		})
		assertCatalog(t, customerToken, "discounted", foreign)
	})

	t.Run("overlapping saves and reload keep the committed switch value", func(t *testing.T) {
		saveOption(t, model_visibility.DomesticOnlyOption, false)
		saveOption(t, model_visibility.DomesticVendorNamesOption, `["DeepSeek"]`)
		committed, publish := make(chan struct{}), make(chan struct{})
		var intercepted atomic.Bool
		const callback = "catalog_test_pause_sync_insert"
		// The sync insert runs after the option transaction commits, outside that transaction.
		require.NoError(t, db.Callback().Create().Before("gorm:begin_transaction").Register(callback, func(tx *gorm.DB) {
			if tx.Statement.Table == "system_tasks" && intercepted.CompareAndSwap(false, true) {
				close(committed)
				<-publish
			}
		}))
		t.Cleanup(func() { require.NoError(t, db.Callback().Create().Remove(callback)) })
		firstDone := make(chan error, 1)
		go func() {
			firstDone <- model.UpdateOption(model_visibility.DomesticOnlyOption, "true")
		}()
		select {
		case <-committed:
		case err := <-firstDone:
			require.FailNow(t, "save completed before reaching publication", "%v", err)
		}
		saveStarted, reloadStarted := make(chan struct{}), make(chan struct{})
		secondDone, reloadDone := make(chan error, 1), make(chan error, 1)
		go func() {
			close(saveStarted)
			secondDone <- model.UpdateOption(model_visibility.DomesticOnlyOption, "false")
		}()
		go func() {
			close(reloadStarted)
			reloadDone <- model.LoadOptionsFromDatabase()
		}()
		<-saveStarted
		<-reloadStarted
		close(publish)
		firstErr, secondErr, reloadErr := <-firstDone, <-secondDone, <-reloadDone
		require.NoError(t, firstErr)
		require.NoError(t, secondErr)
		require.NoError(t, reloadErr)

		var persisted model.Option
		require.NoError(t, db.First(&persisted, &model.Option{Key: model_visibility.DomesticOnlyOption}).Error)
		assert.Equal(t, "false", persisted.Value)
		assertCatalog(t, "", "", domestic, foreign, unknown)
	})

	t.Run("Seedance shows video entry points or disabled status only in the catalog", func(t *testing.T) {
		require.NoError(t, db.AutoMigrate(&model.SeedanceEnhanceConfig{}))
		const seedance = "doubao-seedance-2-0-260128"
		const enhanced = seedance + "-enhance"
		videoChannel := model.Channel{
			Name: "Seedance catalog test", Group: "default", Models: seedance,
			Type: constant.ChannelTypeDoubaoVideo, Status: common.ChannelStatusEnabled,
		}
		require.NoError(t, db.Create(&videoChannel).Error)
		require.NoError(t, db.Create(&[]model.Ability{
			{Group: "default", Model: seedance, ChannelId: videoChannel.Id, Enabled: true},
			{Group: "default", Model: enhanced, ChannelId: videoChannel.Id, Enabled: true},
		}).Error)
		model.InvalidatePricingCache()

		var response struct {
			Data []struct {
				ModelName string                  `json:"model_name"`
				RawTypes  []constant.EndpointType `json:"supported_endpoint_types"`
				Display   *struct {
					Endpoints []common.EndpointInfo `json:"endpoints"`
					Status    string                `json:"status"`
				} `json:"catalog_endpoint_display"`
			}
		}
		for _, path := range []string{catalog, original} {
			result := call(t, http.MethodGet, path, rootToken, nil)
			require.Equal(t, http.StatusOK, result.Code)
			response.Data = nil
			require.NoError(t, common.Unmarshal(result.Body.Bytes(), &response))
			found := 0
			for _, entry := range response.Data {
				if entry.ModelName != seedance && entry.ModelName != enhanced {
					assert.Nil(t, entry.Display)
					continue
				}
				found++
				assert.Equal(t, []constant.EndpointType{constant.EndpointTypeOpenAI}, entry.RawTypes)
				if path == original {
					assert.Nil(t, entry.Display)
					continue
				}
				require.NotNil(t, entry.Display)
				if entry.ModelName == enhanced {
					assert.Equal(t, "disabled", entry.Display.Status)
					assert.Empty(t, entry.Display.Endpoints)
					continue
				}
				assert.Empty(t, entry.Display.Status)
				var paths []string
				for _, endpoint := range entry.Display.Endpoints {
					paths = append(paths, endpoint.Path)
				}
				assert.Equal(t, []string{
					"/v1/videos", "/v1/responses", "/v1/video/generations",
					"/api/v3/contents/generations/tasks", "/doubao/api/v3/contents/generations/tasks",
				}, paths)
			}
			assert.Equal(t, 2, found)
		}
	})

	t.Run("directory follows relay reasoning mappings", func(t *testing.T) {
		const id = "gpt-5.1-high"
		channel := model.Channel{Name: "reasoning", Status: 1, Type: 1, Models: id, Group: "default"}
		require.NoError(t, db.Create(&channel).Error)
		for _, tc := range []struct{ mapping, target string }{
			{`{"gpt-5.1":"alias","alias":"doubao-seedance-2-5-260628"}`, "doubao-seedance-2-5-260628"},
			{`{"gpt-5.1-high":"explicit","gpt-5.1":"alias"}`, "explicit"},
			{`{"gpt-5.1-high":""}`, id},
			{`{"gpt-5.1":"alias","alias":"gpt-5.1-high"}`, ""},
		} {
			require.NoError(t, db.Model(&channel).Update("model_mapping", tc.mapping).Error)
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			c.Set("model_mapping", tc.mapping)
			info := &relaycommon.RelayInfo{OriginModelName: id, ChannelMeta: &relaycommon.ChannelMeta{UpstreamModelName: id}}
			err := helper.ModelMappedHelper(c, info, nil)
			dir, loadErr := model.BuildModelDirectory(nil, nil)
			require.NoError(t, loadErr)
			entry := dir.Models[id]
			require.NotNil(t, entry)
			require.Len(t, entry.Sources, 1)
			assert.Equal(t, tc.target, entry.Sources[0].Target)
			if tc.target == "" {
				require.Error(t, err)
				assert.False(t, entry.Available)
				continue
			}
			require.NoError(t, err)
			assert.Equal(t, info.UpstreamModelName, entry.Sources[0].Target)
			assert.True(t, entry.Available)
			if strings.Contains(tc.target, "seedance") {
				assert.Equal(t, "字节跳动", entry.Manufacturer)
			}
		}
	})

	t.Run("supplier identities, channel dependencies and catalog overrides", func(t *testing.T) {
		const endpoint = "/api/channel/suppliers"
		originalURL := "https://a.example/v1/"
		legacy := model.Channel{Name: "Manual", Type: 1, Status: 1, Group: "default", Models: "legacy-test", BaseURL: &originalURL}
		require.NoError(t, db.Create(&legacy).Error)
		send := func(path string, body any, want bool) {
			t.Helper()
			raw, err := common.Marshal(body)
			require.NoError(t, err)
			result := call(t, http.MethodPut, path, rootToken, raw)
			require.Contains(t, result.Body.String(), fmt.Sprintf(`"success":%t`, want), result.Body.String())
		}
		load := func() model.SupplyDirectory {
			t.Helper()
			d, err := model.LoadSuppliers(db, false)
			require.NoError(t, err)
			return d
		}
		assert.NotContains(t, call(t, http.MethodGet, "/api/channel/directory", customerToken, nil).Body.String(), `"success":true`)
		assert.NotContains(t, call(t, http.MethodPut, endpoint, customerToken, []byte("{}")).Body.String(), `"success":true`)
		assert.Error(t, model.UpdateOption("supply.directory", "{}"))
		assert.Error(t, model.UpdateOptionsBulk(map[string]string{"supply.catalog": "{}"}))
		change := model.SupplierChange{Supplier: model.Supplier{Name: "Directory A", Addresses: []model.SupplierAddress{{Name: "main", URL: "https://a.example/v1"}, {Name: "backup", URL: "https://b.example"}}}}
		for _, bad := range []string{"https://name:pass@host", "https://host?q=secret", "https://host#secret", "https://b.example/", "file:///local"} {
			change.Supplier.Addresses[0].URL = bad
			send(endpoint, change, false)
		}
		change.Supplier.Addresses[0].URL = "https://a.example/v1"
		send(endpoint, change, true)
		send(endpoint, change, false)
		change.Revision = load().Revision
		change.Supplier.Name = "Directory B"
		send(endpoint, change, true)
		d := load()
		require.Len(t, d.Suppliers, 2)
		a, b := d.Suppliers[0], d.Suppliers[1]
		assert.NotEqual(t, a.ID, b.ID)
		edit := gin.H{"id": legacy.Id, "type": 1, "models": legacy.Models, "group": "default", "name": "Retained"}
		send("/api/channel/", edit, true)
		edit["base_url"] = originalURL
		edit["name"] = "Renamed"
		send("/api/channel/", edit, true)
		edit["base_url"] = "https://arbitrary.example"
		send("/api/channel/", edit, false)
		copyResponse := call(t, http.MethodPost, fmt.Sprintf("/api/channel/copy/%d", legacy.Id), rootToken, nil)
		require.Contains(t, copyResponse.Body.String(), `"success":true`)
		var copied model.Channel
		require.NoError(t, db.Where("name = ?", "Renamed_copy").First(&copied).Error)
		require.Equal(t, originalURL, copied.GetBaseURL())
		assert.NotContains(t, load().Bindings, legacy.Id)
		assert.NotContains(t, load().Bindings, copied.Id)

		const custom = "seedance-2.5-j"
		mapping := `{"seedance-2.5-j":"doubao-seedance-2-5-260628"}`
		rows := []model.Channel{}
		for i, index := range []int{0, 0, 1} {
			address := a.Addresses[index]
			rows = append(rows, model.Channel{Name: fmt.Sprintf("directory-%d", i), Type: 1, Status: 1, Group: "default", Models: custom, ModelMapping: &mapping, BaseURL: &address.URL, Supply: &model.SupplyBinding{Supplier: a.ID, Address: address.ID}})
		}
		require.NoError(t, model.BatchInsertChannels(rows))
		matches, err := model.SearchChannels("Directory A", "", "", false)
		require.NoError(t, err)
		assert.Len(t, matches, 3)
		matches, err = model.SearchChannels("Directory B", "", "", false)
		require.NoError(t, err)
		assert.Empty(t, matches)
		detail := call(t, http.MethodGet, fmt.Sprintf("/api/channel/%d", rows[0].Id), rootToken, nil)
		require.Contains(t, detail.Body.String(), a.Addresses[0].ID)
		send("/api/channel/", gin.H{"id": rows[0].Id, "name": rows[0].Name, "type": 1, "models": custom, "group": "default", "base_url": "https://not-registered.example", "supply": rows[0].Supply}, false)
		invalid := rows[0]
		invalid.Supply = &model.SupplyBinding{Supplier: b.ID, Address: a.Addresses[0].ID}
		require.Error(t, invalid.Update())
		change = model.SupplierChange{Revision: load().Revision, Supplier: a, Remove: true}
		send(endpoint, change, false)
		change.Remove = false
		change.Supplier.Addresses[0].URL = "https://new.example"
		send(endpoint, change, false)
		change.Confirm = []int{rows[0].Id, rows[1].Id}
		send(endpoint, change, true)
		for _, id := range []int{legacy.Id, copied.Id} {
			unchanged, err := model.GetChannelById(id, false)
			require.NoError(t, err)
			require.Equal(t, originalURL, unchanged.GetBaseURL())
		}
		edit["base_url"] = a.Addresses[1].URL
		edit["supply"] = model.SupplyBinding{Supplier: a.ID, Address: a.Addresses[1].ID}
		send("/api/channel/", edit, true)
		assert.Equal(t, a.Addresses[1].ID, load().Bindings[legacy.Id].Address)
		assert.NotContains(t, load().Bindings, copied.Id)
		for i, row := range rows {
			saved, err := model.GetChannelById(row.Id, false)
			require.NoError(t, err)
			expected := "https://new.example"
			if i == 2 {
				expected = "https://b.example"
			}
			assert.Equal(t, expected, saved.GetBaseURL())
		}
		result := call(t, http.MethodGet, "/api/channel/directory", rootToken, nil)
		require.Contains(t, result.Body.String(), `"success":true`)
		assert.NotContains(t, result.Body.String(), `"key":`)
		projection, err := model.BuildModelDirectory(nil, nil)
		require.NoError(t, err)
		require.Len(t, projection.Models[custom].Sources, 3)
		assert.Equal(t, "字节跳动", projection.Models[custom].Manufacturer)
		other := `{"seedance-2.5-j":"gpt-4"}`
		require.NoError(t, db.Model(&model.Channel{}).Where("id = ?", rows[1].Id).Update("model_mapping", other).Error)
		projection, err = model.BuildModelDirectory(nil, nil)
		require.NoError(t, err)
		assert.Empty(t, projection.Models[custom].Manufacturer)
		send("/api/models/directory", gin.H{"id": custom, "brand": "OpenAI"}, true)
		projection, err = model.BuildModelDirectory(nil, nil)
		require.NoError(t, err)
		assert.Equal(t, "OpenAI", projection.Models[custom].Manufacturer)
		send("/api/models/directory", gin.H{"id": custom}, true)
		projection, err = model.BuildModelDirectory(nil, nil)
		require.NoError(t, err)
		assert.Empty(t, projection.Models[custom].Manufacturer)
		send("/api/models/directory", gin.H{"id": domestic, "display_name": "Display A"}, true)
		body := call(t, http.MethodGet, catalog, rootToken, nil).Body.String()
		assert.Contains(t, body, "Display A")
		assert.NotContains(t, body, "new.example")
		assert.NotContains(t, body, "Directory A")
		send("/api/models/directory", gin.H{"id": domestic, "hidden": true}, true)
		assert.NotContains(t, call(t, http.MethodGet, catalog, rootToken, nil).Body.String(), `"model_name":"`+domestic+`"`)
		assert.Contains(t, call(t, http.MethodGet, original, rootToken, nil).Body.String(), `"model_name":"`+domestic+`"`)
		assert.Contains(t, call(t, http.MethodPost, "/api/ratio_sync/fetch", rootToken, []byte("{}")).Body.String(), "Upstream price synchronization is disabled")
	})
}
