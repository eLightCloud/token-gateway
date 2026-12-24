package model

import (
	"slices"
	"strings"

	"github.com/QuantumNous/new-api/setting/ratio_setting"
	"github.com/QuantumNous/new-api/types"
)

// A missing field from an older editor keeps the same rule's exceptions.
// Sending an explicit empty list restores the discount on every channel.
func (input *RealtimePricingInput) prepareDiscountExclusions(previous *RealtimePricingConfig, candidates []RealtimePricingCandidate) error {
	if input.Mode != PricingModeDiscounts {
		return nil
	}
	prior := previous.Items
	if previous.Mode != PricingModeDiscounts {
		prior = previous.InactiveItems
	}
	type target struct{ scope, model string }
	saved := make(map[target][]int)
	for _, rule := range prior {
		if len(rule.ExcludedChannelIDs) > 0 {
			saved[target{rule.Scope, rule.Model}] = rule.ExcludedChannelIDs
		}
	}

	// Only index rules with new exceptions. An old exception may be retained
	// or removed after its channel has stopped offering the model.
	pending := make(map[target]map[int]bool)
	input.Items = slices.Clone(input.Items)
	for i, item := range input.Items {
		key := target{item.Scope, item.Model}
		ids := item.ExcludedChannelIDs
		if ids == nil {
			input.Items[i].ExcludedChannelIDs = saved[key]
			continue
		}
		if len(ids) == 0 {
			continue
		}
		ids = slices.Sorted(slices.Values(ids))
		for j, id := range ids {
			if id <= 0 || j > 0 && ids[j-1] == id {
				return ErrResellerInvalid
			}
		}
		input.Items[i].ExcludedChannelIDs = ids
		remaining := make(map[int]bool, len(ids))
		for _, id := range ids {
			remaining[id] = true
		}
		for _, id := range saved[key] {
			delete(remaining, id)
		}
		if len(remaining) > 0 {
			pending[key] = remaining
		}
	}
	if len(pending) == 0 {
		return nil
	}
	for _, ch := range candidates {
		for name := range strings.SplitSeq(ch.Models, ",") {
			delete(pending[target{pricingScopeModel, name}], ch.ID)
			family := pricingFamily(ratio_setting.RoutingMatchModelName(name))
			delete(pending[target{pricingScopeFamily, family}], ch.ID)
		}
	}
	for _, remaining := range pending {
		if len(remaining) > 0 {
			return ErrResellerForbidden
		}
	}
	return nil
}

func realtimeSystemPrice() types.PersonalChannelPrice {
	return types.PersonalChannelPrice{CustomerRatio: ResellerRatioScale, AgentRatio: ResellerRatioScale, Source: "system"}
}

// Only granted channels may receive either price. Compute the promotion
// floor without the excluded procurement rates, then retain those grants at
// the same price they would have without a promotion.
func applyResellerDiscount(snapshot *types.PersonalPricingSnapshot, rule RealtimePricingItem, price types.PersonalChannelPrice) {
	granted := snapshot.Channels
	rule.ChannelIDs = make([]int, 0, len(granted))
	for id := range granted {
		if _, excluded := slices.BinarySearch(rule.ExcludedChannelIDs, id); !excluded {
			rule.ChannelIDs = append(rule.ChannelIDs, id)
		}
	}
	applyResellerRealtimePromotion(snapshot, rule, price)
	for _, id := range rule.ExcludedChannelIDs {
		if old, ok := granted[id]; ok {
			snapshot.Channels[id] = resellerBasePrice(old.AgentRatio)
		}
	}
}

func resellerBasePrice(ratio int64) types.PersonalChannelPrice {
	return types.PersonalChannelPrice{
		CustomerRatio: ratio, AgentRatio: ratio, Source: "agent", PricingVersion: resellerDerivedPricingVersion,
	}
}
