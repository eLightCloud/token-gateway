package model

import (
	"database/sql"
	"fmt"
	"slices"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/types"
	"gorm.io/gorm"
)

type RealtimePricingCandidate struct {
	OrganizationBlockedModels []string `json:"organization_blocked_models,omitempty"`
	ID                        int      `json:"id"`
	Name                      string   `json:"name"`
	Status                    int      `json:"status"`
	Models                    string   `json:"models"`
}

func RealtimePricingCandidates(tx *gorm.DB, operator int) ([]RealtimePricingCandidate, error) {
	var actor User
	if err := tx.First(&actor, operator).Error; err != nil {
		return nil, err
	}
	if actor.ResellerKind != "agent" {
		var channels []Channel
		if err := channelRoutingModelQuery(tx).Order("id").Find(&channels).Error; err != nil {
			return nil, err
		}
		result := make([]RealtimePricingCandidate, 0, len(channels))
		for _, ch := range channels {
			result = append(result, RealtimePricingCandidate{ID: ch.Id, Name: ch.Name, Status: ch.Status, Models: strings.Join(ch.GetRoutingModels(), ",")})
		}
		return result, nil
	}
	var grants []ResellerModelConfig
	if err := tx.Where("user_id = ? AND authorized = ?", operator, true).Find(&grants).Error; err != nil {
		return nil, err
	}
	byChannel := map[int]map[string]bool{}
	var ids []int
	for _, g := range grants {
		if byChannel[g.ChannelID] == nil {
			ids = append(ids, g.ChannelID)
			byChannel[g.ChannelID] = make(map[string]bool)
		}
		byChannel[g.ChannelID][g.Model] = true
	}
	var channels []Channel
	if err := channelRoutingModelQuery(tx).Where("id IN ?", ids).Order("id").Find(&channels).Error; err != nil {
		return nil, err
	}
	result := []RealtimePricingCandidate{}
	for _, ch := range channels {
		var models []string
		for _, name := range ch.GetRoutingModels() {
			if byChannel[ch.Id][name] {
				models = append(models, name)
			}
		}
		if len(models) > 0 {
			result = append(result, RealtimePricingCandidate{ID: ch.Id, Name: ch.Name, Status: ch.Status, Models: strings.Join(models, ",")})
		}
	}
	return result, nil
}

type RealtimePricingPreviewRow struct {
	Model       string `json:"model"`
	ChannelID   int    `json:"channel_id"`
	Ratio       string `json:"ratio"`
	Source      string `json:"source"`
	Unavailable bool   `json:"unavailable,omitempty"`
	Excluded    bool   `json:"excluded,omitempty"`
}
type RealtimePricingPreview struct {
	GroupStatus          []RealtimePricingGroupStatus `json:"group_status,omitempty"`
	Rows                 []RealtimePricingPreviewRow  `json:"rows"`
	UnavailableModels    []string                     `json:"unavailable_models,omitempty"`
	UserRevision         int64                        `json:"user_revision"`
	OrganizationRevision int64                        `json:"organization_revision"`
	OrganizationID       int                          `json:"organization_id"`
	UserID               int                          `json:"user_id"`
	GeneratedAt          int64                        `json:"generated_at"`
}

func PreviewRealtimePricing(operator int, subject string, id int, items []RealtimePricingItem, userGroups func(string) []string) (*RealtimePricingPreview, error) {
	return PreviewRealtimePricingDraft(operator, subject, id, RealtimePricingInput{Items: items}, userGroups)
}

