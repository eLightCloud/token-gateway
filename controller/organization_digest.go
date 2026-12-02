package controller

import (
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/gin-gonic/gin"
)

func UpdateOrganizationDigest(c *gin.Context) {
	var settings model.OrganizationDigestSettings
	if err := c.ShouldBindJSON(&settings); err != nil {
		common.ApiErrorT(c, "Invalid notification settings")
		return
	}
	settings.Recipient = strings.TrimSpace(settings.Recipient)
	if err := model.SaveOrganizationDigestSettings(c.Request.Context(), settings); err != nil {
		common.ApiError(c, err)
		return
	}
	recordManageAudit(c, "organization.digest.update", map[string]any{"enabled": settings.Enabled, "send_at": settings.SendAt})
	common.ApiSuccess(c, settings)
}
