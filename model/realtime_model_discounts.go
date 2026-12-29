package model

import (
	"crypto/sha256"
	"fmt"
	"slices"
	"strings"

	"github.com/QuantumNous/new-api/setting/ratio_setting"
	"gorm.io/gorm"
)

const (
	PricingModeChannels  = "channels"
	PricingModeDiscounts = "discounts"
	pricingScopeFamily   = "family"
	pricingScopeModel    = "model"
)

type RealtimePricingFamily struct {
	Key           string   `json:"key"`
	Models        []string `json:"models"`
	RetiredModels []string `json:"retired_models,omitempty"`
}

// The empty scope is the original channel-bound wire format. In particular,
// a missing channel list on an old rule never means "all channels".
func (item RealtimePricingItem) pricingMode() string {
	switch item.Scope {
	case "":
		if len(item.ChannelIDs) > 0 && len(item.ExcludedChannelIDs) == 0 && len(item.OriginalPriceChannelIDs) == 0 {
			return PricingModeChannels
		}
	case pricingScopeModel, pricingScopeFamily:
		if len(item.ChannelIDs) == 0 && len(item.ExcludedChannelIDs)+len(item.OriginalPriceChannelIDs) <= 10000 {
			return PricingModeDiscounts
		}
	}
	return ""
}

// Discount families use the gateway's public name before channel mapping. A
// provider namespace is not part of the family. Never match a substring or
// treat an invoice's per-model fallback as a new family.
func pricingFamily(name string) string {
	name = name[strings.LastIndexByte(name, '/')+1:]
	name = normalizeOrganizationInvoiceModelName(name)
	for _, family := range organizationInvoiceStandardCategories {
		if name == family.key {
			return family.key
		}
	}
	category := organizationInvoiceCategoryForModel(name)
	if category.fallback {
		return ""
	}
	return category.key
}

// RealtimePricingFamilies is a preview only. A family rule stores explicit
// exceptions, never a snapshot of the models or eligible channels.
func RealtimePricingFamilies(candidates []RealtimePricingCandidate, config *RealtimePricingConfig) []RealtimePricingFamily {
	families := make([]RealtimePricingFamily, len(organizationInvoiceStandardCategories))
	byKey := make(map[string]*RealtimePricingFamily, len(families))
	for i, category := range organizationInvoiceStandardCategories {
		families[i] = RealtimePricingFamily{Key: category.key, Models: []string{}}
		byKey[category.key] = &families[i]
	}
	seen := map[string]bool{}
	for _, channel := range candidates {
		for model := range strings.SplitSeq(channel.Models, ",") {
			if model == "" || seen[model] {
				continue
			}
			seen[model] = true
			if family := byKey[pricingFamily(ratio_setting.RoutingMatchModelName(model))]; family != nil {
				family.Models = append(family.Models, model)
			}
		}
	}
	for _, rules := range [][]RealtimePricingItem{config.Items, config.InactiveItems} {
		for _, rule := range rules {
			if rule.Scope != pricingScopeModel || seen[rule.Model] {
				continue
			}
			if family := byKey[pricingFamily(ratio_setting.RoutingMatchModelName(rule.Model))]; family != nil {
				family.RetiredModels = append(family.RetiredModels, rule.Model)
			}
		}
	}
	for i := range families {
		slices.Sort(families[i].Models)
	}
	return families
}

// Preserve legacy keys. A separate key space lets both modes retain the
// same model under the existing subject/model unique index.
func realtimeRuleKey(scope, model string) string {
	if scope != "" {
		model = "\xff" + scope + "\x00" + model
	}
	return fmt.Sprintf("%x", sha256.Sum256([]byte(model)))
}

func realtimeLookupKeys(mode string, names []string) []string {
	keys := make([]string, 0, len(names))
	families := map[string]bool{}
	for _, name := range names {
		if mode == PricingModeChannels {
			keys = append(keys, realtimeRuleKey("", name))
			continue
		}
		keys = append(keys, realtimeRuleKey(pricingScopeModel, name))
		if key := pricingFamily(name); key != "" && !families[key] {
			families[key] = true
			keys = append(keys, realtimeRuleKey(pricingScopeFamily, key))
		}
	}
	return keys
}

// A single mode and revision belong to the entire subject. Omitted mode is
// accepted from old channel editors only while channel pricing is active.
func (input *RealtimePricingInput) validateMode(tx *gorm.DB, subject string, id int, current string) error {
	if input.Mode == "" {
		if current == PricingModeDiscounts {
			return ErrResellerConflict
		}
		input.Mode = PricingModeChannels
	}
	if input.Mode != PricingModeChannels && input.Mode != PricingModeDiscounts {
		return ErrResellerInvalid
	}
	if input.Mode == PricingModeDiscounts && subject == "user" {
		if err := RequireOrdinaryUser(tx, id); err != nil {
			return err
		}
	}
	families := map[string]bool{}
	for _, item := range input.Items {
		if item.pricingMode() != input.Mode {
			return ErrResellerInvalid
		}
		if item.Scope != pricingScopeFamily {
			continue
		}
		if item.Model == "" || pricingFamily(item.Model) != item.Model {
			return ErrResellerInvalid
		}
		if !item.Disabled {
			families[item.Model] = true
		}
	}
	if len(families) == 0 {
		return nil
	}
	for _, item := range input.Items {
		if item.Scope == pricingScopeModel && !item.Disabled && families[pricingFamily(ratio_setting.RoutingMatchModelName(item.Model))] {
			return ErrResellerInvalid
		}
	}
	return nil
}

// Expand families only for management availability checks. Pricing requests
// resolve the family directly, even for a model added after the last save.
func (config *RealtimePricingConfig) previewModels(candidates []RealtimePricingCandidate) []RealtimePricingItem {
	if config.Mode != PricingModeDiscounts {
		return config.Items
	}
	members := map[string][]string{}
	for _, family := range RealtimePricingFamilies(candidates, config) {
		members[family.Key] = family.Models
	}
	var items []RealtimePricingItem
	for _, rule := range config.Items {
		if rule.Disabled {
			continue
		}
		if rule.Scope != pricingScopeFamily || len(members[rule.Model]) == 0 {
			items = append(items, rule)
			continue
		}
		for _, name := range members[rule.Model] {
			item := rule
			item.Model = name
			items = append(items, item)
		}
	}
	return items
}
