package model

import (
	"slices"

	"gorm.io/gorm"
)

// The customer's authorization matrix and personal pricing retain their
// independent revision streams, even when edited in the same transaction.
func saveCustomerModelPricing(tx *gorm.DB, agentID, customerID int, input RealtimePricingInput) (*RealtimePricingConfig, error) {
	grants, err := loadResellerCustomerPriceChannels(tx, customerID, agentID)
	if err != nil {
		return nil, err
	}
	ids := make([]int, 0)
	for _, snapshot := range grants {
		for id := range snapshot.Channels {
			ids = append(ids, id)
		}
	}
	channels, err := loadResellerAuthorizationChannels(tx, ids, true)
	if err != nil {
		return nil, err
	}
	allowed := make(map[string]map[int]bool, len(grants))
	for model, snapshot := range grants {
		allowed[model] = make(map[int]bool)
		for id := range snapshot.Channels {
			if channels[id].models[model] {
				allowed[model][id] = true
			}
		}
	}
	return saveRealtimePricingTx(tx, agentID, "user", customerID, input, allowed)
}

func sameCustomerPricingRules(before, after []RealtimePricingItem) bool {
	if len(before) != len(after) {
		return false
	}
	byModel := make(map[string]RealtimePricingItem, len(before))
	for _, item := range before {
		byModel[item.Model] = item
	}
	for _, item := range after {
		old, exists := byModel[item.Model]
		if !exists || old.Disabled != item.Disabled || old.Ratio != item.Ratio || !slices.Equal(old.ChannelIDs, item.ChannelIDs) {
			return false
		}
		delete(byModel, item.Model)
	}
	return true
}

// ReadCustomerWorkspacePricing projects the saved price through the same
// resolver used for requests, including organization fallback and the floor.
func ReadCustomerWorkspacePricing(tx *gorm.DB, agentID int, customer User, config *ResellerConfigView, candidates []ResellerConfigItem, groups []string) (*RealtimePricingConfig, error) {
	pricing, err := ReadRealtimePricing(tx, "user", customer.Id)
	if err != nil {
		return nil, err
	}
	snapshots, err := loadResellerCustomerPriceChannels(tx, customer.Id, agentID)
	if err != nil {
		return nil, err
	}
	if err := applyRealtimePricingTx(tx, customer, snapshots); err != nil {
		return nil, err
	}
	ids := make([]int, 0, len(candidates))
	for _, item := range candidates {
		ids = append(ids, item.ChannelID)
	}
	slices.Sort(ids)
	available, err := loadPricingChannelAvailability(tx, slices.Compact(ids), groups)
	if err != nil {
		return nil, err
	}
	type modelChannel struct {
		model string
		id    int
	}
	indices := make(map[modelChannel]int, len(config.Items))
	for i, item := range config.Items {
		indices[modelChannel{item.Model, item.ChannelID}] = i
	}
	for _, item := range candidates {
		snapshot := snapshots[item.Model]
		i, configured := indices[modelChannel{item.Model, item.ChannelID}]
		if !configured || snapshot == nil || !available.includes(item.Model, item.ChannelID) {
			continue
		}
		if price, ok := snapshot.Channels[item.ChannelID]; ok {
			config.Items[i].EffectiveCustomerRatio = formatPersonalRatio(price.CustomerRatio)
		}
	}
	return pricing, nil
}
