package router

import (
	"github.com/QuantumNous/new-api/controller"
	"github.com/QuantumNous/new-api/middleware"
	"github.com/gin-gonic/gin"
)

func setFailureReportRouter(api *gin.RouterGroup) {
	api.GET("/failure-reports/:id", middleware.RootAuth(), controller.GetFailureReport)
}
