package model

import (
	"errors"
	"github.com/QuantumNous/new-api/pkg/billingexpr"
)

// SeedanceGenerationPrice belongs to the private processing state. It prices the
// source as an ordinary request by the same customer on the selected channel.
type SeedanceGenerationPrice struct {
	Version       int                          `json:"version"`
	BaseModel     string                       `json:"base_model"`
	ChannelID     int                          `json:"channel_id"`
	Group         string                       `json:"group"`
	CustomerRatio int64                        `json:"customer_ratio"`
	AgentRatio    int64                        `json:"agent_ratio,omitempty"`
	RatioVersion  int                          `json:"ratio_version"`
	PriceRevision int64                        `json:"price_revision,omitempty"`
	EvaluatedAt   int64                        `json:"evaluated_at,omitempty"`
	Tiered        *billingexpr.BillingSnapshot `json:"tiered,omitempty"`
	PerCallQuota  *int                         `json:"per_call_quota,omitempty"`
	TokenRatios   *SeedanceTokenRatios         `json:"token_ratios,omitempty"`
}

// SeedanceTokenRatios preserves the normal task's multiplication and rounding order.
type SeedanceTokenRatios struct {
	Model float64 `json:"model"`
	Group float64 `json:"group"`
	Other float64 `json:"other"`
}

// SeedanceUsageAllocation preserves the reporting-only split for old orders.
func SeedanceUsageAllocation(task *Task, sourceUsage string, total int) (generationQuota int, tokens int, pendingReason string) {
	tokens, resolution, err := SeedanceSourceMeter(sourceUsage)
	if err != nil {
		return 0, 0, "source_usage_unavailable"
	}
	price, err := task.SeedanceGenerationPrice()
	if errors.Is(err, errSeedancePriceMissing) {
		return 0, tokens, "source_price_unavailable"
	}
	if err != nil || total < 0 {
		return 0, tokens, "source_price_invalid"
	}
	discount := 1.0
	if bc := task.PrivateData.BillingContext; bc != nil && bc.Discount != nil {
		if bc.Discount.ChannelId != task.ChannelId {
			return 0, tokens, "source_price_invalid"
		}
		discount = bc.Discount.Ratio
	}
	stage, err := price.Charge(tokens, resolution, discount)
	if err != nil {
		return 0, tokens, "source_price_invalid"
	}
	return min(stage.Customer, total), tokens, ""
}
