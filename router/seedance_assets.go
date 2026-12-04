package router

import (
	"github.com/QuantumNous/new-api/controller"
	"github.com/QuantumNous/new-api/middleware"
	"github.com/gin-gonic/gin"
)

func setSeedanceAssetRouter(router *gin.Engine) {
	g := router.Group("/v1/seedance/assets", middleware.RouteTag("relay"), middleware.TokenAuth())
	g.POST("", controller.SeedanceUserAssets)
	g.GET("", controller.SeedanceUserAssets)
	g.GET("/:asset_id", controller.SeedanceUserAssets)
	g.PATCH("/:asset_id", controller.SeedanceUserAssets)
	g.DELETE("/:asset_id", controller.SeedanceUserAssets)
}
