package model

import (
	"slices"

	"github.com/QuantumNous/new-api/setting/ratio_setting"
	"github.com/QuantumNous/new-api/types"
)

// realtimePricingModelNames includes the routing names used for requests
// carrying reasoning modifiers or matching a wildcard model.
func realtimePricingModelNames(snapshots map[string]*types.PersonalPricingSnapshot) []string {
	names := make([]string, 0, len(snapshots))
	routingNames := make(map[string]bool)
	for model := range snapshots {
		names = append(names, model)
		if routingName := ratio_setting.RoutingMatchModelName(model); routingName != "" {
			if _, requested := snapshots[routingName]; !requested && !routingNames[routingName] {
				names = append(names, routingName)
				routingNames[routingName] = true
			}
		}
	}
	return names
}

// effectiveRealtimeModelRule resolves the consumption rule before selecting a
// channel, so another subject's rule cannot fill gaps in its channel scope.
func effectiveRealtimeModelRule(personal, organization *RealtimePricingConfig, model string) (RealtimePricingItem, types.PersonalChannelPrice, error) {
	routingName := ratio_setting.RoutingMatchModelName(model)
	selected := organization.matchingRule(model, routingName)
	source, revision := "organization", organization.Revision
	if own := personal.matchingRule(model, routingName); own.Model != "" {
		selected = own.withOrganizationBlocks(selected.ExcludedChannelIDs)
		source, revision = "user", personal.Revision
	}
	if selected.Model == "" {
		return RealtimePricingItem{}, realtimeSystemPrice(), nil
	}
	ratio, err := ParseRealtimePricingRatio(selected.Ratio)
	if err != nil {
		return RealtimePricingItem{}, types.PersonalChannelPrice{}, err
	}
	return selected, types.PersonalChannelPrice{
		CustomerRatio: ratio, AgentRatio: ResellerRatioScale, Source: source, Revision: revision,
	}, nil
}

func applyRealtimeModelScope(snapshot *types.PersonalPricingSnapshot, rule RealtimePricingItem, price types.PersonalChannelPrice) {
	snapshot.ExcludedChannelIDs = rule.ExcludedChannelIDs
	if len(rule.ExcludedChannelIDs) > 0 && len(rule.ChannelIDs) > 0 {
		rule.ChannelIDs = slices.DeleteFunc(slices.Clone(rule.ChannelIDs), func(id int) bool {
			_, excluded := slices.BinarySearch(rule.ExcludedChannelIDs, id)
			return excluded
		})
	}
	if snapshot.AgentUserID > 0 {
		if rule.Scope != "" {
			applyResellerDiscount(snapshot, rule, price)
			return
		}
		applyResellerRealtimePromotion(snapshot, rule, price)
		return
	}
	snapshot.ChannelRestricted = rule.Model != "" && rule.Scope == ""
	snapshot.AllChannels = nil
	if rule.Scope != "" {
		snapshot.AllChannels = &price
	}
	snapshot.Channels = make(map[int]types.PersonalChannelPrice, len(rule.ChannelIDs)+len(rule.OriginalPriceChannelIDs))
	for _, id := range rule.ChannelIDs {
		snapshot.Channels[id] = price
	}
	// A per-channel price takes precedence over AllChannels without making
	// the discount an allowlist. Organization blocks are checked first.
	for _, id := range rule.OriginalPriceChannelIDs {
		snapshot.Channels[id] = realtimeSystemPrice()
	}
}

// configuredResellerChannels keeps rates different from 1, including legacy
// rows, and base-rate procurement rows with an explicit configuration flag.
func configuredResellerChannels(rows []ResellerModelConfig, procurement bool) map[string]map[int]bool {
	scopes := map[string]map[int]bool{}
	for _, row := range rows {
		if (!procurement && !row.Authorized) || (row.Ratio == ResellerRatioScale && !row.hasConfiguredProcurementBaseRatio()) {
			continue
		}
		if scopes[row.Model] == nil {
			scopes[row.Model] = map[int]bool{}
		}
		scopes[row.Model][row.ChannelID] = true
	}
	return scopes
}

// applyLegacyUserPricing resolves ordinary users' channel-specific rates
// during the legacy and frozen phases.
func applyLegacyUserPricing(snapshots map[string]*types.PersonalPricingSnapshot, rows []ResellerModelConfig, models map[string]string) error {
	prices := make(map[string]map[int]types.PersonalChannelPrice)
	for _, row := range rows {
		if models[row.ModelKey] != row.Model || row.Ratio < 1 || row.Ratio > maxResellerConsumptionRatio {
			return ErrResellerDataCorrupt
		}
		if row.Ratio == ResellerRatioScale {
			continue
		}
		if prices[row.Model] == nil {
			prices[row.Model] = make(map[int]types.PersonalChannelPrice)
		}
		prices[row.Model][row.ChannelID] = types.PersonalChannelPrice{
			CustomerRatio: row.Ratio, AgentRatio: ResellerRatioScale,
		}
	}
	for name, snapshot := range snapshots {
		channels := prices[name]
		if len(channels) == 0 {
			channels = prices[ratio_setting.RoutingMatchModelName(name)]
		}
		if len(channels) == 0 {
			snapshots[name] = nil
			continue
		}
		snapshot.Channels = channels
		snapshot.ChannelRestricted = true
	}
	return nil
}

// effectiveProcurementGrants projects draft rows onto the channels that can
// affect a customer's authorization when the draft is saved.
func effectiveProcurementGrants(items, previous []ResellerConfigItem, maxRatio int64) (map[string]map[int]bool, error) {
	type modelChannel struct {
		model     string
		channelID int
	}
	configuredBefore := make(map[modelChannel]bool)
	for _, item := range previous {
		if item.RatioConfigured != nil && *item.RatioConfigured {
			configuredBefore[modelChannel{item.Model, item.ChannelID}] = true
		}
	}
	rows := make([]ResellerModelConfig, 0, len(items))
	for _, item := range items {
		ratio := int64(ResellerRatioScale)
		if item.Ratio != "" {
			var err error
			ratio, err = parseResellerRatio(item.Ratio, maxRatio)
			if err != nil {
				return nil, err
			}
		}
		configured, err := procurementBaseRatioConfigured(item, ratio, configuredBefore[modelChannel{item.Model, item.ChannelID}], maxRatio == maxResellerProcurementRatio)
		if err != nil {
			return nil, err
		}
		rows = append(rows, ResellerModelConfig{Model: item.Model, ChannelID: item.ChannelID, Authorized: item.Authorized, Ratio: ratio, ProcurementBaseRatioConfigured: &configured})
	}
	adjusted := configuredResellerChannels(rows, maxRatio == maxResellerProcurementRatio)
	grants := make(map[string]map[int]bool)
	for _, row := range rows {
		scope := adjusted[row.Model]
		if !row.Authorized || (len(scope) > 0 && !scope[row.ChannelID]) {
			continue
		}
		if grants[row.Model] == nil {
			grants[row.Model] = make(map[int]bool)
		}
		grants[row.Model][row.ChannelID] = true
	}
	return grants, nil
}
