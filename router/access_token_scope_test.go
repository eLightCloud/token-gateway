package router

import (
	"go/ast"
	"go/parser"
	"go/token"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/middleware"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/service/authz"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// accessTokenExemptRoutes are /api routes that never reach dashboard
// authentication, so a personal access token has no rule to satisfy there.
var accessTokenExemptRoutes = []string{
	// Anonymous pages and setup.
	"GET /api/setup",
	"POST /api/setup",
	"GET /api/status",
	"GET /api/version",
	"GET /api/uptime/status",
	"GET /api/notice",
	"GET /api/user-agreement",
	"GET /api/privacy-policy",
	"GET /api/about",
	"GET /api/home_page_content",
	"GET /api/ratio_config",
	"GET /api/user/groups",

	// Anonymous account entry points.
	"GET /api/verification",
	"GET /api/reset_password",
	"POST /api/user/reset",
	"POST /api/user/register",
	"POST /api/security/activation",
	"POST /api/security/agent-activation/resume",
	"POST /api/security/agent-activation/resume/complete",
	"GET /api/security/agent-activation/mfa",
	"POST /api/security/agent-activation/mfa",
	"POST /api/security/email-change/complete",
	"POST /api/security/password/reset",
	"GET /api/user/login/encryption-key",
	"POST /api/user/login",
	"POST /api/user/login/2fa",
	"POST /api/user/login/verify",
	"POST /api/user/login/passkey/begin",
	"POST /api/user/login/passkey/finish",
	"POST /api/user/passkey/login/begin",
	"POST /api/user/passkey/login/finish",
	"GET /api/oauth/wechat",
	"GET /api/oauth/telegram/login",
	"GET /api/oauth/telegram/bind/:flow_token",

	// Browser session cookie endpoints.
	"POST /api/user/auth/refresh",
	"POST /api/user/auth/logout",

	// Payment callbacks.
	"POST /api/stripe/webhook",
	"POST /api/creem/webhook",
	"POST /api/waffo/webhook",
	"POST /api/waffo-pancake/webhook/:env",
	"GET /api/user/epay/notify",
	"POST /api/user/epay/notify",
	"GET /api/subscription/epay/notify",
	"POST /api/subscription/epay/notify",
	"GET /api/subscription/epay/return",
	"POST /api/subscription/epay/return",

	// API key authentication (TokenAuthReadOnly).
	"GET /api/usage/token/",
	"GET /api/usage/cost/",
	"GET /api/log/token",
}

// accessTokenHelperRoutes are declared through handlePermissionRoute outside
// channelPermissionRoutes.
var accessTokenHelperRoutes = map[string]authz.Permission{
	"GET /api/task_plugin_options": authz.TaskPluginBind,
	"GET /api/audit":               authz.AuditRead,
}

func newAccessTokenScopeTestEngine(t *testing.T) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	// A permission route that is also in the static table panics here.
	require.NotPanics(t, func() {
		SetApiRouter(engine)
		SetDashboardRouter(engine)
		SetRelayRouter(engine)
		SetTaskPluginProtocolRouter(engine)
		SetVideoRouter(engine)
		SetTaskRouter(engine)
	})
	return engine
}

func TestCustomerQueryRoutesRejectAnonymousRequests(t *testing.T) {
	engine := newAccessTokenScopeTestEngine(t)
	for _, path := range []string{"/api/usage/cost/", "/api/billing/self/balance", "/api/billing/self/summary", "/api/organization/current/billing/usage/summary"} {
		t.Run(path, func(t *testing.T) {
			res := httptest.NewRecorder()
			engine.ServeHTTP(res, httptest.NewRequest(http.MethodGet, path, nil))
			require.Equal(t, http.StatusUnauthorized, res.Code)
			require.JSONEq(t, `{"success":false,"code":"INVALID_CREDENTIAL","message":"Invalid or expired credential."}`, res.Body.String())
			require.Contains(t, res.Header().Get("Cache-Control"), "no-store")
		})
	}
}

