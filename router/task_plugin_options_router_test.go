package router

import (
	"encoding/binary"
	"flag"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/controller"
	"github.com/QuantumNous/new-api/middleware"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/pkg/failurereport"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/service/authz"
	"github.com/QuantumNous/new-api/setting/performance_setting"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/mysql"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

var failureReportMySQLTestDSN = flag.String("failure-report-mysql-test-dsn", "", "DSN for a disposable MySQL test database")
var failureReportPostgresTestDSN = flag.String("failure-report-postgres-test-dsn", "", "DSN for a disposable PostgreSQL test database")

func TestGetTaskPluginOptionsAdminForbiddenRootAllowed(t *testing.T) {
	wasMaster := common.IsMasterNode
	common.IsMasterNode = true
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	sqlDB.SetMaxOpenConns(1)
	require.NoError(t, db.AutoMigrate(&model.CasbinRule{}, &model.AuthzRole{}))
	require.NoError(t, authz.Init(db))
	t.Cleanup(func() { common.IsMasterNode = wasMaster })

	gin.SetMode(gin.TestMode)
	for _, testCase := range []struct {
		name       string
		id         int
		role       int
		wantStatus int
	}{
		{name: "admin", id: 2, role: common.RoleAdminUser, wantStatus: http.StatusForbidden},
		{name: "root", id: 1, role: common.RoleRootUser, wantStatus: http.StatusOK},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			context, _ := gin.CreateTestContext(recorder)
			context.Request = httptest.NewRequest(http.MethodGet, "/api/task_plugin_options", nil)
			context.Set("id", testCase.id)
			context.Set("role", testCase.role)
			middleware.RequirePermission(authz.TaskPluginBind)(context)
			if !context.IsAborted() {
				controller.GetTaskPluginOptions(context)
			}
			assert.Equal(t, testCase.wantStatus, recorder.Code)
		})
	}
}

