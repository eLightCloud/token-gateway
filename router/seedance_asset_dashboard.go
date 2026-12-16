package router

import (
	"github.com/QuantumNous/new-api/controller"
	"github.com/QuantumNous/new-api/middleware"
	"github.com/gin-gonic/gin"
)

func registerSeedanceDashboardRoutes(api *gin.RouterGroup) {
	assets := api.Group("/seedance/assets", middleware.DisableCache(), middleware.UserAuth(), middleware.SeedanceDashboardSession)
	assets.GET("", controller.ListDashboardSeedanceAssets)
	assets.GET("/keys", controller.DashboardSeedanceKeys)
	assets.GET("/keys/:token_id/models", controller.DashboardSeedanceModels)
	assets.GET("/:asset_id", controller.GetDashboardSeedanceAsset)
	assets.GET("/:asset_id/preview", middleware.DownloadRateLimit(), controller.PreviewDashboardSeedanceAsset)
	assets.Use(middleware.SessionCookieOriginGuard())
	assets.POST("", middleware.UploadRateLimit(), controller.CreateDashboardSeedanceAsset)
	assets.POST("/:asset_id/refresh", controller.SyncDashboardSeedanceAsset)
	assets.POST("/:asset_id/bind", middleware.UserCriticalRateLimit("seedance-bind"), controller.BindDashboardSeedanceAsset)
	assets.PATCH("/:asset_id", controller.SyncDashboardSeedanceAsset)
	assets.DELETE("/:asset_id", controller.SyncDashboardSeedanceAsset)
}