func TestCustomerCostDoesNotConsumeLoginIPBudget(t *testing.T) {
	redis := common.RedisEnabled
	common.RedisEnabled = false
	enabled, limit, duration := common.CriticalRateLimitEnable, common.CriticalRateLimitNum, common.CriticalRateLimitDuration
	common.CriticalRateLimitEnable, common.CriticalRateLimitNum, common.CriticalRateLimitDuration = true, 1, 1200
	t.Cleanup(func() {
		common.RedisEnabled = redis
		common.CriticalRateLimitEnable, common.CriticalRateLimitNum, common.CriticalRateLimitDuration = enabled, limit, duration
	})
	engine := newAccessTokenScopeTestEngine(t)
	for _, path := range []string{"/api/usage/token/", "/api/usage/cost/"} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.RemoteAddr = "192.0.2.184:40100"
		res := httptest.NewRecorder()
		engine.ServeHTTP(res, req)
		require.Equal(t, http.StatusUnauthorized, res.Code, path)
	}
}

func TestPublicVersionMatchesStatusAndHeader(t *testing.T) {
	previous := common.Version
	common.Version = "1.0.12"
	t.Cleanup(func() { common.Version = previous })
	engine := gin.New()
	engine.Use(middleware.Version())
	SetApiRouter(engine)
	for _, path := range []string{"/api/version", "/api/status"} {
		resp := httptest.NewRecorder()
		engine.ServeHTTP(resp, httptest.NewRequest(http.MethodGet, path, nil))
		require.Equal(t, http.StatusOK, resp.Code, path)
		assert.Equal(t, "1.0.12", resp.Header().Get(common.LightingVersionHeader))
		var result struct {
			Success bool           `json:"success"`
			Data    map[string]any `json:"data"`
		}
		require.NoError(t, common.Unmarshal(resp.Body.Bytes(), &result))
		require.True(t, result.Success)
		assert.Equal(t, "1.0.12", result.Data["version"])
		if path == "/api/version" {
			assert.Len(t, result.Data, 1)
			assert.Equal(t, "no-store", resp.Header().Get("Cache-Control"))
		}
	}
}

func TestAccessTokenRouteRulesCoverEveryDashboardRoute(t *testing.T) {
	engine := newAccessTokenScopeTestEngine(t)
	exempt := map[string]bool{}
	for _, key := range accessTokenExemptRoutes {
		exempt[key] = true
	}
	registered := map[string]bool{}
	panel := map[string]bool{}
	for _, route := range engine.Routes() {
		if !strings.HasPrefix(route.Path, "/api/") && !strings.HasPrefix(route.Path, "/pg/") {
			continue
		}
		key := route.Method + " " + route.Path
		registered[key] = true
		if !exempt[key] {
			panel[key] = true
		}
	}
	for _, prefix := range []string{"/api/organization/current", "/api/admin/organizations/:id"} {
		for _, method := range []string{"GET", "PUT"} {
			assert.NotContains(t, registered, method+" "+prefix+"/invoice/settlement-rules")
		}
	}
	for _, key := range accessTokenExemptRoutes {
		assert.True(t, registered[key], "exempt route %s is no longer registered", key)
	}

	declared := map[string]int{}
	for _, key := range middleware.AccessTokenRouteRuleKeys() {
		declared[key]++
	}
	for key := range panel {
		assert.Equal(t, 1, declared[key], "panel route %s must be declared exactly once", key)
	}
	for key := range declared {
		assert.True(t, panel[key], "declared route %s is not a registered panel route", key)
	}

	for _, key := range []string{
		"GET /api/organization/current/members/candidates",
		"GET /api/reconciliation/transactions", "GET /api/reconciliation/transactions/export",
		"GET /api/reconciliation/transactions/monthly-export",
		"GET /api/reconciliation/transactions/customer-bill/expense-log",
		"GET /api/reconciliation/transactions/customer-bill/transactions/export",
		"POST /api/reconciliation/transactions/channel-bill/export/prepare",
		"GET /api/reconciliation/transactions/channel-bill/attempts/:attempt/cost",
		"POST /api/reconciliation/transactions/channel-bill/attempts/:attempt/cost",
		"POST /api/reconciliation/transactions/wallet-refund/quote", "POST /api/reconciliation/transactions/wallet-refund/approve",
		"GET /api/reconciliation/transactions/daily", "POST /api/reconciliation/transactions/daily", "GET /api/reconciliation/transactions/daily/export",
		"GET /api/reseller/self/statements/customers", "GET /api/reseller/self/statements/customers/export",
		"GET /api/reseller/self/statements/procurement", "GET /api/reseller/self/statements/procurement/export",
		"GET /api/billing/self/transactions", "GET /api/billing/self/transactions/export",
		"GET /api/billing/self/wallet", "GET /api/billing/self/wallet/export",
	} {
		rule, ok := middleware.AccessTokenRouteRule(key)
		require.True(t, ok, key)
		assert.Equal(t, "session", rule.Kind(), key)
	}

	permissionRoutes := map[string]authz.Permission{}
	for _, route := range channelPermissionRoutes {
		permissionRoutes[route.method+" "+joinPaths("/api/channel", route.path)] = route.permission
	}
	for key, permission := range accessTokenHelperRoutes {
		permissionRoutes[key] = permission
	}
	for key, permission := range permissionRoutes {
		rule, ok := middleware.AccessTokenRouteRule(key)
		require.True(t, ok, key)
		assert.Equal(t, "scope", rule.Kind(), key)
		assert.Equal(t, service.AccessTokenScopeOf(permission), rule.Scope(), key)
	}
}

