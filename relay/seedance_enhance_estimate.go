package relay

import (
	"errors"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/types"
	"github.com/gin-gonic/gin"
)

// The normal task pricing path has already evaluated the enhancement expression
// for this attempt. The adaptor estimated the source independently when it built
// the validated V3 request. Reserve both using their own selected-channel rates.
func prepareSeedanceEnhanceEstimate(c *gin.Context, info *relaycommon.RelayInfo) error {
	if info.QuotaClamp != nil {
		return info.QuotaClamp
	}
	snapshot, err := service.LoadPersonalRequestPricing(c, info.UserId, info.OriginModelName)
	if err != nil {
		return err
	}
	selected := types.PersonalChannelPrice{CustomerRatio: model.ResellerRatioScale}
	if snapshot != nil {
		if row, ok := snapshot.PriceForChannel(info.ChannelId); ok {
			selected = row
		} else if snapshot.RestrictsChannels() {
			return model.ErrResellerForbidden
		}
		if selected.PricingVersion == 0 && snapshot.Realtime != nil {
			selected.PricingVersion = snapshot.Realtime.Version
		}
		if snapshot.AgentUserID == 0 {
			selected.AgentRatio = 0
		}
	}
	quote := info.SeedanceEstimate
	quote.Enhancement, err = model.SeedanceChargeForBase(info.PriceData.Quota, selected.CustomerRatio, selected.PricingVersion, selected.AgentRatio)
	if err == nil {
		var total model.SeedanceStageCharge
		total, err = quote.Totals()
		if err == nil {
			info.PriceData.Quota = total.Base
			if snapshot == nil {
				// Without a personal enhanced-model ledger, the ordinary funding
				// path debits this quota directly. The source can still have its
				// own customer-specific price.
				info.PriceData.Quota = total.Customer
			}
			info.PriceData.FreeModel = false
			info.ForcePreConsume = true
			return nil
		}
	}
	var clamp *common.QuotaClamp
	if errors.As(err, &clamp) {
		noteTaskQuotaClamp(info, clamp)
	}
	return err
}
