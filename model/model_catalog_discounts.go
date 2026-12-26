package model

import (
	"maps"
	"slices"

	"github.com/QuantumNous/new-api/setting/ratio_setting"
	"github.com/QuantumNous/new-api/types"
)

// DiscountedCatalogModels identifies models with an effective discount on an available channel.
func DiscountedCatalogModels(snapshots map[string]*types.PersonalPricingSnapshot, usableGroups map[string]string) (map[string]bool, error) {
	discounted := make(map[string]bool)
	if len(usableGroups) == 0 {
		return discounted, nil
	}
	channels := make(map[int]bool)
	allChannelModels := make(map[string]*types.PersonalPricingSnapshot)
	for name, snapshot := range snapshots {
		if snapshot == nil {
			continue
		}
		if price := snapshot.AllChannels; price != nil && !snapshot.RequiresChannelGrant() && price.CustomerRatio > 0 && price.CustomerRatio < ResellerRatioScale {
			allChannelModels[name] = snapshot
		}
		for id, price := range snapshot.Channels {
			if price.CustomerRatio > 0 && price.CustomerRatio < ResellerRatioScale {
				channels[id] = true
			}
		}
	}

	available, err := loadPricingChannelAvailability(DB, slices.Collect(maps.Keys(channels)), slices.Collect(maps.Keys(usableGroups)), realtimePricingModelNames(allChannelModels)...)
	if err != nil {
		return nil, err
	}
	for name, snapshot := range snapshots {
		if snapshot == nil {
			continue
		}
		if allChannelModels[name] != nil {
			for _, route := range []string{name, ratio_setting.RoutingMatchModelName(name)} {
				for id := range available[route] {
					if price, ok := snapshot.PriceForChannel(id); ok && price.CustomerRatio > 0 && price.CustomerRatio < ResellerRatioScale {
						discounted[name] = true
						break
					}
				}
				if discounted[name] {
					break
				}
			}
			continue
		}
		for id, price := range snapshot.Channels {
			if price.CustomerRatio > 0 && price.CustomerRatio < ResellerRatioScale && available.includes(name, id) {
				discounted[name] = true
				break
			}
		}
	}
	return discounted, nil
}
