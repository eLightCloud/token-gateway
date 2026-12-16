package controller

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/middleware"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func dashboardSeedanceError(c *gin.Context, err error) {
	status, _ := service.SeedanceAssetErrorDetails(err)
	var tooLarge *http.MaxBytesError
	var message string
	switch {
	case errors.As(err, &tooLarge):
		status, message = http.StatusRequestEntityTooLarge, "The asset request body is too large"
	case errors.Is(err, gorm.ErrRecordNotFound):
		status, message = http.StatusNotFound, "Asset not found"
	case errors.Is(err, service.ErrSeedanceAssetInput):
		message = "Invalid asset request"
	case errors.Is(err, service.ErrSeedanceAssetInactive):
		message = "The asset is not ready"
	case errors.Is(err, service.ErrSeedanceAssetAccessDenied):
		message = "No permission to use this API key, model or asset channel"
	case errors.Is(err, model.ErrSeedanceAssetConflict), errors.Is(err, service.ErrSeedanceAssetChannel):
		message = "The asset or its ownership has changed. Refresh and try again."
	case errors.Is(err, model.ErrSeedanceAssetSchemaPending):
		status, message = http.StatusServiceUnavailable, "The asset library has not been initialized. Contact an administrator."
	case errors.Is(err, service.ErrSeedanceAssetLibrary):
		message = "The asset channel is unavailable"
	case errors.Is(err, service.ErrSeedanceAssetUpstream):
		message = "The asset provider could not complete the operation"
	default:
		status, message = http.StatusInternalServerError, "The asset operation could not be completed"
	}
	common.ApiErrorStatus(c, status, common.NewMessage(message))
}

type dashboardSeedanceItem struct {
	model.SeedanceAsset
	TokenID      *int   `json:"token_id"`
	TokenName    string `json:"token_name"`
	TokenEnabled bool   `json:"token_enabled"`
	TokenDeleted bool   `json:"token_deleted"`
}

func dashboardSeedanceItems(c *gin.Context, assets []model.SeedanceAsset) ([]dashboardSeedanceItem, error) {
	ids := make([]int, 0, len(assets))
	for _, a := range assets {
		if a.TokenID != nil {
			ids = append(ids, *a.TokenID)
		}
	}
	keys := make(map[int]model.SeedanceDashboardKey)
	if len(ids) > 0 {
		rows, err := model.SeedanceDashboardKeys(c.Request.Context(), c.GetInt("id"), ids)
		if err != nil {
			return nil, err
		}
		for _, key := range rows {
			keys[key.ID] = key
		}
	}
	items := make([]dashboardSeedanceItem, 0, len(assets))
	for _, a := range assets {
		item := dashboardSeedanceItem{SeedanceAsset: a, TokenID: a.TokenID}
		if a.TokenID != nil {
			key, found := keys[*a.TokenID]
			item.TokenName, item.TokenEnabled, item.TokenDeleted = key.Name, key.Enabled, !found
		}
		items = append(items, item)
	}
	return items, nil
}

func ListDashboardSeedanceAssets(c *gin.Context) {
	var filter model.SeedanceDashboardFilter
	if c.ShouldBindQuery(&filter) != nil || !filter.Valid() {
		dashboardSeedanceError(c, service.ErrSeedanceAssetInput)
		return
	}
	switch token := c.Query("token_id"); token {
	case "":
	case "legacy":
		filter.Unbound = true
	case "deleted":
		filter.DeletedKey = true
	default:
		id, err := strconv.Atoi(token)
		if err != nil || id <= 0 {
			dashboardSeedanceError(c, service.ErrSeedanceAssetInput)
			return
		}
		filter.TokenID = id
	}
	assets, total, err := model.ListDashboardSeedanceAssets(c.Request.Context(), c.GetInt("id"), filter)
	if err != nil {
		dashboardSeedanceError(c, err)
		return
	}
	items, err := dashboardSeedanceItems(c, assets)
	if err != nil {
		dashboardSeedanceError(c, err)
		return
	}
	common.ApiSuccess(c, gin.H{"items": items, "total": total})
}

func DashboardSeedanceKeys(c *gin.Context) {
	keys, err := model.SeedanceDashboardKeys(c.Request.Context(), c.GetInt("id"), nil)
	if err != nil {
		dashboardSeedanceError(c, err)
		return
	}
	common.ApiSuccess(c, keys)
}

func DashboardSeedanceModels(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("token_id"))
	if err != nil || id <= 0 {
		dashboardSeedanceError(c, service.ErrSeedanceAssetInput)
		return
	}
	scoped, _, err := middleware.DashboardSeedanceToken(c, id)
	if err != nil {
		dashboardSeedanceError(c, err)
		return
	}
	names, err := middleware.DashboardSeedanceModels(scoped)
	if err != nil {
		dashboardSeedanceError(c, err)
		return
	}
	if names == nil {
		names = []string{}
	}
	common.ApiSuccess(c, names)
}

