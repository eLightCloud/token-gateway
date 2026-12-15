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
	platform.GET("/overview", controller.PlatformBillOverview)
	platform.GET("/monthly-export", controller.ExportMonthlyBill)
	platform.GET("/customer-bill", controller.PlatformCustomerBill)
	platform.GET("/customer-bill/customers", controller.PlatformCustomerBillDirectory)
	platform.GET("/customer-bill/history", controller.PlatformCustomerBillHistory)
	platform.GET("/customer-bill/expense-log", controller.PlatformCustomerBillExpenseLog)
	platform.GET("/customer-bill/export", controller.ExportPlatformCustomerBill)
	platform.POST("/customer-bill/issue", controller.IssuePlatformCustomerBill)
	platform.GET("/customer-bill/transactions/export", controller.ExportPlatformCustomerBillTransactions)
	platform.GET("/channel-bill", controller.PlatformChannelBill)
	platform.GET("/channel-bill/catalog", controller.PlatformChannelBillCatalog)
	platform.GET("/channel-bill/history", controller.PlatformChannelBillHistory)
	platform.GET("/channel-bill/attempts/:attempt/cost", controller.PlatformChannelBillCostHistory)
	platform.POST("/channel-bill/attempts/:attempt/cost", controller.SavePlatformChannelBillCost)
	platform.GET("/channel-bill/export", controller.ExportPlatformChannelBill)
	platform.POST("/channel-bill/export/prepare", controller.PreparePlatformChannelBillExport)
	platform.GET("/agent-settlement", controller.PlatformAgentBillingStatementHandler(false))
	platform.GET("/agent-settlement/export", controller.PlatformAgentBillingStatementHandler(true))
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