func TestVideoEnhanceSettingsRequireRootOriginAndOneUseProof(t *testing.T) {
	previousDB, previousLogDB := model.DB, model.LOG_DB
	previousSecret, previousSecure, previousRedis := common.SessionSecret, common.SessionCookieSecure, common.RedisEnabled
	previousMain, previousLog := common.MainDatabaseType(), common.LogDatabaseType()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	sqlDB.SetMaxOpenConns(1)
	require.NoError(t, db.AutoMigrate(&model.User{}, &model.UserSession{}, &model.AuthFlow{}, &model.TwoFA{}, &model.PasskeyCredential{}, &model.SeedanceEnhanceConfig{}, &model.Option{}, &model.AuditLog{}, &model.Channel{}, &model.Ability{}))
	model.DB, model.LOG_DB = db, db
	common.SessionSecret = "seedance-http-authentication-test-key"
	common.SessionCookieSecure = true
	common.RedisEnabled = false
	common.SetDatabaseTypes(common.DatabaseTypeSQLite, common.DatabaseTypeSQLite)
	t.Setenv("CRYPTO_SECRET", "seedance-http-encryption-test-stable-key")
	t.Cleanup(func() {
		model.DB, model.LOG_DB = previousDB, previousLogDB
		common.SessionSecret, common.SessionCookieSecure, common.RedisEnabled = previousSecret, previousSecure, previousRedis
		common.SetDatabaseTypes(previousMain, previousLog)
		sqlDB.Close()
	})
	engine := gin.New()
	options := engine.Group("/api/option", middleware.RootAuth())
	setSeedanceEnhanceSettingsRouter(options)
	tokens := map[int]string{}
	identities := map[int]service.AuthIdentity{}
	for _, role := range []int{common.RoleCommonUser, common.RoleAdminUser, common.RoleRootUser} {
		user := model.User{Username: fmt.Sprintf("enhance-role-%d", role), Password: "non-authenticating-fixture", Role: role, Status: common.UserStatusEnabled, AuthVersion: 1, AffCode: fmt.Sprintf("enhance-aff-%d", role)}
		require.NoError(t, db.Create(&user).Error)
		session := &model.UserSession{SID: fmt.Sprintf("enhance-sid-%d", role), UserID: user.Id, Version: 1, UserAuthVersion: 1, Status: model.UserSessionStatusActive, RefreshHash: fmt.Sprintf("enhance-refresh-%d", role), ExpiresAt: time.Now().Unix() + 3600}
		require.NoError(t, model.CreateUserSession(session))
		identity := service.AuthIdentity{UserID: user.Id, SessionID: session.SID, UserAuthVersion: 1, SessionVersion: 1}
		token, _, err := service.IssueAccessToken(identity)
		require.NoError(t, err)
		tokens[role] = token
		identities[role] = identity
	}
	call := func(method, token, origin, proof string) *httptest.ResponseRecorder {
		request := httptest.NewRequest(method, "http://gateway.example/api/option/video_enhance", strings.NewReader(`{"version":0,"enabled":false,"mediakit_key":"not-to-be-exposed-secret"}`))
		if token != "" {
			request.Header.Set("Authorization", "Bearer "+token)
		}
		if origin != "" {
			request.Header.Set("Origin", origin)
		}
		if proof != "" {
			request.Header.Set("X-Security-Proof", proof)
		}
		request.Header.Set("Content-Type", "application/json")
		recorder := httptest.NewRecorder()
		engine.ServeHTTP(recorder, request)
		return recorder
	}
	assert.Equal(t, http.StatusUnauthorized, call(http.MethodGet, "", "", "").Code)
	for _, role := range []int{common.RoleCommonUser, common.RoleAdminUser} {
		assert.Equal(t, http.StatusForbidden, call(http.MethodGet, tokens[role], "", "").Code)
	}
	rootToken := tokens[common.RoleRootUser]
	assert.Equal(t, http.StatusOK, call(http.MethodGet, rootToken, "", "").Code)
	assert.Equal(t, http.StatusForbidden, call(http.MethodPut, rootToken, "https://foreign.example", "").Code)
	noProof := call(http.MethodPut, rootToken, "http://gateway.example", "")
	assert.Equal(t, http.StatusForbidden, noProof.Code)
	assert.Contains(t, noProof.Body.String(), "SECURITY_PROOF_REQUIRED")
	binding, err := service.BindVerificationOperation(service.VerificationOperation{Scope: service.VerificationScopeVideoEnhanceSettings})
	require.NoError(t, err)
	proof, _, err := service.IssueSecurityProof(identities[common.RoleRootUser], service.VerificationMethodPassword, binding)
	require.NoError(t, err)
	saved := call(http.MethodPut, rootToken, "http://gateway.example", proof)
	assert.Equal(t, http.StatusOK, saved.Code, saved.Body.String())
	assert.NotContains(t, saved.Body.String(), "not-to-be-exposed-secret")
	replay := call(http.MethodPut, rootToken, "http://gateway.example", proof)
	assert.Equal(t, http.StatusForbidden, replay.Code)
	assert.Contains(t, replay.Body.String(), "SECURITY_PROOF_CONSUMED")
	var audits []model.AuditLog
	require.NoError(t, db.Find(&audits).Error)
	encoded, err := common.Marshal(audits)
	require.NoError(t, err)
	assert.NotContains(t, string(encoded), "not-to-be-exposed-secret")
}

type settingsTestDialect struct {
	name         string
	kind         common.DatabaseType
	open         func() gorm.Dialector
	versionQuery string
}

