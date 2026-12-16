package middleware

import (
	"errors"
	"maps"
	"slices"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
)

// SelectSeedanceAssetChannel chooses the destination once, before the first
// upstream write. A nonzero source constrains CRUD to its immutable owner
// channel; an upload may instead refer to another owned asset for placement.
func SelectSeedanceAssetChannel(c *gin.Context, publicModel, sameChannelAs string, source int) (int, error) {
	return selectSeedanceAssetChannel(c, publicModel, sameChannelAs, source, nil, nil)
}

func selectSeedanceAssetChannel(c *gin.Context, publicModel, sameChannelAs string, source int, groups []string, catalog map[string]struct{}) (int, error) {
	limited := common.GetContextKeyBool(c, constant.ContextKeyTokenModelLimitEnabled)
	value, _ := common.GetContextKey(c, constant.ContextKeyTokenModelLimit)
	limits, _ := value.(map[string]bool)
	if limited && (len(limits) == 0 || publicModel != "" && !TokenModelLimitAllows(limits, publicModel)) {
		return 0, service.ErrSeedanceAssetAccessDenied
	}
	if sameChannelAs != "" {
		anchor, err := model.SeedanceAssetRoutingAnchor(c.Request.Context(), service.SeedanceRequestOwner(c), sameChannelAs)
		if err != nil {
			return 0, err
		}
		if anchor.ChannelID <= 0 {
			return 0, service.ErrSeedanceAssetLibrary
		}
		source = anchor.ChannelID
	}
	constraints := service.GetChannelConstraints(c)
	if pin, pinned, _ := constraints.ResolvedPin(); pinned {
		if pin.ChannelId <= 0 {
			return 0, service.ErrSeedanceAssetAccessDenied
		}
		if source != 0 && source != pin.ChannelId {
			return 0, service.ErrSeedanceAssetChannel
		}
		source = pin.ChannelId
	}
	if groups == nil {
		group := common.GetContextKeyString(c, constant.ContextKeyUsingGroup)
		groups = []string{group}
		if group == "auto" {
			groups = service.GetRequestAutoGroups(c, common.GetContextKeyString(c, constant.ContextKeyUserGroup))
		}
	}
	routes, err := model.SeedanceAssetRoutes(c.Request.Context(), groups, publicModel, source)
	if err != nil {
		return 0, service.ErrSeedanceAssetLibrary
	}
	filters := slices.Clone(constraints.Filters)
	filters = append(filters, dto.ChannelFilter{Kind: dto.FilterSeedanceVideo})
	byModel := make(map[string][]int)
	denied := false
	for _, route := range routes {
		// A case-insensitive database collation must not grant an unpublished alias.
		if publicModel != "" && publicModel != route.PublicModel {
			continue
		}
		if !service.SeedanceAssetChannelSupported(&route.Channel) {
			continue
		}
		if ok, _ := model.ChannelSatisfiesFilters(&route.Channel, route.PublicModel, filters); !ok {
			continue
		}
		if limited && !TokenModelLimitAllows(limits, route.PublicModel) {
			denied = true
			continue
		}
		byModel[route.PublicModel] = append(byModel[route.PublicModel], route.Channel.Id)
	}

	// The asset request incurs no video charge. Use the existing personal
	// channel-grant intersection without requiring a video procurement balance.
	grants, err := model.LoadPersonalDisplayPricings(c.GetInt("id"), slices.Collect(maps.Keys(byModel)))
	if err != nil {
		if errors.Is(err, model.ErrResellerForbidden) || errors.Is(err, model.ErrResellerAgentDisabled) || errors.Is(err, model.ErrResellerCustomerDisabled) {
			return 0, service.ErrSeedanceAssetAccessDenied
		}
		return 0, service.ErrSeedanceAssetLibrary
	}
	allowed := make(map[int]bool)
	for name, channelIDs := range byModel {
		for _, id := range channelIDs {
			if grants[name].RestrictsChannels() {
				if _, ok := grants[name].Channels[id]; !ok {
					denied = true
					continue
				}
			}
			allowed[id] = true
			if catalog != nil {
				catalog[name] = struct{}{}
			}
		}
	}
	if catalog != nil {
		return 0, nil
	}
	if len(allowed) == 0 {
		if source != 0 {
			channel, err := model.GetChannelById(source, false)
			if err != nil || !service.SeedanceAssetChannelSupported(channel) {
				return 0, service.ErrSeedanceAssetLibrary
			}
		}
		if denied || (source != 0 && publicModel == "") {
			return 0, service.ErrSeedanceAssetAccessDenied
		}
		if sameChannelAs != "" {
			return 0, service.ErrSeedanceAssetChannel
		}
		return 0, service.ErrSeedanceAssetLibrary
	}
	ids := slices.Collect(maps.Keys(allowed))
	if len(ids) == 1 {
		return ids[0], nil
	}
	if publicModel == "" {
		return 0, service.ErrSeedanceAssetModelRequired
	}
	filters = append(filters, dto.ChannelFilter{Kind: dto.FilterSeedanceAsset, AllowedChannelIDs: ids})
	for _, group := range groups {
		channel, err := model.GetRandomSatisfiedChannel(group, publicModel, 0, filters)
		if err != nil {
			return 0, service.ErrSeedanceAssetLibrary
		}
		if channel != nil {
			return channel.Id, nil
		}
	}
	return 0, service.ErrSeedanceAssetLibrary
}
