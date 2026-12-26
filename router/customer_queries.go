package router

import (
	"github.com/QuantumNous/new-api/controller"
	"github.com/QuantumNous/new-api/middleware"
	"github.com/gin-gonic/gin"
)

func registerCustomerQueries(api *gin.RouterGroup) {
	api.GET("/usage/cost/", middleware.CORS(), middleware.TokenAuthReadOnly(), middleware.UserCriticalRateLimit("customer-key-usage"), controller.GetUsageCost)
	personal := api.Group("/billing/self", middleware.UserAuth(), middleware.RequireCustomerQueryPAT(), middleware.UserCriticalRateLimit("customer-query"))
	personal.GET("/balance", controller.GetPersonalBalance)
	personal.GET("/summary", controller.GetDailySummary)
	api.GET("/organization/current/billing/usage/summary", middleware.UserAuth(), middleware.RequireCustomerQueryPAT(), middleware.UserCriticalRateLimit("customer-query"), middleware.RequireOrganizationSummaryGrant(), controller.GetDailySummary)
}