func settingsTestDialects(t *testing.T) []settingsTestDialect {
	t.Helper()
	dialects := []settingsTestDialect{
		{"sqlite", common.DatabaseTypeSQLite, func() gorm.Dialector { return sqlite.Open(filepath.Join(t.TempDir(), "reports.db")) }, "SELECT sqlite_version()"},
	}
	// These DSNs are for throwaway integration databases only.
	if dsn := *failureReportMySQLTestDSN; dsn != "" {
		dialects = append(dialects, settingsTestDialect{
			"mysql", common.DatabaseTypeMySQL, func() gorm.Dialector { return mysql.Open(dsn) }, "SELECT VERSION()"})
	}
	if dsn := *failureReportPostgresTestDSN; dsn != "" {
		dialects = append(dialects, settingsTestDialect{
			"postgres", common.DatabaseTypePostgreSQL, func() gorm.Dialector { return postgres.Open(dsn) }, "SELECT VERSION()"})
	}
	return dialects
}

func TestPerformanceOptionAtomicSave(t *testing.T) {
	const enabled = "performance_setting.disk_cache_enabled"
	for _, dialect := range settingsTestDialects(t) {
		t.Run(dialect.name, func(t *testing.T) {
			db, err := gorm.Open(dialect.open(), &gorm.Config{})
			require.NoError(t, err)
			sql, err := db.DB()
			require.NoError(t, err)
			t.Cleanup(func() { _ = sql.Close() })
			require.NoError(t, db.AutoMigrate(&model.Option{}, &model.SystemTask{}))
			previousDB := model.DB
			previousMain, previousLog := common.MainDatabaseType(), common.LogDatabaseType()
			previousSettings := *performance_setting.GetPerformanceSetting()
			common.OptionMapRWMutex.Lock()
			previousOptions := common.OptionMap
			common.OptionMap = map[string]string{}
			common.OptionMapRWMutex.Unlock()
			model.DB = db
			common.SetDatabaseTypes(dialect.kind, dialect.kind)
			t.Cleanup(func() {
				model.DB = previousDB
				common.SetDatabaseTypes(previousMain, previousLog)
				common.OptionMapRWMutex.Lock()
				common.OptionMap = previousOptions
				*performance_setting.GetPerformanceSetting() = previousSettings
				performance_setting.UpdateAndSync()
				common.OptionMapRWMutex.Unlock()
			})
			engine := gin.New()
			engine.PATCH("/api/option/performance", controller.UpdatePerformanceOptions)
			save := func(on, path string) *httptest.ResponseRecorder {
				payload, err := common.Marshal(gin.H{"options": map[string]string{enabled: on, common.DiskCachePathOption: path}})
				require.NoError(t, err)
				req := httptest.NewRequest(http.MethodPatch, "/api/option/performance", strings.NewReader(string(payload)))
				req.Header.Set("Content-Type", "application/json")
				rec := httptest.NewRecorder()
				engine.ServeHTTP(rec, req)
				return rec
			}
			assertSettings := func(on bool, path string) {
				t.Helper()
				for key, want := range map[string]string{enabled: fmt.Sprint(on), common.DiskCachePathOption: path} {
					var row model.Option
					require.NoError(t, db.First(&row, model.Option{Key: key}).Error)
					assert.Equal(t, want, row.Value)
				}
				runtime := common.GetDiskCacheConfig()
				assert.Equal(t, on, runtime.Enabled)
				assert.Equal(t, path, runtime.Path)
			}
			oldDir, newDir := t.TempDir(), t.TempDir()
			initial := save("false", oldDir)
			require.Equal(t, http.StatusOK, initial.Code, initial.Body.String())
			assertSettings(false, oldDir)
			rejected := save("true", filepath.Join(newDir, "missing"))
			require.Equal(t, http.StatusBadRequest, rejected.Code, rejected.Body.String())
			assert.Contains(t, rejected.Body.String(), common.DiskCachePathOption)
			assertSettings(false, oldDir)
			saved := save("true", newDir)
			require.Equal(t, http.StatusOK, saved.Code, saved.Body.String())
			assertSettings(true, newDir)
			common.SetDiskCacheConfig(common.DiskCacheConfig{})
			require.NoError(t, model.LoadOptionsFromDatabase())
			assertSettings(true, newDir)
		})
	}
}

