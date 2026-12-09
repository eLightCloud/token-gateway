package controller

import (
	"net/http"

	"github.com/QuantumNous/new-api/common"
	"github.com/gin-gonic/gin"
)

func GetDeploymentDiskPreview(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	sample, err := common.InspectDeploymentDisk(c.Query("path"))
	if err != nil {
		common.ApiErrorStatus(c, http.StatusBadRequest, err)
		return
	}
	common.ApiSuccess(c, sample)
}
