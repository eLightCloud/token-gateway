package router

import (
	"github.com/QuantumNous/new-api/controller"
	"github.com/QuantumNous/new-api/middleware"
	"github.com/QuantumNous/new-api/model"
	"github.com/gin-gonic/gin"
)

func registerBillingStatementRoutes(api *gin.RouterGroup) {
	platform := api.Group("/reconciliation/transactions", middleware.RootAuth(), middleware.DisableCache())
	platform.GET("", controller.BillingStatementHandler(model.BillingStatementPlatform, false))
	platform.GET("/export", controller.BillingStatementHandler(model.BillingStatementPlatform, true))
	platform.POST("/wallet-refund/quote", controller.PlatformWalletRefundHandler(false))
	platform.POST("/wallet-refund/approve", controller.PlatformWalletRefundHandler(true))
	platform.GET("/daily", controller.BillingDailyPilotRead)
	platform.POST("/daily", controller.BillingDailyPilotBuild)
	platform.GET("/daily/export", controller.BillingDailyPilotExport)
	self := api.Group("/billing/self", middleware.UserAuth(), middleware.DisableCache())
	for path, view := range map[string]string{"/transactions": model.BillingStatementSelf, "/wallet": model.BillingStatementWallet} {
		self.GET(path, controller.BillingStatementHandler(view, false))
		self.GET(path+"/export", controller.BillingStatementHandler(view, true))
	}
	agents := api.Group("/reseller/self/statements", middleware.UserAuth(), middleware.DisableCache())
	for path, view := range map[string]string{"/customers": model.BillingStatementAgent, "/procurement": model.BillingStatementProcurement} {
		agents.GET(path, controller.BillingStatementHandler(view, false))
		agents.GET(path+"/export", controller.BillingStatementHandler(view, true))
	}
}
