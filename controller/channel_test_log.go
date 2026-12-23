package controller

import (
	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/middleware"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
)

// Only expose diagnostic fields. Neither the raw upstream response nor its
// cost reference belongs in the channel test API.
type channelTestLog struct {
	service.ChannelTestUsage
	At              int64  `json:"at"`
	RequestID       string `json:"request_id"`
	ChargedQuota    int    `json:"charged_quota"`
	ProviderCostUSD string `json:"provider_cost_usd,omitempty"`
}

func (result testResult) usageLog(viewer *gin.Context) *channelTestLog {
	if result.info == nil {
		return nil
	}
	// Even a failed response can have a provider receipt. The gateway never
	// charges the account for a diagnostic.
	log := &channelTestLog{
		ChannelTestUsage: service.EstimateChannelTestUsage(result.context, result.info, result.usage),
		At:               result.info.StartTime.Unix(),
		RequestID:        result.info.RequestId,
		ChargedQuota:     0,
	}
	cost := result.cost
	if viewer == nil || cost == nil || cost.Source != "provider" || cost.Currency != "USD" {
		return log
	}
	if _, ok := middleware.GetSessionAuthIdentity(viewer); ok && viewer.GetInt("role") == common.RoleRootUser {
		log.ProviderCostUSD = cost.Original
	}
	return log
}
