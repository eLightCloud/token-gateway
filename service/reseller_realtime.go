package service

import (
	"fmt"
	"github.com/QuantumNous/new-api/common"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/gin-gonic/gin"
	"sync"
)

type personalRealtimeReservation struct {
	mu   sync.Mutex
	base int
}

const personalRealtimeReservationKey = "reseller.realtime_reservation"

func InitRealtimeBillingReservation(c *gin.Context) {
	c.Set(personalRealtimeReservationKey, &personalRealtimeReservation{})
}

// The legacy Realtime increment writes wallets directly. Personal requests
// instead reserve the cumulative original-engine amount in their billing
// session; the ordinary final engine remains the sole settlement authority.
func reservePersonalRealtimeUsage(c *gin.Context, info *relaycommon.RelayInfo, usage *dto.RealtimeUsage) (int, error) {
	if info.UsePrice {
		return 0, nil
	}
	value, ok := c.Get(personalRealtimeReservationKey)
	if !ok || info.Billing == nil {
		return 0, fmt.Errorf("personal realtime reservation unavailable")
	}
	state := value.(*personalRealtimeReservation)
	quota, clamp := calculateAudioQuota(QuotaInfo{InputDetails: TokenDetails{TextTokens: usage.InputTokenDetails.TextTokens, AudioTokens: usage.InputTokenDetails.AudioTokens}, OutputDetails: TokenDetails{TextTokens: usage.OutputTokenDetails.TextTokens, AudioTokens: usage.OutputTokenDetails.AudioTokens}, ModelName: info.OriginModelName, UsePrice: info.UsePrice, ModelRatio: info.PriceData.ModelRatio, GroupRatio: info.PriceData.GroupRatioInfo.GroupRatio})
	noteQuotaClamp(info, clamp)
	if clamp != nil {
		return 0, clamp
	}
	return applyRealtimeReservation(info, state, quota, false)
}

func reserveRealtimeWalletQuota(c *gin.Context, info *relaycommon.RelayInfo, quota int) (int, error) {
	value, ok := c.Get(personalRealtimeReservationKey)
	if !ok {
		value = &personalRealtimeReservation{}
		c.Set(personalRealtimeReservationKey, value)
	}
	return applyRealtimeReservation(info, value.(*personalRealtimeReservation), quota, true)
}

func applyRealtimeReservation(info *relaycommon.RelayInfo, state *personalRealtimeReservation, quota int, requireAvailable bool) (int, error) {
	state.mu.Lock()
	defer state.mu.Unlock()
	if quota > common.MaxQuota-state.base {
		return 0, fmt.Errorf("personal realtime quota exceeds limit")
	}
	target := state.base + quota
	var err error
	if requireAvailable {
		err = info.Billing.ReserveBeforeSubmit(target)
	} else {
		err = info.Billing.Reserve(target)
	}
	if err != nil {
		return 0, err
	}
	state.base = target
	return quota, nil
}
