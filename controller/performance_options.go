package controller

import (
	"net/http"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/gin-gonic/gin"
)

func UpdatePerformanceOptions(c *gin.Context) {
	var request struct {
		Options map[string]string `json:"options"`
	}
	if err := common.DecodeJson(c.Request.Body, &request); err != nil || len(request.Options) == 0 {
		common.ApiErrorStatus(c, http.StatusBadRequest, common.NewMessage("Invalid parameters"))
		return
	}
	field, err := model.UpdatePerformanceOptions(request.Options)
	if err != nil {
		if field != "" {
			common.ApiErrorStatus(c, http.StatusBadRequest, err, gin.H{"field": field})
		} else {
			common.ApiError(c, err)
		}
		return
	}
	common.ApiSuccess(c, nil)
}
