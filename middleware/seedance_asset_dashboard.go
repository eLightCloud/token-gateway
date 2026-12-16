package middleware

import (
	"maps"
	"net"
	"net/http"
	"slices"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/ratio_setting"
	"github.com/gin-gonic/gin"
)

// Management is available only to the signed-in owner. A shared enterprise
// billing account has no individual dashboard identity for its employee keys.
func SeedanceDashboardSession(c *gin.Context) {
	identity, ok := GetSessionAuthIdentity(c)
	if !ok || identity.UserID != c.GetInt("id") {
		abortWithWebMessage(c, http.StatusForbidden, "AUTH_SESSION_REQUIRED", common.NewMessage(accessTokenSessionRequiredMsg))
		return
	}
	shared, err := model.SharedSeedanceAccount(c.Request.Context(), identity.UserID)
	if err != nil {
		abortWithWebMessage(c, http.StatusInternalServerError, "", common.NewMessage("The asset operation could not be completed"))
		return
	}
	if shared {
		abortWithWebMessage(c, http.StatusForbidden, "", common.NewMessage("Unauthorized, insufficient privileges"))
		return
	}
	c.Next()
}

// DashboardSeedanceToken applies the same effective credential, IP, group,
// auto-group and model restrictions as TokenAuth. Keep the login session intact.
func DashboardSeedanceToken(c *gin.Context, id int) (*gin.Context, *model.Token, error) {
	stored, err := model.GetTokenByIds(id, c.GetInt("id"))
	if err != nil {
		return nil, nil, err
	}
	token, err := model.ValidateUserToken(stored.Key)
	if err != nil || token == nil || token.Id != id || token.UserId != c.GetInt("id") ||
		!model.SeedanceTokenEnabled(stored) {
		return nil, nil, service.ErrSeedanceAssetAccessDenied
	}
	if allowed := stored.GetIpLimits(); len(allowed) > 0 {
		ip := net.ParseIP(c.ClientIP())
		if ip == nil || !common.IsIpInCIDRList(ip, allowed) {
			return nil, nil, service.ErrSeedanceAssetAccessDenied
		}
	}
	group := common.GetContextKeyString(c, constant.ContextKeyUserGroup)
	if stored.Group != "" {
		if !service.GroupInUserUsableGroups(group, stored.Group) ||
			(stored.Group != "auto" && !ratio_setting.ContainsGroupRatio(stored.Group)) {
			return nil, nil, service.ErrSeedanceAssetAccessDenied
		}
		group = stored.Group
	}
	scoped := c.Copy()
	common.SetContextKey(scoped, constant.ContextKeyUsingGroup, group)
	stored.Key = ""
	if err := SetupContextForToken(scoped, stored); err != nil {
		return nil, nil, err
	}
	return scoped, stored, nil
}

// Enumerate the same allowed routes as upload in one pass, without selecting
// a random channel or initializing any upstream resource.
func DashboardSeedanceModels(scoped *gin.Context) ([]string, error) {
	names := make(map[string]struct{})
	_, err := selectSeedanceAssetChannel(scoped, "", "", 0, nil, names)
	return slices.Sorted(maps.Keys(names)), err
}

// The account may manage its assets even after a key has been removed. Keep
// channel permissions current, including grants on non-default groups.
func AuthorizeSeedanceAccountChannel(c *gin.Context, channelID int) error {
	if channelID <= 0 {
		return service.ErrSeedanceAssetLibrary
	}
	group := common.GetContextKeyString(c, constant.ContextKeyUserGroup)
	groups := make([]string, 0)
	for name := range service.GetUserUsableGroups(group) {
		if name != "auto" && (name == group || ratio_setting.ContainsGroupRatio(name)) {
			groups = append(groups, name)
		}
	}
	_, err := selectSeedanceAssetChannel(c, "", "", channelID, groups, nil)
	return err
}
