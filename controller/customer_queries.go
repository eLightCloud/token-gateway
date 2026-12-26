package controller

import (
	"context"
	"errors"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/middleware"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func GetUsageCost(c *gin.Context) {
	token := middleware.CustomerQueryToken(c)
	if token == nil {
		c.AbortWithStatus(http.StatusUnauthorized)
		return
	}
	if c.Request.URL.RawQuery != "" {
		c.AbortWithStatus(http.StatusBadRequest)
		return
	}
	formatter, err := service.NewUSDBillingExportAmountFormatter(8)
	if err != nil {
		c.AbortWithStatus(http.StatusServiceUnavailable)
		return
	}
	expires := token.ExpiredTime
	if expires == -1 {
		expires = 0
	}
	key := gin.H{"unlimited": token.UnlimitedQuota, "limit": nil, "remaining": nil, "used": formatter.Amount(token.UsedQuota), "expires_at": expires}
	if !token.UnlimitedQuota {
		used, remaining := token.UsedQuota, token.RemainQuota
		if (remaining > 0 && used > math.MaxInt64-remaining) || (remaining < 0 && used < math.MinInt64-remaining) {
			c.AbortWithStatus(http.StatusServiceUnavailable)
			return
		}
		key["limit"] = formatter.Amount(used + remaining)
		key["remaining"] = formatter.Amount(remaining)
	}
	data := gin.H{"key": key, "currency": formatter.Currency}
	if token.AllowUserQuotaQuery && !readCustomerWallet(c, formatter, data, true) {
		return
	}
	if c.Request.Context().Err() != nil {
		c.AbortWithStatus(http.StatusServiceUnavailable)
		return
	}
	data["observed_at"] = time.Now().In(common.BeijingBillingLocation).Format(time.RFC3339)
	common.ApiSuccess(c, data)
}

func GetPersonalBalance(c *gin.Context) {
	if c.Request.URL.RawQuery != "" {
		c.AbortWithStatus(http.StatusBadRequest)
		return
	}
	formatter, err := service.NewUSDBillingExportAmountFormatter(8)
	if err != nil {
		c.AbortWithStatus(http.StatusServiceUnavailable)
		return
	}
	data := gin.H{"currency": formatter.Currency}
	if !readCustomerWallet(c, formatter, data, false) {
		return
	}
	if c.Request.Context().Err() != nil {
		c.AbortWithStatus(http.StatusServiceUnavailable)
		return
	}
	data["observed_at"] = time.Now().In(common.BeijingBillingLocation).Format(time.RFC3339)
	common.ApiSuccess(c, data)
}

// Use the live wallet when Redis holds pending reservations. A missing
// account must fail the query rather than look like a zero balance.
func readCustomerWallet(c *gin.Context, formatter service.BillingExportAmountFormatter, data gin.H, includeUsage bool) bool {
	var user model.User
	fields := []string{"id", "status", "quota"}
	if includeUsage {
		fields = append(fields, "used_quota")
	}
	err := model.DB.WithContext(c.Request.Context()).Select(fields).First(&user, c.GetInt("id")).Error
	if errors.Is(err, gorm.ErrRecordNotFound) || (err == nil && user.Status != common.UserStatusEnabled) {
		c.AbortWithStatus(http.StatusUnauthorized)
		return false
	}
	if err != nil {
		c.AbortWithStatus(http.StatusServiceUnavailable)
		return false
	}
	if common.RedisEnabled {
		wallet, err := model.GetUserCacheWithContext(c.Request.Context(), user.Id)
		if err != nil {
			c.AbortWithStatus(http.StatusServiceUnavailable)
			return false
		}
		user.Quota = wallet.Quota
	}
	if includeUsage {
		data["account"] = gin.H{"balance": formatter.Amount(user.Quota), "used": formatter.Amount(user.UsedQuota)}
	} else {
		data["balance"] = formatter.Amount(user.Quota)
	}
	return true
}

type summaryQuery struct {
	userID, organizationID int
	date                   string
}

type summaryResult struct {
	status, amount string
}

func GetDailySummary(c *gin.Context) {
	// Report sources are still changing. No report work is initiated by a GET.
	serveDailySummary(c, func(context.Context, summaryQuery) (summaryResult, error) {
		return summaryResult{status: "unavailable"}, nil
	})
}

func serveDailySummary(c *gin.Context, read func(context.Context, summaryQuery) (summaryResult, error)) {
	params, err := url.ParseQuery(c.Request.URL.RawQuery)
	if err != nil || len(params) != 1 || len(params["date"]) != 1 {
		c.AbortWithStatus(http.StatusBadRequest)
		return
	}
	date := params.Get("date")
	day, err := time.ParseInLocation(time.DateOnly, date, common.BeijingBillingLocation)
	if err != nil || day.Year() < 1 || day.Format(time.DateOnly) != date || day.AddDate(0, 0, 1).After(time.Now()) {
		c.AbortWithStatus(http.StatusBadRequest)
		return
	}
	query := summaryQuery{userID: c.GetInt("id"), date: date}
	if c.FullPath() == "/api/organization/current/billing/usage/summary" {
		query.organizationID = c.GetInt("customer_summary_organization_id")
		if query.organizationID <= 0 {
			c.AbortWithStatus(http.StatusForbidden)
			return
		}
	}
	if query.userID <= 0 {
		c.AbortWithStatus(http.StatusUnauthorized)
		return
	}
	middleware.RecordSummaryDate(c, date)
	ctx := c.Request.Context()
	result, err := read(ctx, query)
	if err != nil || ctx.Err() != nil {
		c.AbortWithStatus(http.StatusServiceUnavailable)
		return
	}
	respondDailySummary(c, date, result.status, result.amount)
}

var dailyUSD = regexp.MustCompile(`^(0|[1-9][0-9]*)\.[0-9]{8}$`)

func respondDailySummary(c *gin.Context, date, status, amount string) {
	data := gin.H{"date": date, "status": status}
	switch status {
	case "ready":
		if !dailyUSD.MatchString(amount) {
			c.AbortWithStatus(http.StatusServiceUnavailable)
			return
		}
		data["currency"] = "USD"
		data["amount"] = amount
	case "not_ready", "unavailable":
	default:
		c.AbortWithStatus(http.StatusServiceUnavailable)
		return
	}
	common.ApiSuccess(c, data)
}