func PreviewRealtimePricingDraft(operator int, subject string, id int, input RealtimePricingInput, userGroups func(string) []string) (*RealtimePricingPreview, error) {
	items := input.Items
	if len(items) > 10000 {
		return nil, ErrResellerInvalid
	}
	seen := map[string]bool{}
	for _, item := range items {
		if _, err := ParseRealtimePricingRatio(item.Ratio); err != nil || item.Model == "" || len(item.Model) > 512 || seen[item.Model] || len(item.ChannelIDs) > 10000 || (subject != "user" && item.Disabled) {
			return nil, ErrResellerInvalid
		}
		seen[item.Model] = true
	}
	options := &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true}
	if common.UsingMainDatabase(common.DatabaseTypeSQLite) {
		options = &sql.TxOptions{Isolation: sql.LevelSerializable}
	}
	result := &RealtimePricingPreview{Rows: []RealtimePricingPreviewRow{}, GeneratedAt: common.GetTimestamp()}
	err := DB.Transaction(func(tx *gorm.DB) error {
		if err := AuthorizeRealtimePricing(tx, operator, subject, id); err != nil {
			return err
		}
		personal := &RealtimePricingConfig{Items: []RealtimePricingItem{}}
		organization := &RealtimePricingConfig{Items: []RealtimePricingItem{}}
		var err error
		userID := 0
		if subject == "user" {
			userID = id
		} else {
			result.OrganizationID = id
		}
		result.UserID = userID
		if userID > 0 {
			personal, err = ReadRealtimePricing(tx, "user", userID)
			if err != nil {
				return err
			}
			result.OrganizationID, err = pricingOrganizationID(tx, userID)
			if err != nil {
				return err
			}
		}
		if result.OrganizationID > 0 {
			organization, err = ReadRealtimePricing(tx, "organization", result.OrganizationID)
			if err != nil {
				return err
			}
		}
		result.UserRevision = personal.Revision
		result.OrganizationRevision = organization.Revision
		target := organization
		if subject == "user" {
			target = personal
		}
		if err := input.validateMode(tx, subject, id, target.Mode); err != nil {
			return err
		}
		candidates, err := RealtimePricingCandidates(tx, operator)
		if err != nil {
			return err
		}
		if err := input.prepareDiscountExclusions(target, candidates); err != nil {
			return err
		}
		target.Mode, target.Items = input.Mode, input.Items
		var customer User
		if userID > 0 {
			if err := tx.First(&customer, userID).Error; err != nil {
				return err
			}
		}
		var groups []string
		if userID > 0 && userGroups != nil {
			groups = userGroups(customer.Group)
		}
		channelIDs := make([]int, 0, len(candidates))
		for _, ch := range candidates {
			channelIDs = append(channelIDs, ch.ID)
		}
		availability, err := loadPricingChannelAvailability(tx, channelIDs, groups)
		if err != nil {
			return err
		}
		// Preview rows include inherited pricing, but save warnings only cover
		// enabled rules in the draft being saved.
		draftModels := target.previewModels(candidates)
		blocked := make(map[string]bool, len(draftModels))
		for _, item := range draftModels {
			if !item.Disabled {
				blocked[item.Model] = true
			}
		}
		var customerPrices map[string]*types.PersonalPricingSnapshot
		customerExclusions := make(map[string][]int)
		if customer.ResellerKind == "agent_customer" {
			identity, err := GetResellerIdentity(tx, userID)
			if err != nil {
				return err
			}
			if identity == nil {
				return ErrResellerDataCorrupt
			}
			customerPrices, err = loadResellerCustomerPriceChannels(tx, userID, identity.AgentUserID)
			if err != nil {
				return err
			}
			for name, snapshot := range customerPrices {
				rule, price, err := effectiveRealtimeModelRule(personal, organization, name)
				if err != nil {
					return err
				}
				for _, id := range rule.ExcludedChannelIDs {
					if _, granted := snapshot.Channels[id]; granted && (rule.Scope != "" || slices.Contains(rule.ChannelIDs, id)) {
						customerExclusions[name] = append(customerExclusions[name], id)
					}
				}
				applyRealtimeModelScope(snapshot, rule, price)
			}
		}
		for _, ch := range candidates {
			for name := range strings.SplitSeq(ch.Models, ",") {
				if name == "" {
					continue
				}
				var price types.PersonalChannelPrice
				var excluded bool
				if customer.ResellerKind == "agent_customer" {
					snapshot := customerPrices[name]
					if snapshot == nil {
						continue
					}
					var ok bool
					_, excluded = slices.BinarySearch(customerExclusions[name], ch.ID)
					if price, ok = snapshot.Channels[ch.ID]; !ok && !excluded {
						continue
					}
				} else {
					var rule RealtimePricingItem
					rule, price, err = effectiveRealtimeModelRule(personal, organization, name)
					if err != nil {
						return err
					}
					if rule.Model != "" && rule.Scope == "" && !slices.Contains(rule.ChannelIDs, ch.ID) {
						continue
					}
					if subject == "organization" && rule.Model == "" {
						continue
					}
					_, excluded = slices.BinarySearch(rule.ExcludedChannelIDs, ch.ID)
					if _, original := slices.BinarySearch(rule.OriginalPriceChannelIDs, ch.ID); original {
						price = realtimeSystemPrice()
					}
				}
				if excluded {
					result.Rows = append(result.Rows, RealtimePricingPreviewRow{Model: name, ChannelID: ch.ID, Unavailable: true, Excluded: true})
					continue
				}
				unavailable := !availability.includes(name, ch.ID)
				if !unavailable {
					delete(blocked, name)
				}
				result.Rows = append(result.Rows, RealtimePricingPreviewRow{Model: name, ChannelID: ch.ID, Ratio: formatPersonalRatio(price.CustomerRatio), Source: price.Source, Unavailable: unavailable})
			}
		}
		for name := range blocked {
			result.UnavailableModels = append(result.UnavailableModels, name)
		}
		slices.Sort(result.UnavailableModels)
		if subject == "organization" {
			result.GroupStatus, err = organizationPricingGroupStatus(tx, draftModels, candidates)
		}
		return err
	}, options)
	return result, err
}

// Legacy rows remain authorization data after the consumption cutover.
func validateRealtimeAuthorizationWrite(tx *gorm.DB, userID int, input ResellerConfigInput) error {
	var previous []ResellerModelConfig
	if err := tx.Where("user_id = ?", userID).Find(&previous).Error; err != nil {
		return err
	}
	for _, item := range input.Items {
		ratio := item.Ratio
		if ratio == "" {
			ratio = "1"
		}
		parsed, err := parseResellerRatio(ratio, maxResellerProcurementRatio)
		if err != nil {
			return err
		}
		old := int64(ResellerRatioScale)
		configured := false
		for _, row := range previous {
			if row.Model == item.Model && row.ChannelID == item.ChannelID {
				old = row.Ratio
				configured = row.hasConfiguredProcurementBaseRatio()
				break
			}
		}
		baseConfigured, err := procurementBaseRatioConfigured(item, parsed, configured, true)
		if err != nil {
			return err
		}
		if parsed != old || baseConfigured != configured {
			return fmt.Errorf("%w: consumption ratio moved to realtime pricing", ErrResellerConflict)
		}
	}
	return nil
}
