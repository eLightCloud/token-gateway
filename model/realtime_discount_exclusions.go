package model

import (
	"slices"
	"strings"

	"github.com/QuantumNous/new-api/setting/ratio_setting"
	"github.com/QuantumNous/new-api/types"
)

// A missing field from an older editor keeps the same rule's exceptions.
// An explicit empty list clears only that kind of exception.
func (input *RealtimePricingInput) prepareDiscountExclusions(previous *RealtimePricingConfig, candidates []RealtimePricingCandidate) error {
	if input.Mode != PricingModeDiscounts {
		return nil
	}
	prior := previous.Items
	if previous.Mode != PricingModeDiscounts {
		prior = previous.InactiveItems
	}
	type target struct{ scope, model string }
	saved := make(map[target]RealtimePricingItem)
	for _, rule := range prior {
		if len(rule.ExcludedChannelIDs)+len(rule.OriginalPriceChannelIDs) > 0 {
			saved[target{rule.Scope, rule.Model}] = rule
		}
	}

	// Only index rules with new exceptions. An old exception may be retained
	// or removed after its channel has stopped offering the model.
	pending := make(map[target]map[int]bool)
	input.Items = slices.Clone(input.Items)
	for i, item := range input.Items {
		key := target{item.Scope, item.Model}
		remaining, err := input.Items[i].prepareDiscountChannels(saved[key])
		if err != nil {
			return err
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

// Only participating grants set the promotion floor. Keep original prices
// for authorized exceptions without restoring a blocked or missing grant.
func applyResellerDiscount(snapshot *types.PersonalPricingSnapshot, rule RealtimePricingItem, price types.PersonalChannelPrice) {
	granted := snapshot.Channels
	rule.ChannelIDs = make([]int, 0, len(granted))
	for id := range granted {
		if _, blocked := slices.BinarySearch(rule.ExcludedChannelIDs, id); blocked {
			continue
		}
		if _, original := slices.BinarySearch(rule.OriginalPriceChannelIDs, id); !original {
			rule.ChannelIDs = append(rule.ChannelIDs, id)
		}
	}
	applyResellerRealtimePromotion(snapshot, rule, price)
	for _, id := range rule.OriginalPriceChannelIDs {
		if _, blocked := slices.BinarySearch(rule.ExcludedChannelIDs, id); blocked {
			continue
		}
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
