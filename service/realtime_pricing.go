package service

import (
	"github.com/QuantumNous/new-api/model"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/types"
)

func appendRealtimeRequestPricingLog(other *model.LogOther, info *relaycommon.RelayInfo) {
	if info.PersonalPricing == nil {
		return
	}
	price, ok := info.PersonalPricing.PriceForChannel(info.ChannelId)
	if !ok {
		if info.PersonalPricing.RestrictsChannels() {
			return
		}
		price.CustomerRatio = model.ResellerRatioScale
	}
	other.SetPublic("personal_ratio", float64(price.CustomerRatio)/float64(model.ResellerRatioScale))
	attachRealtimePricingLog(other, &types.PersonalBillingFact{PricingVersion: personalPricingVersion(price, info.PersonalPricing), PricingSource: personalPricingSource(price, info.PersonalPricing), PricingRevision: price.Revision})
}

func personalPricingVersion(price types.PersonalChannelPrice, snapshot *types.PersonalPricingSnapshot) int {
	if price.PricingVersion != 0 {
		return price.PricingVersion
	}
	if snapshot.Realtime == nil {
		return 0
	}
	return snapshot.Realtime.Version
}
func personalPricingOrganization(snapshot *types.PersonalPricingSnapshot) int {
	if snapshot.Realtime == nil {
		return 0
	}
	return snapshot.Realtime.OrganizationID
}
func personalPricingSource(price types.PersonalChannelPrice, snapshot *types.PersonalPricingSnapshot) string {
	if price.Source != "" {
		return price.Source
	}
	if snapshot.Realtime == nil {
		return ""
	}
	return "system"
}
func attachRealtimePricingLog(other *model.LogOther, fact *types.PersonalBillingFact) {
	if other == nil || fact.PricingVersion == 0 {
		return
	}
	other.SetPublic("pricing_source", fact.PricingSource)
	other.SetPublic("pricing_revision", fact.PricingRevision)
	other.SetPublic("pricing_version", fact.PricingVersion)
}
