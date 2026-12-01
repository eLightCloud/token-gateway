package model

import (
	"crypto/sha256"
	"fmt"
	"slices"

	"github.com/QuantumNous/new-api/types"
	"gorm.io/gorm"
)

// Procurement prices have six decimal places. A derived charge must keep that
// precision even when the customer editor accepts only two decimal places.
const resellerDerivedPricingVersion = 3

type ResellerPromotionFloorError struct {
	Model   string
	Minimum string
}

func (e *ResellerPromotionFloorError) Error() string {
	return fmt.Sprintf("customer ratio for %s must be at least %s", e.Model, e.Minimum)
}

func (e *ResellerPromotionFloorError) Unwrap() error { return ErrResellerInvalid }

func resellerPromotionMinimum(procurement int64, realtime bool) int64 {
	step := int64(1)
	if realtime {
		step = ResellerRatioScale / 100
	}
	minimum := max(step, procurement-ResellerRatioScale/10)
	return (minimum + step - 1) / step * step
}

func resellerLegacyCustomerPrice(row ResellerModelConfig, procurement int64) types.PersonalChannelPrice {
	price := types.PersonalChannelPrice{CustomerRatio: row.Ratio, AgentRatio: procurement}
	if row.Ratio == ResellerRatioScale && !row.hasConfiguredProcurementBaseRatio() {
		price.CustomerRatio = procurement
		price.Source = "agent"
		price.PricingVersion = resellerDerivedPricingVersion
	} else {
		price.CustomerRatio = max(row.Ratio, resellerPromotionMinimum(procurement, false))
		if price.CustomerRatio > maxResellerConsumptionRatio {
			price.Source = "user"
			price.PricingVersion = resellerDerivedPricingVersion
		}
	}
	return price
}

func validateLegacyResellerPromotion(item ResellerConfigItem, prior ResellerModelConfig, existed, configured bool, ratio, procurement int64) error {
	if existed && prior.Ratio == ratio && configured == prior.hasConfiguredProcurementBaseRatio() && (prior.Authorized || !item.Authorized) {
		return nil
	}
	minimum := resellerPromotionMinimum(procurement, false)
	if ratio < minimum {
		return &ResellerPromotionFloorError{Model: item.Model, Minimum: formatPersonalRatio(minimum)}
	}
	return nil
}

func resellerRealtimeMinimum(snapshot *types.PersonalPricingSnapshot, channels []int) int64 {
	var highest int64
	if snapshot != nil {
		for _, id := range channels {
			highest = max(highest, snapshot.Channels[id].AgentRatio)
		}
	}
	return resellerPromotionMinimum(highest, true)
}

func applyResellerRealtimePromotion(snapshot *types.PersonalPricingSnapshot, rule RealtimePricingItem, price types.PersonalChannelPrice) {
	if rule.Model == "" {
		for id, old := range snapshot.Channels {
			snapshot.Channels[id] = types.PersonalChannelPrice{
				CustomerRatio: old.AgentRatio, AgentRatio: old.AgentRatio,
				Source: "agent", PricingVersion: resellerDerivedPricingVersion,
			}
		}
		return
	}
	price.CustomerRatio = max(price.CustomerRatio, resellerRealtimeMinimum(snapshot, rule.ChannelIDs))
	selected := make(map[int]types.PersonalChannelPrice)
	for _, id := range rule.ChannelIDs {
		if old, ok := snapshot.Channels[id]; ok {
			price.AgentRatio = old.AgentRatio
			selected[id] = price
		}
	}
	snapshot.Channels = selected
}

// An explicit procurement price restricts the model to configured channels.
func resellerGrantedPrices(grants []ResellerModelConfig) (map[string]map[int]int64, error) {
	scope := configuredResellerChannels(grants, true)
	result := make(map[string]map[int]int64)
	for _, row := range grants {
		if row.ModelKey != fmt.Sprintf("%x", sha256.Sum256([]byte(row.Model))) || row.Ratio < 1 || row.Ratio > maxResellerProcurementRatio {
			return nil, ErrResellerDataCorrupt
		}
		if !row.Authorized || (len(scope[row.Model]) > 0 && !scope[row.Model][row.ChannelID]) {
			continue
		}
		if result[row.Model] == nil {
			result[row.Model] = make(map[int]int64)
		}
		result[row.Model][row.ChannelID] = row.Ratio
	}
	return result, nil
}

func loadResellerCustomerPriceChannels(tx *gorm.DB, customerID, agentID int) (map[string]*types.PersonalPricingSnapshot, error) {
	var grants, own []ResellerModelConfig
	if err := tx.Where("user_id = ?", agentID).Find(&grants).Error; err != nil {
		return nil, err
	}
	parent, err := resellerGrantedPrices(grants)
	if err != nil {
		return nil, err
	}
	if err := tx.Where("user_id = ? AND authorized = ?", customerID, true).Find(&own).Error; err != nil {
		return nil, err
	}
	result := make(map[string]*types.PersonalPricingSnapshot)
	for _, row := range own {
		if row.ModelKey != fmt.Sprintf("%x", sha256.Sum256([]byte(row.Model))) {
			return nil, ErrResellerDataCorrupt
		}
		ratio, ok := parent[row.Model][row.ChannelID]
		if !ok {
			continue
		}
		snapshot := result[row.Model]
		if snapshot == nil {
			snapshot = &types.PersonalPricingSnapshot{Model: row.Model, UserID: customerID, AgentUserID: agentID, Channels: map[int]types.PersonalChannelPrice{}}
			result[row.Model] = snapshot
		}
		snapshot.Channels[row.ChannelID] = types.PersonalChannelPrice{AgentRatio: ratio}
	}
	return result, nil
}

func validateResellerRealtimePromotions(tx *gorm.DB, customerID int, items, previous []RealtimePricingItem) error {
	identity, err := GetResellerIdentity(tx, customerID)
	if err != nil || identity == nil || identity.Kind != "agent_customer" {
		return err
	}
	channels, err := loadResellerCustomerPriceChannels(tx, customerID, identity.AgentUserID)
	if err != nil {
		return err
	}
	before := make(map[string]RealtimePricingItem, len(previous))
	for _, item := range previous {
		before[item.Model] = item
	}
	for _, item := range items {
		old := before[item.Model]
		if item.Ratio == old.Ratio && (item.Disabled || !old.Disabled) && slices.Equal(item.ChannelIDs, old.ChannelIDs) {
			continue
		}
		minimum := resellerRealtimeMinimum(channels[item.Model], item.ChannelIDs)
		ratio, err := ParseRealtimePricingRatio(item.Ratio)
		if err != nil {
			return err
		}
		if ratio < minimum {
			return &ResellerPromotionFloorError{Model: item.Model, Minimum: formatPersonalRatio(minimum)}
		}
	}
	return nil
}
