package model

import (
	"slices"
	"strings"

	"github.com/QuantumNous/new-api/common"
)

// Keep the existing array for channel allowlists and block-only discounts.
// Only discounts with a second kind of exception need the object format.
type discountChannelPolicy struct {
	Blocked       []int `json:"excluded_channel_ids"`
	OriginalPrice []int `json:"original_price_channel_ids"`
}

func (item RealtimePricingItem) marshalChannelScope() ([]byte, error) {
	if len(item.OriginalPriceChannelIDs) > 0 {
		return common.Marshal(discountChannelPolicy{
			Blocked:       append([]int{}, item.ExcludedChannelIDs...),
			OriginalPrice: item.OriginalPriceChannelIDs,
		})
	}
	if len(item.ExcludedChannelIDs) > 0 {
		return common.Marshal(item.ExcludedChannelIDs)
	}
	return common.Marshal(item.ChannelIDs)
}

func (item *RealtimePricingItem) readChannelScope(raw string) bool {
	if item.Scope == "" {
		if common.UnmarshalJsonStr(raw, &item.ChannelIDs) != nil || len(item.ChannelIDs) == 0 {
			return false
		}
		seen := make(map[int]bool, len(item.ChannelIDs))
		for _, id := range item.ChannelIDs {
			if id <= 0 || seen[id] {
				return false
			}
			seen[id] = true
		}
		return true
	}

	var policy discountChannelPolicy
	if strings.HasPrefix(strings.TrimSpace(raw), "{") {
		if common.UnmarshalJsonStr(raw, &policy) != nil || len(policy.OriginalPrice) == 0 {
			return false
		}
	} else if common.UnmarshalJsonStr(raw, &policy.Blocked) != nil {
		return false
	}
	if policy.Blocked == nil {
		return false
	}
	item.ChannelIDs = []int{}
	if len(policy.Blocked) > 0 {
		item.ExcludedChannelIDs = policy.Blocked
	}
	item.OriginalPriceChannelIDs = policy.OriginalPrice
	return item.validDiscountChannels()
}

// Both lists are searched by channel ID during routing and pricing. A rule
// cannot declare the same channel both blocked and available at full price.
func (item RealtimePricingItem) validDiscountChannels() bool {
	if len(item.ExcludedChannelIDs)+len(item.OriginalPriceChannelIDs) > 10000 {
		return false
	}
	for _, ids := range [][]int{item.ExcludedChannelIDs, item.OriginalPriceChannelIDs} {
		for i, id := range ids {
			if id <= 0 || i > 0 && ids[i-1] >= id {
				return false
			}
		}
	}
	for _, id := range item.OriginalPriceChannelIDs {
		if _, blocked := slices.BinarySearch(item.ExcludedChannelIDs, id); blocked {
			return false
		}
	}
	return true
}

// An omitted list inherits that kind of exception independently. A retired
// channel may keep its existing policy, but cannot be assigned a new one.
func (item *RealtimePricingItem) prepareDiscountChannels(saved RealtimePricingItem) (map[int]bool, error) {
	if item.ExcludedChannelIDs == nil {
		item.ExcludedChannelIDs = saved.ExcludedChannelIDs
	} else {
		item.ExcludedChannelIDs = slices.Sorted(slices.Values(item.ExcludedChannelIDs))
	}
	if item.OriginalPriceChannelIDs == nil {
		item.OriginalPriceChannelIDs = saved.OriginalPriceChannelIDs
	} else {
		item.OriginalPriceChannelIDs = slices.Sorted(slices.Values(item.OriginalPriceChannelIDs))
	}
	if !item.validDiscountChannels() {
		return nil, ErrResellerInvalid
	}
	var pending map[int]bool
	for _, list := range []struct{ current, previous []int }{
		{item.ExcludedChannelIDs, saved.ExcludedChannelIDs},
		{item.OriginalPriceChannelIDs, saved.OriginalPriceChannelIDs},
	} {
		for _, id := range list.current {
			if _, exists := slices.BinarySearch(list.previous, id); exists {
				continue
			}
			if pending == nil {
				pending = make(map[int]bool)
			}
			pending[id] = true
		}
	}
	return pending, nil
}