func TestDashboardPerfMetricsRequiresAdminReadAccess(t *testing.T) {
	setupRelayRouterTestDB(t)
	require.NoError(t, model.DB.AutoMigrate(&model.UserAccessToken{}, &model.AuditLog{}, &model.PerfMetric{}))
	engine := gin.New()
	SetApiRouter(engine)
	for _, tc := range []struct {
		name, scope string
		role, want  int
	}{
		{"guest", "", 0, http.StatusUnauthorized},
		{"member", "log:read", common.RoleCommonUser, http.StatusForbidden},
		{"admin-profile", "profile:read", common.RoleAdminUser, http.StatusForbidden},
		{"admin-log", "log:read", common.RoleAdminUser, http.StatusOK},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/api/data/perf-metrics/summary", nil)
			if tc.role != 0 {
				user := model.User{Username: tc.name, AffCode: tc.name, Role: tc.role, Group: "default", Status: common.UserStatusEnabled}
				require.NoError(t, model.DB.Create(&user).Error)
				suffix, err := common.GenerateRandomCharsKey(43)
				require.NoError(t, err)
				raw := model.AccessTokenPrefix + suffix
				token := model.UserAccessToken{Name: tc.name, TokenHash: model.AccessTokenFingerprint(raw), TokenHint: model.AccessTokenHint(raw)}
				require.NoError(t, token.SetScopes([]string{tc.scope}))
				require.NoError(t, model.CreateUserAccessToken(user.Id, &token, service.AccessTokenMaxPerUser))
				req.Header.Set("Authorization", "Bearer "+raw)
			}
			recorder := httptest.NewRecorder()
			engine.ServeHTTP(recorder, req)
			assert.Equal(t, tc.want, recorder.Code)
			assert.Contains(t, recorder.Header().Get("Cache-Control"), "no-store")
		})
	}
}

