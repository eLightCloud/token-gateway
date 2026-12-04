package middleware

import (
	"net/http"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/pkg/jsplugin"
	"github.com/QuantumNous/new-api/pkg/seedanceenhance"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
)

func seedanceVideoModel(g *jsplugin.RoutingGeneration, name string) bool {
	base, _ := seedanceenhance.SplitEnhanced(name)
	if seedanceenhance.IsBaseModel(base) {
		if declared, ok := g.CanonicalModel(name); ok {
			plugin, found := g.GetByModel(declared)
			return found && plugin.Meta.Key == "doubao"
		}
		return true
	}
	return model.HasSeedanceVideoBinding(g, name)
}

// The final selection also handles native, legacy and multipart submissions.
// A preliminary shared-endpoint selection never bypasses these filters.
func constrainSeedanceVideo(c *gin.Context, name string) error {
	if c.Request.Method != http.MethodPost {
		return nil
	}
	switch c.Request.URL.Path {
	case "/v1/videos", "/v1/responses", "/v1/video/generations":
	default:
		if c.GetString("expected_task_plugin_key") != "doubao" {
			return nil
		}
	}
	if !seedanceVideoModel(jsplugin.DefaultRegistry.Generation(), name) {
		return nil
	}
	constraints := service.GetChannelConstraints(c)
	constraints.AddFilter(dto.ChannelFilter{Kind: dto.FilterSeedanceVideo})
	request, found := c.Get("task_request")
	if !found {
		// The legacy generation entry has no protocol decoder yet.
		var body map[string]any
		if err := common.UnmarshalBodyReusable(c, &body); err != nil {
			return err
		}
		request = body
	}
	id, err := service.SeedanceRequestAssetChannel(c, request)
	if err == nil && id != 0 {
		constraints.AddFilter(dto.ChannelFilter{Kind: dto.FilterSeedanceAsset, AllowedChannelIDs: []int{id}})
	}
	return err
}