func GetDashboardSeedanceAsset(c *gin.Context) {
	asset, err := model.GetDashboardSeedanceAsset(c.Request.Context(), c.GetInt("id"), c.Param("asset_id"))
	if err != nil {
		dashboardSeedanceError(c, err)
		return
	}
	items, err := dashboardSeedanceItems(c, []model.SeedanceAsset{*asset})
	if err != nil {
		dashboardSeedanceError(c, err)
		return
	}
	common.ApiSuccess(c, items[0])
}

func CreateDashboardSeedanceAsset(c *gin.Context) {
	var req struct {
		TokenID int    `json:"token_id"`
		Model   string `json:"model"`
		service.SeedanceAssetInput
	}
	if err := common.DecodeJsonBody(http.MaxBytesReader(c.Writer, c.Request.Body, 70<<20), &req); err != nil {
		var tooLarge *http.MaxBytesError
		if !errors.As(err, &tooLarge) {
			err = service.ErrSeedanceAssetInput
		}
		dashboardSeedanceError(c, err)
		return
	}
	if req.TokenID <= 0 || strings.TrimSpace(req.Model) == "" || !model.ValidSeedanceAssetType(req.AssetType) {
		dashboardSeedanceError(c, service.ErrSeedanceAssetInput)
		return
	}
	scoped, key, err := middleware.DashboardSeedanceToken(c, req.TokenID)
	if err != nil {
		dashboardSeedanceError(c, err)
		return
	}
	channelID, err := middleware.SelectSeedanceAssetChannel(scoped, req.Model, "", 0)
	if err != nil {
		dashboardSeedanceError(c, err)
		return
	}
	asset, err := service.CreateSeedanceUserAsset(c.Request.Context(), service.SeedanceRequestOwner(scoped), channelID, req.SeedanceAssetInput)
	if err != nil {
		dashboardSeedanceError(c, err)
		return
	}
	common.ApiSuccess(c, dashboardSeedanceItem{SeedanceAsset: *asset, TokenID: asset.TokenID, TokenName: key.Name, TokenEnabled: true})
}

func SyncDashboardSeedanceAsset(c *gin.Context) {
	method, name := c.Request.Method, ""
	switch method {
	case http.MethodPost:
		method = http.MethodGet // Refresh is an explicit write to the local status.
	case http.MethodPatch:
		fields, err := readSeedanceFields(c, 6*service.MaxSeedanceAssetNameBytes+64, "name")
		if err != nil {
			dashboardSeedanceError(c, service.ErrSeedanceAssetInput)
			return
		}
		name = fields["name"]
	}
	apply, err := service.SeedanceAssetOperation(method, name, func(id int) error {
		return middleware.AuthorizeSeedanceAccountChannel(c, id)
	})
	if err != nil {
		dashboardSeedanceError(c, err)
		return
	}
	remove := method == http.MethodDelete
	asset, err := model.MutateDashboardSeedanceAsset(c.Request.Context(), c.GetInt("id"), c.Param("asset_id"), apply, remove)
	if err != nil {
		dashboardSeedanceError(c, err)
		return
	}
	if remove {
		common.ApiSuccess(c, nil)
		return
	}
	items, err := dashboardSeedanceItems(c, []model.SeedanceAsset{*asset})
	if err != nil {
		dashboardSeedanceError(c, err)
		return
	}
	common.ApiSuccess(c, items[0])
}

func BindDashboardSeedanceAsset(c *gin.Context) {
	var req struct {
		TokenID int `json:"token_id"`
	}
	if common.DecodeJsonBody(http.MaxBytesReader(c.Writer, c.Request.Body, 1024), &req) != nil || req.TokenID <= 0 {
		dashboardSeedanceError(c, service.ErrSeedanceAssetInput)
		return
	}
	ctx, userID := c.Request.Context(), c.GetInt("id")
	asset, err := model.GetDashboardSeedanceAsset(ctx, userID, c.Param("asset_id"))
	if err != nil {
		dashboardSeedanceError(c, err)
		return
	}
	defer func() {
		model.RecordAuditLog(c, model.AuditLog{
			UserId: userID, Username: c.GetString("username"), ActorRole: c.GetInt("role"),
			Category: model.AuditCategorySecurity, Action: "seedance.asset.bind", Success: c.Writer.Status() == http.StatusOK,
			Other: model.AuditOther{Op: &model.AuditOperation{Action: "seedance.asset.bind",
				Params: model.AuditFields{"asset_id": asset.PublicID, "token_id": req.TokenID}}},
		})
	}()
	if asset.TokenID != nil {
		dashboardSeedanceError(c, model.ErrSeedanceAssetConflict)
		return
	}
	scoped, _, err := middleware.DashboardSeedanceToken(c, req.TokenID)
	if err != nil {
		dashboardSeedanceError(c, err)
		return
	}
	if _, err := middleware.SelectSeedanceAssetChannel(scoped, "", "", asset.ChannelID); err != nil {
		dashboardSeedanceError(c, err)
		return
	}
	if err := model.BindLegacySeedanceAsset(ctx, userID, asset.PublicID, req.TokenID); err != nil {
		dashboardSeedanceError(c, err)
		return
	}
	common.ApiSuccess(c, nil)
}
