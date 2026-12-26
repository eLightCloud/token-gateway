package controller

import (
	"context"
	"errors"
	"math"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/middleware"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
	"github.com/go-redis/redis/v8"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestCustomerQueries(t *testing.T) {
	for _, tc := range []struct{ kind, env string }{{"sqlite", ""}, {"mysql", "AUDIT_MYSQL_DSN"}, {"postgres", "AUDIT_POSTGRES_DSN"}} {
		t.Run(tc.kind, func(t *testing.T) {
			dsn := os.Getenv(tc.env)
			if tc.env != "" && dsn == "" {
				t.Skip(tc.env + " is not configured")
			}
			checkCustomerQueries(t, tc.kind, dsn)
		})
	}
}

func checkCustomerQueries(t *testing.T, kind, dsn string) {
	user, legacy := setupAccessTokenAudit(t)
	oldUnit := common.QuotaPerUnit
	t.Cleanup(func() { common.QuotaPerUnit = oldUnit })
	common.QuotaPerUnit = 500000
	db := model.DB
	if dsn != "" {
		db, _ = newAuditTestDatabase(t, kind, dsn)
		common.SetDatabaseTypes(common.DatabaseType(kind), common.DatabaseType(kind))
		model.DB, model.LOG_DB = db, db
		require.NoError(t, db.AutoMigrate(&model.User{}, &model.UserSession{}, &model.UserAccessToken{}, &model.AuditLog{}))
		user.Id = 0
		require.NoError(t, db.Create(user).Error)
	}
	require.NoError(t, db.AutoMigrate(&model.Token{}, &model.Organization{}, &model.OrganizationMember{}))
	require.NoError(t, db.Model(user).Updates(map[string]any{"quota": 50000000, "used_quota": 40000000, "role": common.RoleCommonUser}).Error)
	const cost = "/api/usage/cost/"
	const balance = "/api/billing/self/balance"
	const personal = "/api/billing/self/summary"
	const org = "/api/organization/current/billing/usage/summary"
	const date = "?date=2026-11-30"
	router := gin.New()
	router.Use(middleware.CustomerQueryPolicy(), middleware.AccessTokenAudit())
	router.GET(cost, middleware.TokenAuthReadOnly(), GetUsageCost)
	router.GET("/api/usage/token/", middleware.TokenAuthReadOnly(), GetTokenUsage)
	router.GET(balance, middleware.UserAuth(), middleware.RequireCustomerQueryPAT(), GetPersonalBalance)
	router.GET(personal, middleware.UserAuth(), middleware.RequireCustomerQueryPAT(), GetDailySummary)
	orgReader := GetDailySummary
	router.GET(org, middleware.UserAuth(), middleware.RequireCustomerQueryPAT(), middleware.RequireOrganizationSummaryGrant(), func(c *gin.Context) {
		orgReader(c)
	})
	router.GET("/api/user/self", middleware.UserAuth(), GetSelf)
	router.GET("/api/billing/self/wallet", middleware.UserAuth(), func(c *gin.Context) { t.Error("unexpected wallet access") })
	query := func(path, credential string, status int) map[string]any {
		t.Helper()
		res := accessTokenRequest(router, http.MethodGet, path, credential, "", "")
		require.Equal(t, status, res.Code, res.Body.String())
		if path != "/api/user/self" && path != "/api/billing/self/wallet" {
			require.Contains(t, res.Header().Get("Cache-Control"), "no-store")
		}
		var payload map[string]any
		require.NoError(t, common.Unmarshal(res.Body.Bytes(), &payload))
		require.Equal(t, status == 200, payload["success"])
		if status != 200 {
			if path != "/api/user/self" && path != "/api/billing/self/wallet" {
				require.Equal(t, map[int]string{400: "INVALID_ARGUMENT", 401: "INVALID_CREDENTIAL", 403: "ACCESS_DENIED", 503: "SERVICE_UNAVAILABLE"}[status], payload["code"])
			}
			require.NotContains(t, payload, "data")
			return nil
		}
		data := payload["data"].(map[string]any)
		if stamp, ok := data["observed_at"]; ok {
			_, err := time.Parse(time.RFC3339, stamp.(string))
			require.NoError(t, err)
			delete(data, "observed_at")
		}
		return data
	}
	key := seedToken(t, db, user.Id, "query", "costtest")
	// A legacy key containing a hyphen must be checked as one credential,
	// including its own IP restriction and wallet disclosure setting.
	otherKey := seedToken(t, db, user.Id, "restricted", "costtest-restricted")
	require.NoError(t, db.Model(otherKey).Updates(map[string]any{"allow_ips": "198.51.100.1", "allow_user_quota_query": true}).Error)
	for _, path := range []string{cost, "/api/usage/token/"} {
		res := accessTokenRequest(router, http.MethodGet, path, "sk-costtest-restricted", "", "")
		require.Equal(t, http.StatusForbidden, res.Code)
		require.NotContains(t, res.Body.String(), "balance")
		require.NotContains(t, res.Body.String(), "user_quota")
		res = accessTokenRequest(router, http.MethodGet, path, "sk-costtest-unknown", "", "")
		require.Equal(t, http.StatusUnauthorized, res.Code)
	}
	for _, header := range []string{"sk-costtest", "Basic sk-costtest", "Bearer sk-costtest other"} {
		req := httptest.NewRequest(http.MethodGet, cost, nil)
		req.Header.Set("Authorization", header)
		res := httptest.NewRecorder()
		router.ServeHTTP(res, req)
		require.Equal(t, http.StatusUnauthorized, res.Code)
	}
	require.NoError(t, db.Model(key).Updates(map[string]any{"unlimited_quota": false, "used_quota": 6250000, "remain_quota": 18750000, "allow_user_quota_query": true}).Error)
	require.NoError(t, db.Model(otherKey).Update("allow_ips", "").Error)
	require.True(t, query(cost, "sk-costtest-restricted", 200)["key"].(map[string]any)["unlimited"].(bool))
	money := query(cost, "sk-costtest", 200)
	require.Equal(t, map[string]any{"currency": "USD", "key": map[string]any{"limit": "50.00000000", "used": "12.50000000", "remaining": "37.50000000", "unlimited": false, "expires_at": float64(0)}, "account": map[string]any{"balance": "100.00000000", "used": "80.00000000"}}, money)
	require.NoError(t, model.DecreaseTokenQuotaDirect(key.Id, key.Key, 1))
	reserved := query(cost, "sk-costtest", 200)["key"].(map[string]any)
	require.Equal(t, "12.50000200", reserved["used"])
	require.Equal(t, "37.49999800", reserved["remaining"])
	require.Equal(t, "50.00000000", reserved["limit"])
	require.NoError(t, model.IncreaseTokenQuotaDirect(key.Id, key.Key, 1))
	require.Equal(t, money, query(cost, "sk-costtest", 200))
	require.NoError(t, db.Model(key).Updates(map[string]any{"unlimited_quota": true, "allow_user_quota_query": false}).Error)
	money = query(cost, "sk-costtest", 200)
	require.NotContains(t, money, "account")
	require.Nil(t, money["key"].(map[string]any)["limit"])
	require.Nil(t, money["key"].(map[string]any)["remaining"])
	require.NoError(t, db.Model(key).Update("allow_ips", "198.51.100.1").Error)
	query(cost, "sk-costtest", 403)
	require.NoError(t, db.Model(key).Update("allow_ips", "").Error)
	require.NoError(t, db.Model(key).Updates(map[string]any{"unlimited_quota": false, "remain_quota": 0, "used_quota": 0}).Error)
	require.Equal(t, "0.00000000", query(cost, "sk-costtest", 200)["key"].(map[string]any)["remaining"])
	require.NoError(t, db.Model(key).Updates(map[string]any{"remain_quota": 9007199254740993, "used_quota": 1}).Error)
	require.Equal(t, "18014398509.48198600", query(cost, "sk-costtest", 200)["key"].(map[string]any)["remaining"])
	require.NoError(t, db.Model(key).Update("status", common.TokenStatusDisabled).Error)
	query(cost, "sk-costtest", 401)
	require.NoError(t, db.Model(key).Updates(map[string]any{"unlimited_quota": false, "remain_quota": -1, "status": common.TokenStatusExhausted}).Error)
	require.Equal(t, "-0.00000200", query(cost, "sk-costtest", 200)["key"].(map[string]any)["remaining"])
	query(cost+date, "sk-costtest", 400)
	require.NoError(t, db.Model(key).Update("remain_quota", math.MaxInt64).Error)
	query(cost, "sk-costtest", 503)
	require.NoError(t, db.Model(key).Update("expired_time", time.Now().Unix()).Error)
	query(cost, "sk-costtest", 401)
	require.NoError(t, db.Delete(otherKey).Error)
	query(cost, "sk-costtest-restricted", 401)
	pat, token := createScopedAccessToken(t, user.Id, 0, "balance:read")
	for _, tc := range []struct{ path, table, credential string }{
		{balance, "user_access_tokens", pat},
		{cost, "tokens", "sk-costtest"},
		{balance, "users", pat},
	} {
		t.Run("cancel during "+tc.table+" lookup", func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			const callback = "test:cancel-credential-query"
			interrupted := false
			require.NoError(t, db.Callback().Query().Before("gorm:query").Register(callback, func(tx *gorm.DB) {
				if tx.Statement.Table != tc.table || interrupted {
					return
				}
				interrupted = true
				deadline, limited := tx.Statement.Context.Deadline()
				require.True(t, limited)
				require.LessOrEqual(t, time.Until(deadline), 5*time.Second)
				cancel()
				require.ErrorIs(t, tx.Statement.Context.Err(), context.Canceled)
			}))
			t.Cleanup(func() { require.NoError(t, db.Callback().Query().Remove(callback)) })
			req := httptest.NewRequestWithContext(ctx, http.MethodGet, tc.path, nil)
			req.Header.Set("Authorization", "Bearer "+tc.credential)
			res := httptest.NewRecorder()
			router.ServeHTTP(res, req)
			require.True(t, interrupted)
			require.Equal(t, http.StatusServiceUnavailable, res.Code, res.Body.String())
			require.JSONEq(t, `{"success":false,"code":"SERVICE_UNAVAILABLE","message":"Query temporarily unavailable."}`, res.Body.String())
		})
	}
	for _, tc := range []struct{ path, credential string }{{balance, pat}, {cost, "sk-costtest"}} {
		t.Run("cancel Redis lookup "+tc.path, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			oldClient, enabled := common.RDB, common.RedisEnabled
			var dialContext context.Context
			client := redis.NewClient(&redis.Options{MaxRetries: -1, Dialer: func(dialCtx context.Context, network, address string) (net.Conn, error) {
				dialContext = dialCtx
				cancel()
				return nil, context.Canceled
			}})
			common.RDB, common.RedisEnabled = client, true
			t.Cleanup(func() {
				common.RDB, common.RedisEnabled = oldClient, enabled
				require.NoError(t, client.Close())
			})
			req := httptest.NewRequestWithContext(ctx, http.MethodGet, tc.path, nil)
			req.Header.Set("Authorization", "Bearer "+tc.credential)
			res := httptest.NewRecorder()
			router.ServeHTTP(res, req)
			require.NotNil(t, dialContext)
			require.ErrorIs(t, dialContext.Err(), context.Canceled)
			require.Equal(t, http.StatusServiceUnavailable, res.Code, res.Body.String())
			require.NotContains(t, res.Body.String(), tc.credential)
		})
	}
	for _, headers := range [][]string{{pat}, {"Bearer " + pat, "Bearer " + legacy}} {
		req := httptest.NewRequest(http.MethodGet, balance, nil)
		req.Header["Authorization"] = headers
		res := httptest.NewRecorder()
		router.ServeHTTP(res, req)
		require.Equal(t, http.StatusUnauthorized, res.Code)
		require.NotContains(t, res.Body.String(), pat)
	}
	require.Equal(t, map[string]any{"currency": "USD", "balance": "100.00000000"}, query(balance, pat, 200))
	require.NoError(t, db.Model(user).Update("quota", -500000).Error)
	require.Equal(t, "-1.00000000", query(balance, pat, 200)["balance"])
	common.QuotaPerUnit = 0
	query(balance, pat, 503)
	common.QuotaPerUnit = 500000
	query(balance+"?user_id=5", pat, 400)
	another := model.User{Username: "separate-wallet", Password: "placeholder", Role: common.RoleCommonUser, Status: common.UserStatusEnabled, Group: "default", AffCode: "separate-wallet", Quota: 125000}
	require.NoError(t, db.Create(&another).Error)
	otherPAT, _ := createScopedAccessToken(t, another.Id, 0, "balance:read")
	require.Equal(t, "0.25000000", query(balance, otherPAT, 200)["balance"])
	require.Equal(t, "-1.00000000", query(balance, pat, 200)["balance"])
	require.NoError(t, db.Model(&another).Update("status", common.UserStatusDisabled).Error)
	query(balance, otherPAT, 401)
	query(personal+date, pat, 403)
	query(balance, legacy, 403)
	query(balance, "sk-costtest", 401)
	query(cost, pat, 401)
	_, session := createAccessTokenTestSession(t, user.Id, "customer-query")
	query(balance, session, 403)
	expired, _ := createScopedAccessToken(t, user.Id, time.Now().Unix()-10, "balance:read")
	query(balance, expired, 401)
	_, err := model.DeleteUserAccessToken(user.Id, token.Id)
	require.NoError(t, err)
	query(balance, pat, 401)
	summary, _ := createScopedAccessToken(t, user.Id, 0, "billing_summary:read")
	query(balance, summary, 403)
	query(org+date, summary, 403)
	query("/api/user/self", summary, 403)
	query("/api/billing/self/wallet", summary, 403)
	for _, bad := range []string{"", "?date=2026-02-30", "?date=2026-1-2", "?date=9999-12-31", date + "&date=2026-11-30", date + "&user_id=1", date + "&detail=true", date + "&organization_id=3", "?date=" + time.Now().In(common.BeijingBillingLocation).Format(time.DateOnly)} {
		query(personal+bad, summary, 400)
	}
	expected := map[string]any{"date": "2026-11-30", "status": "unavailable"}
	require.Equal(t, expected, query(personal+date, summary, 200))
	organization := model.Organization{Name: "test", Status: model.OrganizationStatusEnabled}
	require.NoError(t, db.Create(&organization).Error)
	member := model.OrganizationMember{UserId: user.Id, OrganizationId: organization.Id, Role: model.OrganizationRoleMember}
	require.NoError(t, db.Create(&member).Error)
	_, err = service.NormalizeAccessTokenScopes(user.Id, common.RoleCommonUser, []string{model.OrganizationSummaryScope})
	require.ErrorIs(t, err, service.ErrAccessTokenScopeForbidden)
	require.NoError(t, db.Model(&member).Update("role", model.OrganizationRoleAdmin).Error)
	_, err = service.NormalizeAccessTokenScopes(user.Id, common.RoleCommonUser, []string{model.OrganizationSummaryScope})
	require.NoError(t, err)
	grant, record := createScopedAccessToken(t, user.Id, 0, model.OrganizationSummaryScope)
	require.Equal(t, expected, query(org+date, grant, 200))
	var audit model.AuditLog
	require.NoError(t, db.Where("token_ref = ?", record.TokenHash).Order("id desc").First(&audit).Error)
	require.NotNil(t, audit.Other.Op)
	params, err := common.Marshal(audit.Other.Op.Params)
	require.NoError(t, err)
	require.Contains(t, string(params), `"date":"2026-11-30"`)
	require.NotContains(t, string(params), grant)
	require.Contains(t, audit.Other.Op.Params, "organization_id")
	orgReader = func(c *gin.Context) {
		serveDailySummary(c, func(ctx context.Context, input summaryQuery) (summaryResult, error) {
			require.Equal(t, summaryQuery{userID: user.Id, organizationID: organization.Id, date: "2026-11-30"}, input)
			_, limited := ctx.Deadline()
			require.True(t, limited)
			return summaryResult{}, errors.New("private report failure")
		})
	}
	res := accessTokenRequest(router, http.MethodGet, org+date, grant, "", "")
	require.Equal(t, http.StatusServiceUnavailable, res.Code)
	require.NotContains(t, res.Body.String(), "private report failure")
	orgReader = GetDailySummary
	query(org+date+"&organization_id=1", grant, 400)
	query(personal+date, grant, 403)
	require.NoError(t, db.Model(&organization).Update("status", model.OrganizationStatusDisabled).Error)
	query(org+date, grant, 403)
	require.NoError(t, db.Model(&organization).Update("status", model.OrganizationStatusEnabled).Error)
	otherOrg := model.Organization{Name: "another organization", Status: model.OrganizationStatusEnabled}
	require.NoError(t, db.Create(&otherOrg).Error)
	require.NoError(t, db.Model(&member).Update("organization_id", otherOrg.Id).Error)
	query(org+date, grant, 403)
	require.NoError(t, db.Model(&member).Update("organization_id", organization.Id).Error)
	require.NoError(t, db.Model(&member).Update("left_at", 1).Error)
	query(org+date, grant, 403)
	member.Id = 0
	member.LeftAt = 0
	require.NoError(t, db.Create(&member).Error)
	query(org+date, grant, 403)
	_, err = model.UpdateUserAccessToken(user.Id, record.Id, "changed", []string{model.OrganizationSummaryScope})
	require.ErrorIs(t, err, model.ErrOrganizationSummaryGrant)
	other := model.OrganizationMember{UserId: user.Id + 100, OrganizationId: organization.Id, Role: model.OrganizationRoleAdmin}
	require.NoError(t, db.Create(&other).Error)
	newGrant, _ := createScopedAccessToken(t, user.Id, 0, model.OrganizationSummaryScope, "balance:read")
	require.Equal(t, expected, query(org+date, newGrant, 200))
	_, err = model.UpdateOrganizationMemberRole(organization.Id, user.Id, model.OrganizationRoleMember)
	require.NoError(t, err)
	_, err = model.UpdateOrganizationMemberRole(organization.Id, user.Id, model.OrganizationRoleAdmin)
	require.NoError(t, err)
	query(org+date, newGrant, 403)
	query(balance, newGrant, 200)
	require.False(t, db.Migrator().HasTable(&model.OrganizationUsageSnapshot{}))
}

