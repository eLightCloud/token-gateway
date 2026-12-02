package jsplugin

import "net/http"

// IsVideoModel checks the selected plugin's claim for this particular model.
// A single plugin can claim both image and video models.
func (p PinnedPlugin) IsVideoModel(model string) bool {
	if p.Generation == nil || p.Plugin == nil || model == "" {
		return false
	}
	for _, binding := range p.Generation.LookupEndpointCandidates(http.MethodPost, "/v1/videos", model) {
		if binding.Plugin == p.Plugin && binding.Protocol == "openai_video" {
			return true
		}
	}
	return false
}
