package controller

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// The admin summary intentionally contains no account credentials or group ID.
func ChannelSeedanceAssets(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id < 1 {
		common.ApiErrorStatus(c, http.StatusBadRequest, common.NewMessage("Invalid channel ID"))
		return
	}
	if len(c.Request.URL.Query()) != 0 || c.Request.ContentLength != 0 {
		common.ApiErrorStatus(c, http.StatusBadRequest, common.NewMessage("Invalid request"))
		return
	}
	var status *service.SeedanceAssetChannelStatus
	message := "Unable to read Seedance asset channel"
	if c.Request.Method == http.MethodPost {
		message = "Seedance asset initialization failed"
		status, err = service.RetrySeedanceAssetChannel(c.Request.Context(), id)
		recordManageAudit(c, "seedance.asset_channel.retry", map[string]any{"channel_id": id, "success": err == nil})
	} else {
		status, err = service.InspectSeedanceAssetChannel(c.Request.Context(), id)
	}
	if err != nil {
		code, key := service.SeedanceAssetErrorDetails(err)
		switch {
		case errors.Is(err, gorm.ErrRecordNotFound):
			code = http.StatusNotFound
		case key == "":
			code = http.StatusInternalServerError
		}
		common.ApiErrorStatus(c, code, common.NewMessage(message))
		return
	}
	common.ApiSuccess(c, status)
}
