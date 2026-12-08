package model

import (
	"fmt"
	"maps"
	"slices"

	"github.com/QuantumNous/new-api/common"
	"gorm.io/gorm"
)

type resellerAuthorizationChannel struct {
	name         string
	bindings     []string
	disabled     bool
	models       map[string]bool // Channel bindings, with their current routing availability.
	requiredBase map[string]string
}

// A nil list selects the platform catalog. A scoped read (including an empty
// list) is used for a reseller's grants and for validating a submitted matrix.
func loadResellerAuthorizationChannels(tx *gorm.DB, ids []int, authorization bool) (map[int]resellerAuthorizationChannel, error) {
	result := make(map[int]resellerAuthorizationChannel)
	query := tx.Model(&Channel{}).Select("id", "name", "status", "models")
	if authorization {
		query = channelRoutingModelQuery(tx)
	}
	if ids != nil {
		if len(ids) == 0 {
			return result, nil
		}
		slices.Sort(ids)
		ids = slices.Compact(ids)
		query = query.Where("id IN ?", ids)
	}
	var channels []Channel
	if err := query.Find(&channels).Error; err != nil {
		return nil, err
	}
	var available pricingChannelAvailability
	if authorization {
		channelIDs := make([]int, 0, len(channels))
		for _, channel := range channels {
			channelIDs = append(channelIDs, channel.Id)
		}
		var err error
		available, err = loadPricingChannelAvailability(tx, channelIDs, nil)
		if err != nil {
			return nil, err
		}
	}
	for _, channel := range channels {
		row := resellerAuthorizationChannel{
			name:     channel.Name,
			disabled: authorization && channel.Status != common.ChannelStatusEnabled,
			models:   make(map[string]bool),
		}
		var names []string
		if authorization {
			row.requiredBase = make(map[string]string)
			names = channel.routingModels(row.requiredBase)
		} else {
			names = channel.GetModels()
		}
		for _, name := range names {
			if _, listed := row.models[name]; listed || name == "" {
				continue
			}
			row.bindings = append(row.bindings, name)
			row.models[name] = !authorization || (!row.disabled && available.includes(name, channel.Id))
		}
		result[channel.Id] = row
	}
	return result, nil
}

func (ch resellerAuthorizationChannel) describe(item *ResellerConfigItem) {
	available, bound := ch.models[item.Model]
	item.ChannelName = ch.name
	item.RequiredBaseModel = ch.requiredBase[item.Model]
	item.Unavailable = ch.disabled || (bound && !available)
}

// ResellerAuthorizationCandidates labels saved rows and returns grantable
// routes. Ordinary legacy pricing can still be prepared for offline channels.
func ResellerAuthorizationCandidates(tx *gorm.DB, agentID int, config *ResellerConfigView, authorization bool) ([]ResellerConfigItem, error) {
	var parent *ResellerConfigView
	var ids []int
	if agentID > 0 {
		var err error
		parent, err = readResellerConfig(tx, agentID, maxResellerProcurementRatio)
		if err != nil {
			return nil, err
		}
		ids = make([]int, 0, len(parent.Items)+len(config.Items))
		for _, item := range parent.Items {
			if item.Authorized {
				ids = append(ids, item.ChannelID)
			}
		}
		for _, item := range config.Items {
			ids = append(ids, item.ChannelID)
		}
	}
	channels, err := loadResellerAuthorizationChannels(tx, ids, authorization)
	if err != nil {
		return nil, err
	}
	for i := range config.Items {
		channels[config.Items[i].ChannelID].describe(&config.Items[i])
	}
	result := []ResellerConfigItem{}
	if parent != nil {
		scope, err := effectiveProcurementGrants(parent.Items, nil, maxResellerProcurementRatio)
		if err != nil {
			return nil, err
		}
		for _, item := range parent.Items {
			ch := channels[item.ChannelID]
			if item.Authorized && ch.models[item.Model] {
				ch.describe(&item)
				item.OutsideProcurementScope = !scope[item.Model][item.ChannelID]
				result = append(result, item)
			}
		}
		return result, nil
	}
	for _, id := range slices.Sorted(maps.Keys(channels)) {
		ch := channels[id]
		for _, name := range ch.bindings {
			if ch.models[name] {
				item := ResellerConfigItem{Model: name, ChannelID: id, Ratio: "1"}
				ch.describe(&item)
				result = append(result, item)
			}
		}
	}
	return result, nil
}

func validateResellerAuthorizationAvailability(tx *gorm.DB, items []ResellerModelConfig, previous map[string]ResellerModelConfig) error {
	ids := make([]int, 0, len(items))
	for _, item := range items {
		ids = append(ids, item.ChannelID)
	}
	channels, err := loadResellerAuthorizationChannels(tx, ids, true)
	if err != nil {
		return err
	}
	for _, item := range items {
		if channels[item.ChannelID].models[item.Model] {
			continue
		}
		prior, exists := previous[fmt.Sprintf("%s:%d", item.Model, item.ChannelID)]
		if !exists || !canRetainUnavailableResellerChannel(prior, item.Authorized, item.Ratio, item.hasConfiguredProcurementBaseRatio(), true) {
			return ErrResellerInvalid
		}
	}
	return nil
}
