package model

import (
	"slices"

	"github.com/QuantumNous/new-api/pkg/jsplugin"
	"github.com/QuantumNous/new-api/pkg/seedanceenhance"
)

// TaskPricingProviders resolves the providers and schema model used to price a task.
// The declared model supplies the plugin's usage schema only.
func TaskPricingProviders(generation *jsplugin.RoutingGeneration, name string) ([]*jsplugin.LoadedPlugin, string) {
	return (taskPricingBindings{generation: generation}).providers(name)
}

type taskPricingBindings struct {
	generation *jsplugin.RoutingGeneration
	aliases    *taskAliasView
}

// Capture the alias index before a pricing write takes a database connection.
// A cache miss while the transaction holds the only connection would deadlock.
func currentTaskPricingBindings() taskPricingBindings {
	generation := jsplugin.DefaultRegistry.Generation()
	return taskPricingBindings{generation: generation, aliases: loadFreshTaskAliasView(generation)}
}

func (b taskPricingBindings) alias(name string) (TaskAliasTarget, bool) {
	if b.aliases == nil {
		return ResolveTaskModelAlias(b.generation, name)
	}
	target, ok := b.aliases.byFold[jsplugin.ASCIIFold(name)]
	return target, ok
}

func (b taskPricingBindings) providers(name string) ([]*jsplugin.LoadedPlugin, string) {
	if plugins := b.generation.PluginsByModel(name); len(plugins) > 0 {
		return plugins, name
	}
	target, ok := b.alias(name)
	if ok && target.SeedanceFamily && target.Alias == name && target.Declared != "" {
		if plugin, loaded := b.generation.Get(target.PluginKey); loaded {
			return []*jsplugin.LoadedPlugin{plugin}, target.Declared
		}
	}
	return nil, name
}

// The original declared models predate channel-derived aliases. All other
// enhancement names acquire their billing contract from a real video binding.
func (b taskPricingBindings) enhanced(name string) bool {
	base, suffix := seedanceenhance.SplitEnhanced(name)
	if !suffix {
		return false
	}
	if slices.Contains(seedanceenhance.Models, base) {
		return true
	}
	target, ok := b.alias(name)
	return ok && target.SeedanceFamily && target.Declared == seedanceenhance.UsageProfileModel
}

func IsSeedanceEnhanceModel(name string) bool {
	return (taskPricingBindings{generation: jsplugin.DefaultRegistry.Generation()}).enhanced(name)
}

// Only a real generation-time model mapping can supply an inherited price.
// Enhancement models always charge their own seconds expression.
func (target TaskAliasTarget) pricingFallbackModel() string {
	if !target.SeedanceFamily {
		return target.Declared
	}
	if _, enhanced := seedanceenhance.SplitEnhanced(target.Alias); enhanced || target.Mapped == target.Alias {
		return ""
	}
	return target.Mapped
}
