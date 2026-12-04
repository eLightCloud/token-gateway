package model

import (
	"github.com/QuantumNous/new-api/pkg/jsplugin"
	"github.com/QuantumNous/new-api/pkg/seedanceenhance"
	"github.com/QuantumNous/new-api/setting/billing_setting"
)

// Model pricing stays visible to administrators while execution and the public
// model list require the complete enhancement configuration and price contract.
func SeedanceEnhanceModelAvailable(name string) bool {
	if !IsSeedanceEnhanceModel(name) {
		return true
	}
	return seedanceEnhancePriceAndStorageReady(name)
}

func seedanceEnhancePriceAndStorageReady(name string) bool {
	if DB == nil {
		return false
	}
	config, err := LoadSeedanceEnhanceSettings(0)
	if err != nil || !config.Ready() {
		return false
	}
	plugin, ok := jsplugin.DefaultRegistry.Get("doubao")
	if !ok {
		return false
	}
	schema, _ := plugin.Meta.UsageForModels(name, seedanceenhance.UsageProfileModel)
	expression, _, exists := billing_setting.ResolveTaskBillingExpr("doubao", name, name)
	return exists && seedanceenhance.ValidatePriceExpression(expression) == nil && billing_setting.TaskExprCompatible(expression, schema)
}

func SeedanceEnhanceChannelAvailable(ch *Channel, name string) bool {
	base, suffix := seedanceenhance.SplitEnhanced(name)
	if !suffix {
		return true
	}
	if _, bound := ch.SeedanceVideoBase(base); !bound {
		return !IsSeedanceEnhanceModel(name)
	}
	config, err := ch.SeedanceEnhanceConfig()
	return err == nil && config.Enabled && ch.SupportsSeedanceV3() && seedanceEnhancePriceAndStorageReady(name)
}
