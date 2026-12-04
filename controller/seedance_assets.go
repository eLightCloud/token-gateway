package controller

import (
	"encoding/json"
	"errors"
	"io"
	"math"
	"net/http"
	"slices"
	"strconv"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// Reject vendor-only group/account/action fields. Parse one complete JSON object.
func readSeedanceFields(c *gin.Context, limit int64, allowed ...string) (map[string]string, error) {
	raw, err := io.ReadAll(http.MaxBytesReader(c.Writer, c.Request.Body, limit))
	if err != nil {
		return nil, err
	}
	var fields map[string]json.RawMessage
	if common.Unmarshal(raw, &fields) != nil || fields == nil {
		return nil, service.ErrSeedanceAssetInput
	}
	out := make(map[string]string, len(fields))
	for key, v := range fields {
		var value *string
		if !slices.Contains(allowed, key) || common.Unmarshal(v, &value) != nil || value == nil {
			return nil, service.ErrSeedanceAssetInput
		}
		out[key] = *value
	}
	return out, nil
}

func seedanceAssetError(c *gin.Context, err error) {
	code, key := service.SeedanceAssetErrorDetails(err)
	var tooLarge *http.MaxBytesError
	switch {
	case errors.As(err, &tooLarge):
		code, key = http.StatusRequestEntityTooLarge, i18n.MsgSeedanceAssetBodyTooLarge
	case errors.Is(err, gorm.ErrRecordNotFound):
		code, key = http.StatusNotFound, i18n.MsgSeedanceAssetNotFound
	case key == "":
		code, key = http.StatusInternalServerError, i18n.MsgSeedanceAssetInternalError
	}
	c.JSON(code, gin.H{"error": gin.H{"code": key, "message": i18n.T(c, key)}})
}

func SeedanceUserAssets(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	ctx, userID := c.Request.Context(), c.GetInt("id")
	if (c.Request.Method == http.MethodGet || c.Request.Method == http.MethodDelete) && c.Request.ContentLength != 0 {
		seedanceAssetError(c, service.ErrSeedanceAssetInput)
		return
	}
	q := c.Request.URL.Query()
	for key, values := range q {
		if c.Request.Method != http.MethodGet || c.Param("asset_id") != "" || !slices.Contains([]string{"page_num", "page_size", "status"}, key) || len(values) != 1 {
			seedanceAssetError(c, service.ErrSeedanceAssetInput)
			return
		}
	}
	var asset *model.SeedanceAsset
	var err error
	code := http.StatusOK
	switch {
	case c.Request.Method == http.MethodPost:
		fields, e := readSeedanceFields(c, 70<<20, "url", "name", "asset_type")
		if e != nil {
			seedanceAssetError(c, e)
			return
		}
		asset, err = service.CreateSeedanceUserAsset(ctx, userID, service.SeedanceAssetInput{URL: fields["url"], Name: fields["name"], AssetType: fields["asset_type"]})
		code = http.StatusCreated
	case c.Param("asset_id") == "":
		page, e1 := strconv.Atoi(c.DefaultQuery("page_num", "1"))
		size, e2 := strconv.Atoi(c.DefaultQuery("page_size", "20"))
		status := c.Query("status")
		if e1 != nil || e2 != nil || size < 1 || size > 20 || page < 1 || page > math.MaxInt/size || (status != "" && !model.ValidSeedanceAssetStatus(status)) {
			seedanceAssetError(c, service.ErrSeedanceAssetInput)
			return
		}
		items, total, e := model.ListSeedanceAssets(ctx, userID, page, size, status)
		if e != nil {
			seedanceAssetError(c, e)
			return
		}
		c.JSON(http.StatusOK, gin.H{"items": items, "total": total})
		return
	default:
		var name string
		if c.Request.Method == http.MethodPatch {
			fields, e := readSeedanceFields(c, 6*service.MaxSeedanceAssetNameBytes+64, "name")
			if e != nil {
				seedanceAssetError(c, e)
				return
			}
			name = fields["name"]
		}
		asset, err = service.SyncSeedanceUserAsset(ctx, userID, c.Param("asset_id"), c.Request.Method, name)
		if err == nil && c.Request.Method == http.MethodDelete {
			c.Status(http.StatusNoContent)
			return
		}
	}
	if err != nil {
		seedanceAssetError(c, err)
		return
	}
	c.JSON(code, asset)
}

// The root settings API binds a channel. Group IDs and credentials remain internal.
func SeedanceAssetChannelSetting(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	ctx := c.Request.Context()
	if c.Request.Method == http.MethodGet {
		lib, err := model.GetSeedanceAssetLibrary(ctx)
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusOK, gin.H{"channel_id": 0})
			return
		}
		if err != nil {
			seedanceAssetError(c, err)
			return
		}
		c.JSON(http.StatusOK, gin.H{"channel_id": lib.ChannelID})
		return
	}
	var update struct {
		ChannelID int `json:"channel_id"`
	}
	if err := common.DecodeJson(http.MaxBytesReader(c.Writer, c.Request.Body, 4096), &update); err != nil {
		seedanceAssetError(c, service.ErrSeedanceAssetInput)
		return
	}
	if err := service.ConfigureSeedanceAssetChannel(ctx, update.ChannelID); err != nil {
		seedanceAssetError(c, err)
		return
	}
	recordManageAudit(c, "seedance.asset_library.configure", map[string]any{"channel_id": update.ChannelID})
	c.JSON(http.StatusOK, gin.H{"channel_id": update.ChannelID})
}