func TestDeploymentDiskPreviewRequiresRootAndOperationsRead(t *testing.T) {
	setupRelayRouterTestDB(t)
	require.NoError(t, model.DB.AutoMigrate(&model.UserAccessToken{}, &model.AuditLog{}))
	engine := gin.New()
	SetApiRouter(engine)
	path := filepath.VolumeName(t.TempDir()) + string(os.PathSeparator)
	endpoint := "/api/performance/deployment_disk?path=" + url.QueryEscape(path)
	for _, tc := range []struct {
		name, scope                     string
		role, previewStatus, saveStatus int
	}{
		{"guest", "", 0, http.StatusUnauthorized, http.StatusUnauthorized},
		{"admin", "option:write", common.RoleAdminUser, http.StatusForbidden, http.StatusForbidden},
		{"admin-reader", "ops:read", common.RoleAdminUser, http.StatusForbidden, http.StatusForbidden},
		{"wrong-scope", "profile:read", common.RoleRootUser, http.StatusForbidden, http.StatusForbidden},
		{"root-reader", "ops:read", common.RoleRootUser, http.StatusOK, http.StatusForbidden},
		{"root-writer", "option:write", common.RoleRootUser, http.StatusForbidden, http.StatusBadRequest},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, endpoint, nil)
			// A valid token with write access reaches the handler's field validation.
			save := httptest.NewRequest(http.MethodPatch, "/api/option/performance", strings.NewReader(`{"options":{"unknown":"1"}}`))
			save.Header.Set("Content-Type", "application/json")
			if tc.role != 0 {
				user := model.User{Username: tc.name, AffCode: tc.name, Role: tc.role, Group: "default", Status: common.UserStatusEnabled}
				require.NoError(t, model.DB.Create(&user).Error)
				suffix, err := common.GenerateRandomCharsKey(43)
				require.NoError(t, err)
				raw := model.AccessTokenPrefix + suffix
				token := model.UserAccessToken{Name: tc.name, TokenHash: model.AccessTokenFingerprint(raw), TokenHint: model.AccessTokenHint(raw)}
				require.NoError(t, token.SetScopes([]string{tc.scope}))
				require.NoError(t, model.CreateUserAccessToken(user.Id, &token, service.AccessTokenMaxPerUser))
				req.Header.Set("Authorization", "Bearer "+raw)
				save.Header.Set("Authorization", "Bearer "+raw)
			}
			recorder := httptest.NewRecorder()
			engine.ServeHTTP(recorder, req)
			assert.Equal(t, tc.previewStatus, recorder.Code, recorder.Body.String())
			if tc.previewStatus == http.StatusOK {
				assert.Contains(t, recorder.Header().Get("Cache-Control"), "no-store")
				assert.Contains(t, recorder.Body.String(), `"total":`)
			}
			recorder = httptest.NewRecorder()
			engine.ServeHTTP(recorder, save)
			assert.Equal(t, tc.saveStatus, recorder.Code, recorder.Body.String())
			if tc.saveStatus == http.StatusBadRequest {
				assert.Contains(t, recorder.Body.String(), `"field":"unknown"`)
			}
		})
	}
}

func TestAccessTokenCatalogCoversEveryPermission(t *testing.T) {
	catalog := service.AccessTokenCatalog(1, common.RoleRootUser)
	scopes := map[string]bool{}
	resources := map[string]int{}
	for _, group := range catalog {
		for _, resource := range group.Resources {
			resources[resource.Resource]++
			for _, action := range resource.Actions {
				scopes[resource.Resource+":"+action.Action] = true
			}
		}
	}
	for _, permission := range authz.AllPermissions() {
		assert.True(t, scopes[service.AccessTokenScopeOf(permission)], "root catalog lacks %s", service.AccessTokenScopeOf(permission))
	}
	for resource, count := range resources {
		assert.Equal(t, 1, count, "resource %s appears in more than one catalog entry", resource)
	}
}

func TestAccessTokenVerificationScopesAreAllListed(t *testing.T) {
	files, err := filepath.Glob("../service/*.go")
	require.NoError(t, err)
	fileSet := token.NewFileSet()
	var scopes []string
	for _, file := range files {
		if strings.HasSuffix(file, "_test.go") {
			continue
		}
		parsed, err := parser.ParseFile(fileSet, file, nil, 0)
		require.NoError(t, err)
		for _, declaration := range parsed.Decls {
			general, ok := declaration.(*ast.GenDecl)
			if !ok || general.Tok != token.CONST {
				continue
			}
			for _, spec := range general.Specs {
				value := spec.(*ast.ValueSpec)
				for i, name := range value.Names {
					if !strings.HasPrefix(name.Name, "VerificationScope") || i >= len(value.Values) {
						continue
					}
					literal, ok := value.Values[i].(*ast.BasicLit)
					require.True(t, ok, name.Name)
					scope, err := strconv.Unquote(literal.Value)
					require.NoError(t, err)
					scopes = append(scopes, scope)
				}
			}
		}
	}
	require.NotEmpty(t, scopes)
	for _, scope := range scopes {
		_, listed := service.AccessTokenVerificationScope(scope)
		assert.True(t, listed, "verification scope %s has no access token rule", scope)
	}
}
