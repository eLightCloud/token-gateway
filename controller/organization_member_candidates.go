package controller

import (
	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/gin-gonic/gin"
)

func SearchCurrentOrganizationMemberCandidates(c *gin.Context) {
	current, ok := requireCurrentOrganization(c)
	if !ok || !requireOrganizationManager(c, current.Organization.Id) {
		return
	}
	candidates, err := model.SearchOrganizationMemberCandidates(c.Query("keyword"))
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, candidates)
}
