package middleware

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// The existing auth and rate limit middleware use different error payloads.
// Defer error writes until the public error code has been selected.
type customerQueryWriter struct {
	gin.ResponseWriter
}

func (w *customerQueryWriter) WriteHeaderNow() {
	if w.Status() < 400 {
		w.ResponseWriter.WriteHeaderNow()
	}
}

func (w *customerQueryWriter) Write(data []byte) (int, error) {
	if w.Status() >= 400 {
		return len(data), nil
	}
	return w.ResponseWriter.Write(data)
}
func (w *customerQueryWriter) WriteString(data string) (int, error) {
	if w.Status() >= 400 {
		return len(data), nil
	}
	return w.ResponseWriter.WriteString(data)
}

func CustomerQueryPolicy() gin.HandlerFunc {
	return func(c *gin.Context) {
		switch c.FullPath() {
		case "/api/usage/cost/", "/api/billing/self/balance", "/api/billing/self/summary", "/api/organization/current/billing/usage/summary":
		default:
			c.Next()
			return
		}
		c.Header("Cache-Control", "private, no-store")
		ctx, cancel := context.WithTimeout(c.Request.Context(), 5*time.Second)
		defer cancel()
		c.Request = c.Request.WithContext(ctx)
		original := c.Writer
		c.Writer = &customerQueryWriter{original}
		// Dashboard sessions are never valid for a PAT-only query. Reject
		// them before the normal session lookup, which has its own lifetime.
		if raw, present := authorizationToken(c.GetHeader("Authorization")); present && c.FullPath() != "/api/usage/cost/" {
			if _, internal, err := service.ParseDashboardAccessToken(raw); internal && err == nil {
				c.AbortWithStatus(http.StatusForbidden)
			}
		}
		c.Next()
		c.Writer = original
		if original.Status() < 400 || original.Written() {
			return
		}
		original.Header().Del("Content-Length")
		status := original.Status()
		if ctx.Err() != nil {
			status = http.StatusServiceUnavailable
		}
		code, message := "SERVICE_UNAVAILABLE", "Query temporarily unavailable."
		switch status {
		case http.StatusBadRequest:
			code, message = "INVALID_ARGUMENT", "Invalid query parameters."
		case http.StatusUnauthorized:
			code, message = "INVALID_CREDENTIAL", "Invalid or expired credential."
		case http.StatusForbidden:
			code, message = "ACCESS_DENIED", "Access denied."
		case http.StatusTooManyRequests:
			code, message = "RATE_LIMITED", "Too many requests."
		default:
			status = http.StatusServiceUnavailable
		}
		c.JSON(status, gin.H{"success": false, "code": code, "message": message})
	}
}

func RequireCustomerQueryPAT() gin.HandlerFunc {
	return func(c *gin.Context) {
		credentials := strings.Fields(c.GetHeader("Authorization"))
		if len(c.Request.Header.Values("Authorization")) != 1 || len(credentials) != 2 || !strings.EqualFold(credentials[0], "Bearer") {
			c.AbortWithStatus(http.StatusUnauthorized)
			return
		}
		if c.GetInt("access_token_id") <= 0 || c.GetBool("access_token_legacy") {
			c.AbortWithStatus(http.StatusForbidden)
			return
		}
		c.Next()
	}
}

func RequireOrganizationSummaryGrant() gin.HandlerFunc {
	return func(c *gin.Context) {
		binding, err := model.OrganizationSummaryBinding(model.DB.WithContext(c.Request.Context()), c.GetInt("id"))
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.AbortWithStatus(http.StatusForbidden)
			return
		}
		if err != nil {
			c.AbortWithStatus(http.StatusServiceUnavailable)
			return
		}
		lookup := requestAccessTokenLookup(c)
		if lookup == nil || lookup.token == nil || !lookup.token.HasOrganizationSummaryBinding(binding) {
			c.AbortWithStatus(http.StatusForbidden)
			return
		}
		setAccessTokenAuditParam(c, "organization_id", binding.OrganizationID)
		c.Set("customer_summary_organization_id", binding.OrganizationID)
		c.Next()
	}
}

func RecordSummaryDate(c *gin.Context, date string) {
	setAccessTokenAuditParam(c, "date", date)
}

func CustomerQueryToken(c *gin.Context) *model.Token {
	value, _ := c.Get("customer_query_token")
	token, _ := value.(*model.Token)
	return token
}

func validUsageKey(token *model.Token) bool {
	return token != nil && (token.Status == common.TokenStatusEnabled || token.Status == common.TokenStatusExhausted) && (token.ExpiredTime == -1 || token.ExpiredTime > common.GetTimestamp())
}
