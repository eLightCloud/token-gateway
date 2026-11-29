package controller

import (
	"strings"

	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/pkg/seedanceenhance"
)

type modelCatalogEntry struct {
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
	for _, item := range pricing {
		entry := modelCatalogEntry{Pricing: item}
		base, enhanced := strings.CutSuffix(item.ModelName, seedanceenhance.Suffix)
		if base == "doubao-seedance-2-0-260128" || base == "doubao-seedance-2-5-260628" {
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
