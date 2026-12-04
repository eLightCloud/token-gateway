package model

import (
	"github.com/QuantumNous/new-api/pkg/jsplugin"
	"github.com/QuantumNous/new-api/pkg/seedanceenhance"
)

// TaskUsageSchema uses the identities saved with the task, including when an
// opaque deployment ID has no usage profile of its own.
func TaskUsageSchema(plugin *jsplugin.LoadedPlugin, names ...string) map[string]jsplugin.UsageFieldSchema {
	if len(names) == 2 && plugin.Meta.Key == "doubao" {
		upstream, public := names[0], names[1]
		if base, enhanced := seedanceenhance.SplitEnhanced(public); enhanced &&
			(seedanceenhance.IsBaseModel(base) || seedanceenhance.IsBaseModel(upstream) || IsSeedanceEnhanceModel(public)) {
			schema, _ := plugin.Meta.UsageForModels(public, seedanceenhance.UsageProfileModel)
			return schema
		}
		if profile := SeedanceVideoProfileModel(plugin, public, upstream); profile != "" {
			names = append(names, profile)
		}
	}
	schema, _ := plugin.Meta.UsageForModels(names...)
	return schema
}
