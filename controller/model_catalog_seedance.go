package controller

import (
	"slices"

	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/pkg/jsplugin"
	"github.com/QuantumNous/new-api/pkg/seedanceenhance"
)

type modelCatalogEntry struct {
	DisplayName string `json:"display_name,omitempty"`
	model.Pricing
	EndpointDisplay *modelCatalogEndpointDisplay `json:"catalog_endpoint_display,omitempty"`
}

type modelCatalogEndpointDisplay struct {
	Endpoints []modelCatalogEndpoint `json:"endpoints,omitempty"`
	Status    string                 `json:"status,omitempty"`
}

type modelCatalogEndpoint struct {
	Path string                `json:"path"`
	Type constant.EndpointType `json:"type"`
}

// Only the model square uses these verified submit paths. The shared pricing
// records and their endpoint types still serve the existing callers.
func modelCatalogEntries(pricing []model.Pricing) []modelCatalogEntry {
	videoEndpoints := []modelCatalogEndpoint{
		{Path: "/v1/videos", Type: constant.EndpointTypeOpenAIVideo},
		{Path: "/v1/responses", Type: constant.EndpointTypeOpenAIResponse},
		{Path: "/v1/video/generations", Type: constant.EndpointTypeOpenAIVideo},
		{Path: "/api/v3/contents/generations/tasks", Type: constant.EndpointTypeOpenAIVideo},
		{Path: "/doubao/api/v3/contents/generations/tasks", Type: constant.EndpointTypeOpenAIVideo},
	}
	entries := make([]modelCatalogEntry, 0, len(pricing))
	generation := jsplugin.DefaultRegistry.Generation()
	for _, item := range pricing {
		entry := modelCatalogEntry{Pricing: item}
		base, enhanced := seedanceenhance.SplitEnhanced(item.ModelName)
		alias, _ := model.ResolveTaskModelAlias(generation, item.ModelName)
		if seedanceenhance.IsBaseModel(base) || alias.SeedanceFamily {
			providers, _ := model.TaskPricingProviders(generation, item.ModelName)
			if !slices.ContainsFunc(providers, func(plugin *jsplugin.LoadedPlugin) bool { return plugin.Meta.Key == "doubao" }) {
				entries = append(entries, entry)
				continue
			}
			display := &modelCatalogEndpointDisplay{Endpoints: videoEndpoints}
			if enhanced {
				settings, err := model.LoadSeedanceEnhanceSettings(0)
				switch {
				case err == nil && !settings.Enabled:
					display = &modelCatalogEndpointDisplay{Status: "disabled"}
				case err != nil || !model.SeedanceEnhanceModelAvailable(item.ModelName):
					display = &modelCatalogEndpointDisplay{Status: "unavailable"}
				}
			}
			entry.EndpointDisplay = display
		}
		entries = append(entries, entry)
	}
	return entries
}
