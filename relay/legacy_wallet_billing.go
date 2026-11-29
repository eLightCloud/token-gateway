package relay

import (
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relay/helper"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
)

// PrepareLegacyPaidGroupBilling restores the pre-consume barrier when a
// free initial group had no session and routing selects a paid attempt.
func PrepareLegacyPaidGroupBilling(c *gin.Context, info *relaycommon.RelayInfo) *types.NewAPIError {
	if info.Billing != nil || info.PersonalPricing != nil || info.TieredBillingSnapshot != nil || !info.PriceData.FreeModel {
		return nil
	}
	paid, apiErr := helper.RefreshLegacyPaidGroupQuota(info)
	if apiErr != nil || !paid {
		return apiErr
	}
	return service.PreConsumeBilling(c, info.PriceData.QuotaToPreConsume, info)
}
