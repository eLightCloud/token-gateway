package controller

import (
	"strconv"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/gin-gonic/gin"
)

// Identity metadata is added only to administrative list DTOs.
type resellerAdminUserView struct {
	*model.User
	ResellerKind     string `json:"reseller_kind"`
	AgentUserID      int    `json:"agent_user_id,omitempty"`
	OrganizationName string `json:"organization_name,omitempty"`
}

func writeResellerAdminUserPage(c *gin.Context, page *common.PageInfo, users []*model.User, total int64) {
	// The user:read token scope does not grant access to organization members.
	var organizations map[int]string
	if !c.GetBool("use_access_token") {
		var err error
		organizations, err = model.CurrentOrganizationNames(c.Request.Context(), users)
		if err != nil {
			common.ApiError(c, err)
			return
		}
	}
	views := make([]resellerAdminUserView, len(users))
	for i, user := range users {
		views[i] = resellerAdminUserView{
			User: user, ResellerKind: user.ResellerKind, OrganizationName: organizations[user.Id],
		}
		if user.ResellerKind == "agent_customer" {
			identity, err := model.GetResellerIdentity(model.DB, user.Id)
			if err != nil {
				resellerResponse(c, nil, err)
				return
			}
			if identity == nil {
				resellerResponse(c, nil, model.ErrResellerConflict)
				return
			}
			views[i].AgentUserID = identity.AgentUserID
		}
	}
	page.SetTotal(int(total))
	page.SetItems(views)
	common.ApiSuccess(c, page)
}

func serveResellerAdministrativeUsers(c *gin.Context) bool {
	organizationID := c.Query("organization_id")
	if c.Query("reseller_kind") == "" && c.Query("agent_id") == "" && organizationID == "" {
		return false
	}
	filter := model.ResellerAdminUserFilter{
		Kind: c.Query("reseller_kind"), Keyword: c.Query("keyword"), Group: c.Query("group"),
		Role: c.Query("role"), Status: c.Query("status"),
	}
	if organizationID != "" {
		// Even a filtered total would reveal membership to a user:read token.
		if c.GetBool("use_access_token") {
			resellerResponse(c, nil, model.ErrResellerForbidden)
			return true
		}
		id, err := strconv.Atoi(organizationID)
		if err != nil || id < 0 || strconv.Itoa(id) != organizationID {
			resellerResponse(c, nil, model.ErrResellerInvalid)
			return true
		}
		filter.OrganizationID = &id
	}
	if value := c.Query("agent_id"); value != "" {
		parsed, err := strconv.Atoi(value)
		if err != nil {
			resellerResponse(c, nil, model.ErrResellerInvalid)
			return true
		}
		filter.AgentID = parsed
	}
	page := common.GetPageQuery(c)
	users, total, err := model.QueryResellerAdministrativeUsers(filter, page, model.NewUserSortOptions(c.Query("sort_by"), c.Query("sort_order")))
	if err != nil {
		resellerResponse(c, nil, err)
		return true
	}
	writeResellerAdminUserPage(c, page, users, total)
	return true
}
