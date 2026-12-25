package model

import (
	"slices"
	"strings"

	"github.com/QuantumNous/new-api/setting/ratio_setting"
	"gorm.io/gorm"
)

func pricingOrganizationID(tx *gorm.DB, userID int) (int, error) {
	var members []OrganizationMember
	if err := tx.Where("user_id = ? AND left_at = 0", userID).Limit(2).Find(&members).Error; err != nil {
		return 0, err
	}
	switch len(members) {
	case 0:
		return 0, nil
	case 1:
		if members[0].OrganizationId <= 0 {
			return 0, ErrResellerDataCorrupt
		}
		return members[0].OrganizationId, nil
	default:
		return 0, ErrResellerDataCorrupt
	}
}

// MarkOrganizationChannelBlocks annotates only the models already visible in
// the personal editor. These inherited blocks never enter a personal draft.
func MarkOrganizationChannelBlocks(tx *gorm.DB, userID int, candidates []RealtimePricingCandidate) error {
	id, err := pricingOrganizationID(tx, userID)
	if err != nil || id == 0 {
		return err
	}
	org, err := ReadRealtimePricing(tx, "organization", id)
	if err != nil || org.Mode != PricingModeDiscounts {
		return err
	}
	byModel := make(map[string][]int)
	for i, channel := range candidates {
		for name := range strings.SplitSeq(channel.Models, ",") {
			if name == "" {
				continue
			}
			ids, seen := byModel[name]
			if !seen {
				ids = org.matchingRule(name, ratio_setting.RoutingMatchModelName(name)).ExcludedChannelIDs
				byModel[name] = ids
			}
			if _, blocked := slices.BinarySearch(ids, channel.ID); blocked {
				candidates[i].OrganizationBlockedModels = append(candidates[i].OrganizationBlockedModels, name)
			}
		}
	}
	return nil
}

// Match only active rules. Exact model names take precedence over routing
// aliases, and both take precedence over the model family.
func (config *RealtimePricingConfig) matchingRule(model, routingName string) RealtimePricingItem {
	var selected RealtimePricingItem
	for _, item := range config.Items {
		if item.Disabled {
			continue
		}
		if item.Scope == pricingScopeFamily {
			if selected.Model == "" && item.Model == pricingFamily(routingName) {
				selected = item
			}
			continue
		}
		if item.Model == model {
			return item
		}
		if item.Model == routingName {
			selected = item
		}
	}
	return selected
}

// A personal rate can override an organization's rate, but cannot reopen a
// blocked channel. Keep stored rules intact when deriving a member's scope.
func (rule RealtimePricingItem) withOrganizationBlocks(blocked []int) RealtimePricingItem {
	if len(blocked) == 0 {
		return rule
	}
	if len(rule.ExcludedChannelIDs) == 0 {
		rule.ExcludedChannelIDs = blocked
		return rule
	}
	ids := slices.Concat(rule.ExcludedChannelIDs, blocked)
	slices.Sort(ids)
	rule.ExcludedChannelIDs = slices.Compact(ids)
	return rule
}