func TestFailureReportAccessAndSettings(t *testing.T) {
	t.Setenv("CRYPTO_SECRET", "test-failure-report-stable-encryption-secret")
	for _, dialect := range settingsTestDialects(t) {
		t.Run(dialect.name, func(t *testing.T) {
			db, err := gorm.Open(dialect.open(), &gorm.Config{})
			require.NoError(t, err)
			sql, err := db.DB()
			require.NoError(t, err)
			t.Cleanup(func() { _ = sql.Close() })
			var version string
			require.NoError(t, db.Raw(dialect.versionQuery).Scan(&version).Error)
			t.Log(version)
			require.NoError(t, db.AutoMigrate(&model.User{}, &model.UserSession{}, &model.AuditLog{}, &model.Option{}, &model.SystemTask{}, &model.AuthFlow{}, &model.TwoFA{}, &model.PasskeyCredential{}))
			oldDB, oldLog := model.DB, model.LOG_DB
			mainType, logType := common.MainDatabaseType(), common.LogDatabaseType()
			oldSecret, redis := common.SessionSecret, common.RedisEnabled
			common.OptionMapRWMutex.Lock()
			oldOptions := common.OptionMap
			common.OptionMap = map[string]string{}
			common.OptionMapRWMutex.Unlock()
			common.SessionSecret = "failure-report-auth-session-fixture"
			common.RedisEnabled = false
			model.DB, model.LOG_DB = db, db
			common.SetDatabaseTypes(dialect.kind, dialect.kind)
			t.Cleanup(func() {
				model.DB, model.LOG_DB = oldDB, oldLog
				common.SessionSecret, common.RedisEnabled = oldSecret, redis
				common.SetDatabaseTypes(mainType, logType)
				common.OptionMapRWMutex.Lock()
				common.OptionMap = oldOptions
				common.OptionMapRWMutex.Unlock()
				failurereport.Configure(`{"enabled":false,"directory":"","max_mib":1024}`)
			})
			tokens := map[int]string{}
			for _, role := range []int{common.RoleCommonUser, common.RoleAdminUser, common.RoleRootUser} {
				suffix := common.NewRequestId()[31:]
				user := model.User{Username: "fr-" + suffix, Password: "fixture", Role: role, Status: common.UserStatusEnabled, AuthVersion: 1, AffCode: suffix}
				require.NoError(t, db.Create(&user).Error)
				session := &model.UserSession{SID: "failure-sid-" + suffix, UserID: user.Id, Version: 1, UserAuthVersion: 1, Status: model.UserSessionStatusActive, RefreshHash: "failure-refresh-" + suffix, ExpiresAt: time.Now().Unix() + 3600}
				require.NoError(t, model.CreateUserSession(session))
				token, _, err := service.IssueAccessToken(service.AuthIdentity{UserID: user.Id, SessionID: session.SID, UserAuthVersion: 1, SessionVersion: 1})
				require.NoError(t, err)
				tokens[role] = token
			}
			dir, err := filepath.EvalSymlinks(t.TempDir())
			require.NoError(t, err)
			config, err := common.Marshal(failurereport.Settings{Directory: dir, MaxMiB: 8})
			require.NoError(t, err)
			require.NoError(t, model.UpdateOption(failurereport.OptionKey, string(config)))
			var option model.Option
			require.NoError(t, db.First(&option, model.Option{Key: failurereport.OptionKey}).Error)
			assert.Contains(t, option.Value, dir)
			id := common.NewRequestId()
			now := time.Now().UTC()
			payload := "private report fixture"
			report := failurereport.Report{ID: id, Ended: now, Failed: true, Parts: []*failurereport.Part{{Direction: failurereport.Delivered, Length: len(payload), Status: "captured"}}}
			header, err := common.Marshal(report)
			require.NoError(t, err)
			path := filepath.Join(dir, "relay-failure-reports", "local", now.Truncate(15*time.Minute).Format("200601021504"))
			require.NoError(t, os.MkdirAll(path, 0700))
			data := append(binary.BigEndian.AppendUint32([]byte("FR01"), uint32(len(header))), header...)
			data = append(data, payload...)
			require.NoError(t, os.WriteFile(filepath.Join(path, id+".bin"), data, 0600))

			engine := gin.New()
			engine.Use(middleware.RequestId())
			setFailureReportRouter(engine.Group("/api"))
			options := engine.Group("/api/option", middleware.RootAuth())
			options.PUT("/", controller.UpdateOption)
			options.GET("/", controller.GetOptions)
			call := func(token, query string) *httptest.ResponseRecorder {
				req := httptest.NewRequest(http.MethodGet, "/api/failure-reports/"+id+query, nil)
				if token != "" {
					req.Header.Set("Authorization", "Bearer "+token)
				}
				rec := httptest.NewRecorder()
				engine.ServeHTTP(rec, req)
				return rec
			}
			assert.Equal(t, http.StatusUnauthorized, call("", "?part=0").Code)
			for _, role := range []int{common.RoleCommonUser, common.RoleAdminUser} {
				rec := call(tokens[role], "?part=0")
				assert.Equal(t, http.StatusForbidden, rec.Code)
				assert.NotContains(t, rec.Body.String(), payload)
			}
			root := tokens[common.RoleRootUser]
			metadata := call(root, "")
			assert.NotContains(t, metadata.Body.String(), payload)
			assert.Equal(t, http.StatusNotFound, metadata.Code, metadata.Body.String())
			assert.NotContains(t, metadata.Body.String(), payload)
			view := call(root, "?part=0&raw=1")
			assert.Equal(t, http.StatusNotFound, view.Code)
			assert.NotContains(t, view.Body.String(), payload)
			assert.Equal(t, "private, no-store", view.Header().Get("Cache-Control"))
			assert.Equal(t, "nosniff", view.Header().Get("X-Content-Type-Options"))
			var audit model.AuditLog
			require.NoError(t, db.Where("request_id = ?", view.Header().Get(common.LightingRequestIDHeader)).First(&audit).Error)
			assert.Equal(t, "failure_report.raw", audit.Action)
			assert.False(t, audit.Success)
			serialized, err := common.Marshal(audit)
			require.NoError(t, err)
			assert.Contains(t, string(serialized), id)
			assert.NotContains(t, string(serialized), payload)

			configBeforeEnabling := option.Value
			linkedDir := filepath.Join(dir, "linked")
			require.NoError(t, os.Symlink(dir, linkedDir))
			capture := failurereport.Settings{
				Mode: failurereport.CaptureAll, Directory: dir, MaxMiB: 8,
				OSS: failurereport.OSSSettings{Region: "cn-hangzhou", Endpoint: "https://oss-cn-hangzhou-internal.aliyuncs.com", Bucket: "report-fixture"},
			}
			for _, invalid := range []struct{ path, message string }{
				{filepath.Join(dir, "missing"), "Archive directory is unavailable on this node"},
				{linkedDir, "Archive directory must not contain symbolic links"},
			} {
				capture.Directory = invalid.path
				value, err := common.Marshal(capture)
				require.NoError(t, err)
				require.ErrorContains(t, model.UpdateOption(failurereport.OptionKey, string(value)), invalid.message)
				require.NoError(t, db.First(&option, model.Option{Key: failurereport.OptionKey}).Error)
				assert.Equal(t, configBeforeEnabling, option.Value)
			}
			capture.Directory = dir
			enabled, err := common.Marshal(capture)
			require.NoError(t, err)
			require.NoError(t, model.UpdateOption(failurereport.OptionKey, string(enabled)))
			require.NoError(t, db.First(&option, model.Option{Key: failurereport.OptionKey}).Error)
			assert.Contains(t, option.Value, `"mode":"all"`)
			off := strings.Replace(string(enabled), `"mode":"all"`, `"mode":"off"`, 1)
			// Stop capture after the bulk scan has fetched its old snapshot but
			// before it can publish it. Both operations use their normal entry points.
			const afterSnapshot = "test:stop_capture_after_option_scan"
			stopped := false
			require.NoError(t, db.Callback().Query().After("gorm:query").Register(afterSnapshot, func(tx *gorm.DB) {
				if _, bulk := tx.Statement.Dest.(*[]*model.Option); !bulk || stopped {
					return
				}
				stopped = true
				require.NoError(t, model.UpdateOption(failurereport.OptionKey, off))
			}))
			require.NoError(t, model.LoadOptionsFromDatabase())
			require.NoError(t, db.Callback().Query().Remove(afterSnapshot))
			require.True(t, stopped)
			common.OptionMapRWMutex.RLock()
			localOption := common.OptionMap[failurereport.OptionKey]
			common.OptionMapRWMutex.RUnlock()
			stoppedSettings, err := failurereport.ParseSettings(localOption)
			require.NoError(t, err)
			require.Equal(t, failurereport.CaptureOff, stoppedSettings.Mode)
			require.GreaterOrEqual(t, stoppedSettings.OSSChangeAfter, now.Add(48*time.Hour).Unix())

			// Moving between the networks of one bucket keeps the original deadline.
			const origin = "https://gateway.example"
			save := func(token, browserOrigin, proof, value string) *httptest.ResponseRecorder {
				t.Helper()
				body, err := common.Marshal(model.Option{Key: failurereport.OptionKey, Value: value})
				require.NoError(t, err)
				req := httptest.NewRequest(http.MethodPut, origin+"/api/option/", strings.NewReader(string(body)))
				req.Header.Set("Authorization", "Bearer "+token)
				req.Header.Set("Origin", browserOrigin)
				req.Header.Set("X-Security-Proof", proof)
				req.Header.Set("Content-Type", "application/json")
				res := httptest.NewRecorder()
				engine.ServeHTTP(res, req)
				return res
			}
			identity, err := service.ParseAccessToken(root)
			require.NoError(t, err)
			binding, err := service.BindVerificationOperation(service.VerificationOperation{Scope: service.VerificationScopeFailureReportSettings})
			require.NoError(t, err)
			newProof := func() string {
				t.Helper()
				proof, _, err := service.IssueSecurityProof(identity, service.VerificationMethodPassword, binding)
				require.NoError(t, err)
				return proof
			}
			public := strings.Replace(localOption, "-internal.aliyuncs.com", ".aliyuncs.com", 1)
			public = strings.Replace(public, `"oss":{`, `"oss":{"auth_mode":"access_key",`, 1)
			withKeys := strings.Replace(public, `"oss":{`, `"oss":{"access_key_id":"fixture-oss-id","access_key_secret":"fixture-oss-secret",`, 1)
			proof := newProof()
			assert.Equal(t, http.StatusForbidden, save(tokens[common.RoleAdminUser], origin, proof, withKeys).Code)
			assert.Equal(t, http.StatusForbidden, save(root, "https://foreign.example", proof, withKeys).Code)
			assert.Equal(t, http.StatusForbidden, save(root, origin, "", withKeys).Code)
			require.Error(t, model.UpdateOption(strings.ToUpper(failurereport.OptionKey), withKeys))
			alias := strings.Replace(failurereport.OptionKey, "a", "á", 1)
			var matches int64
			require.NoError(t, db.Model(&model.Option{}).Where(&model.Option{Key: alias}).Count(&matches).Error)
			if matches > 0 { // Accent-insensitive database collation.
				require.Error(t, model.UpdateOption(alias, withKeys))
				require.Error(t, model.UpdateOptionsBulk(map[string]string{alias: withKeys}))
			}
			require.ErrorIs(t, model.UpdateOptionsBulk(map[string]string{failurereport.OptionKey: withKeys}), model.ErrArchiveVerificationRequired)
			saved := save(root, origin, proof, withKeys)
			require.Equal(t, http.StatusOK, saved.Code, saved.Body.String())
			require.Contains(t, saved.Body.String(), `"success":true`)
			assert.Contains(t, save(root, origin, proof, withKeys).Body.String(), "SECURITY_PROOF_CONSUMED")
			require.NoError(t, db.First(&option, model.Option{Key: failurereport.OptionKey}).Error)
			assert.Contains(t, option.Value, "encrypted_oss_key")
			require.NoError(t, model.LoadOptionsFromDatabase())
			get := httptest.NewRequest(http.MethodGet, origin+"/api/option/", nil)
			get.Header.Set("Authorization", "Bearer "+root)
			settingsResponse := httptest.NewRecorder()
			engine.ServeHTTP(settingsResponse, get)
			assert.Contains(t, settingsResponse.Body.String(), "credentials_configured")
			assert.NotContains(t, settingsResponse.Body.String(), "encrypted_oss_key")
			var audits []model.AuditLog
			require.NoError(t, db.Find(&audits).Error)
			auditJSON, err := common.Marshal(audits)
			require.NoError(t, err)
			for _, output := range []string{option.Value, settingsResponse.Body.String(), saved.Body.String(), string(auditJSON)} {
				assert.NotContains(t, output, "fixture-oss-id")
				assert.NotContains(t, output, "fixture-oss-secret")
			}
			partial := strings.Replace(withKeys, "fixture-oss-secret", "", 1)
			assert.Contains(t, save(root, origin, newProof(), partial).Body.String(), `"success":false`)
			assert.Contains(t, save(root, origin, newProof(), public).Body.String(), `"success":true`)
			assert.Equal(t, http.StatusForbidden, save(root, origin, "", localOption).Code)
			publicRole := strings.Replace(public, `"auth_mode":"access_key"`, `"auth_mode":"ecs"`, 1)
			assert.Contains(t, save(root, origin, newProof(), publicRole).Body.String(), `"success":true`)
			require.NoError(t, db.First(&option, model.Option{Key: failurereport.OptionKey}).Error)
			assert.NotContains(t, option.Value, "encrypted_oss_key")
			assert.Contains(t, save(root, origin, newProof(), public).Body.String(), `"success":false`)
			assert.Contains(t, save(root, origin, newProof(), localOption).Body.String(), `"success":true`)
			require.NoError(t, db.First(&option, model.Option{Key: failurereport.OptionKey}).Error)
			require.Equal(t, localOption, option.Value, "returning to ECS discards the static credentials")

			next := stoppedSettings
			next.OSS.Bucket = "replacement-fixture"
			next.OSSChangeAfter = 1 // A client cannot override the server's deadline.
			change, err := common.Marshal(next)
			require.NoError(t, err)
			require.ErrorIs(t, model.UpdateOptionsBulk(map[string]string{failurereport.OptionKey: string(change)}), model.ErrArchiveVerificationRequired)
			require.NoError(t, db.First(&option, model.Option{Key: failurereport.OptionKey}).Error)
			require.Equal(t, localOption, option.Value)
			// Re-enable capture with static credentials, then move to a new bucket
			// without stopping. Only the server can retain the old key and deadline.
			activePublic := strings.Replace(withKeys, `"mode":"off"`, `"mode":"errors"`, 1)
			require.Contains(t, save(root, origin, newProof(), activePublic).Body.String(), `"success":true`)
			changed := strings.Replace(public, "report-fixture", next.OSS.Bucket, 1)
			assert.Contains(t, save(root, origin, newProof(), changed).Body.String(), `"success":false`)
			require.Contains(t, save(root, origin, newProof(), string(change)).Body.String(), `"success":true`)
			require.NoError(t, db.First(&option, model.Option{Key: failurereport.OptionKey}).Error)
			assert.Contains(t, option.Value, "retained_oss")
			assert.Contains(t, option.Value, "encrypted_oss_key")
			assert.NotContains(t, option.Value, "fixture-oss-secret")
			rotated, err := failurereport.ParseStoredSettings(option.Value)
			require.NoError(t, err)
			assert.Equal(t, next.OSS, rotated.OSS)
			assert.True(t, rotated.BoundSpoolOnly)
			require.NoError(t, model.LoadOptionsFromDatabase())
			common.OptionMapRWMutex.RLock()
			published := common.OptionMap[failurereport.OptionKey]
			common.OptionMapRWMutex.RUnlock()
			assert.NotContains(t, published, "retained_oss")
			assert.NotContains(t, published, "report-fixture")
			assert.NotContains(t, published, "encrypted_oss_key")
			var stored struct {
				Prior []struct {
					Until int64 `json:"until"`
				} `json:"retained_oss"`
			}
			require.NoError(t, common.UnmarshalJsonStr(option.Value, &stored))
			require.Len(t, stored.Prior, 1)
			require.Greater(t, stored.Prior[0].Until, now.Add(48*time.Hour).Unix())
			expired := strings.Replace(option.Value, fmt.Sprintf(`"until":%d`, stored.Prior[0].Until), `"until":1`, 1)
			require.NoError(t, db.Model(&option).Update("value", expired).Error)
			require.NoError(t, model.LoadOptionsFromDatabase())
			require.NoError(t, db.First(&option, model.Option{Key: failurereport.OptionKey}).Error)
			assert.NotContains(t, option.Value, "retained_oss")
			assert.NotContains(t, option.Value, "encrypted_oss_key")
			assert.Contains(t, option.Value, next.OSS.Bucket)
			withoutBucket, err := common.Marshal(failurereport.Settings{Directory: dir, MaxMiB: 8})
			require.NoError(t, err)
			require.Contains(t, save(root, origin, newProof(), string(withoutBucket)).Body.String(), `"success":true`)

			current := dir
			for i := range 16 {
				current = filepath.Join(dir, fmt.Sprintf("rotation-%d", i))
				value, err := common.Marshal(failurereport.Settings{Directory: current, MaxMiB: 8})
				require.NoError(t, err)
				require.NoError(t, model.UpdateOption(failurereport.OptionKey, string(value)))
			}
			clear := `{"directory":"","max_mib":8}`
			require.ErrorContains(t, model.UpdateOption(failurereport.OptionKey, clear), "Too many previous failure report directories")
			forget, err := common.Marshal(failurereport.Settings{ForgetRetired: current})
			require.NoError(t, err)
			require.ErrorContains(t, model.UpdateOption(failurereport.OptionKey, string(forget)), "Archive directory is not retired")
			forgotten := filepath.Join(dir, "rotation-0")
			forget, err = common.Marshal(failurereport.Settings{ForgetRetired: forgotten})
			require.NoError(t, err)
			// The database is authoritative even if another node's update
			// has not reached this process's local settings cache.
			common.OptionMapRWMutex.Lock()
			common.OptionMap[failurereport.OptionKey] = string(config)
			common.OptionMapRWMutex.Unlock()
			require.NoError(t, model.UpdateOption(failurereport.OptionKey, string(forget)))
			require.NoError(t, model.UpdateOption(failurereport.OptionKey, clear))
			require.NoError(t, db.First(&option, model.Option{Key: failurereport.OptionKey}).Error)
			settings, err := failurereport.ParseSettings(option.Value)
			require.NoError(t, err)
			assert.Empty(t, settings.Directory)
			assert.Empty(t, settings.ForgetRetired)
			assert.Len(t, settings.Retired, 16)
			assert.Contains(t, settings.Retired, current)
			assert.NotContains(t, settings.Retired, forgotten)
		})
	}
}