func TestCustomerQueryRateLimit(t *testing.T) {
	router := gin.New()
	router.Use(middleware.CustomerQueryPolicy())
	router.GET("/api/usage/cost/", func(c *gin.Context) {
		c.Header("Retry-After", "30")
		c.AbortWithStatus(http.StatusTooManyRequests)
	})
	res := httptest.NewRecorder()
	router.ServeHTTP(res, httptest.NewRequest(http.MethodGet, "/api/usage/cost/", nil))
	require.Equal(t, 429, res.Code)
	require.Equal(t, "30", res.Header().Get("Retry-After"))
	require.JSONEq(t, `{"success":false,"code":"RATE_LIMITED","message":"Too many requests."}`, res.Body.String())
}

func TestCustomerDailySummaryContract(t *testing.T) {
	for _, tc := range []struct {
		status, amount, expected string
		httpStatus               int
	}{
		{"ready", "0.00000000", `{"success":true,"message":"","data":{"date":"2026-11-30","status":"ready","currency":"USD","amount":"0.00000000"}}`, 200},
		{"not_ready", "1.00000000", `{"success":true,"message":"","data":{"date":"2026-11-30","status":"not_ready"}}`, 200},
		{"unavailable", "", `{"success":true,"message":"","data":{"date":"2026-11-30","status":"unavailable"}}`, 200},
		{"ready", "", "", 503}, {"ready", "-1.00000000", "", 503}, {"unknown", "", "", 503},
	} {
		res := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(res)
		respondDailySummary(c, "2026-11-30", tc.status, tc.amount)
		require.Equal(t, tc.httpStatus, res.Code)
		if tc.expected != "" {
			require.JSONEq(t, tc.expected, res.Body.String())
		}
	}
}
