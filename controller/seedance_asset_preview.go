package controller

import (
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/middleware"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
)

// ServeContent clears Cache-Control on invalid ranges. Keep even these
// responses private, as they can include the file size.
type seedancePreviewWriter struct{ http.ResponseWriter }

func (w seedancePreviewWriter) WriteHeader(status int) {
	w.Header().Set("Cache-Control", "private, no-store")
	w.ResponseWriter.WriteHeader(status)
}

func PreviewDashboardSeedanceAsset(c *gin.Context) {
	setTaskMediaResponseSecurityHeaders(c.Writer.Header())
	c.Header("Cross-Origin-Resource-Policy", "same-origin")
	if c.Request.ContentLength != 0 || c.Request.URL.RawQuery != "" {
		common.ApiErrorStatus(c, http.StatusBadRequest, common.NewMessage("Invalid request"))
		return
	}
	if ranges := c.Request.Header.Values("Range"); len(ranges) > 1 ||
		len(ranges) == 1 && (len(ranges[0]) > 64 || strings.Contains(ranges[0], ",")) {
		common.ApiErrorStatus(c, http.StatusRequestedRangeNotSatisfiable, common.NewMessage("Invalid request"))
		return
	}

	ctx := c.Request.Context()
	asset, err := model.GetDashboardSeedanceAsset(ctx, c.GetInt("id"), c.Param("asset_id"))
	if err != nil {
		dashboardSeedanceError(c, err)
		return
	}
	if err := middleware.AuthorizeSeedanceAccountChannel(c, asset.ChannelID); err != nil {
		dashboardSeedanceError(c, err)
		return
	}
	preview, err := service.OpenSeedanceAssetPreview(ctx, asset)
	if errors.Is(err, service.ErrSeedanceAssetUpstream) {
		common.ApiErrorStatus(c, http.StatusBadGateway, common.NewMessage("Preview unavailable"))
		return
	}
	if err != nil {
		dashboardSeedanceError(c, err)
		return
	}
	defer preview.Close()
	// The dashboard fetches a complete blob. Stream the normal case without
	// allocating a video-sized buffer or waiting for the entire download.
	if preview.Size > 0 && c.GetHeader("Range") == "" {
		c.Header("Content-Type", preview.MediaType)
		c.Header("Content-Length", strconv.FormatInt(preview.Size, 10))
		c.Header("Accept-Ranges", "bytes")
		if c.Request.Method != http.MethodHead {
			_, _ = io.CopyN(c.Writer, preview, preview.Size)
		}
		return
	}
	// Check the entire size of chunked bodies before sending a successful
	// response. Serve ranges locally so file signature checks cannot be skipped.
	body, err := common.CreateBodyStorageFromReader(preview, preview.Size, preview.Limit)
	if err != nil {
		common.ApiErrorStatus(c, http.StatusBadGateway, common.NewMessage("Preview unavailable"))
		return
	}
	defer body.Close()
	if preview.Size > 0 && preview.Size != body.Size() {
		common.ApiErrorStatus(c, http.StatusBadGateway, common.NewMessage("Preview unavailable"))
		return
	}
	c.Header("Content-Type", preview.MediaType)
	http.ServeContent(seedancePreviewWriter{c.Writer}, c.Request, "", time.Time{}, body)
}
