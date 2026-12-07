package model

import (
	"encoding/json"
	"maps"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/pkg/billingexpr"
	"github.com/QuantumNous/new-api/pkg/seedanceenhance"
	"github.com/shopspring/decimal"
)

// SeedanceGenerationPrice belongs to the private processing state. It prices the
// source as an ordinary request by the same customer on the selected channel.
type SeedanceGenerationPrice struct {
	Version       int                          `json:"version"`
	BaseModel     string                       `json:"base_model"`
	ChannelID     int                          `json:"channel_id"`
	Group         string                       `json:"group"`
	CustomerRatio int64                        `json:"customer_ratio"`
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

// SeedanceUsageAllocation computes a reporting amount only. A positive token
// count remains usable for reconciliation even when historical pricing is missing.
func SeedanceUsageAllocation(task *Task, sourceUsage string, total int) (generationQuota int, tokens int, pendingReason string) {
	var usage map[string]json.RawMessage
	if common.UnmarshalJsonStr(sourceUsage, &usage) != nil {
		return 0, 0, "source_usage_unavailable"
	}
	raw, present := usage["completion_tokens"]
	if !present {
		raw = usage["total_tokens"]
	}
	value := string(raw)
	if strings.HasPrefix(value, "\"") {
		if common.Unmarshal(raw, &value) != nil {
			return 0, 0, "source_usage_unavailable"
		}
	}
	count, err := strconv.ParseUint(value, 10, 31)
	if err != nil || count == 0 {
		return 0, 0, "source_usage_unavailable"
	}
	tokens = int(count)
	var state struct {
		Enhance struct {
			Price *SeedanceGenerationPrice `json:"generation_price"`
		} `json:"seedance_enhance"`
	}
	if task == nil || common.Unmarshal(task.PrivateData.PluginState, &state) != nil || state.Enhance.Price == nil {
		return 0, tokens, "source_price_unavailable"
	}
	price := state.Enhance.Price
	base, ok := seedanceenhance.SplitEnhanced(task.Properties.OriginModelName)
	if !ok || price.Version != 1 || total < 0 || price.ChannelID <= 0 || price.ChannelID != task.ChannelId || price.BaseModel != base {
		return 0, tokens, "source_price_invalid"
	}
	discount := 1.0
	if bc := task.PrivateData.BillingContext; bc != nil && bc.Discount != nil {
		if bc.Discount.ChannelId != task.ChannelId || !(bc.Discount.Ratio > 0) || math.IsInf(bc.Discount.Ratio, 0) {
			return 0, tokens, "source_price_invalid"
		}
		discount = bc.Discount.Ratio
	}
	var clamp *common.QuotaClamp
	switch {
	case price.Tiered != nil:
		snap := price.Tiered
		if price.PerCallQuota != nil || price.TokenRatios != nil || price.EvaluatedAt <= 0 ||
			!snap.TaskUsageBilling || !(snap.QuotaPerUnit > 0) || snap.GroupRatio < 0 ||
			snap.ModelName != base || snap.ExprHash != billingexpr.ExprHashString(snap.ExprString) {
			return 0, tokens, "source_price_invalid"
		}
		facts := make(map[string]any, len(snap.UsageFacts)+1)
		maps.Copy(facts, snap.UsageFacts)
		facts["tokens"] = float64(tokens)
		var resolution string
		if raw, ok := usage["allocation_output_resolution"]; ok && common.Unmarshal(raw, &resolution) == nil {
			facts["resolution"] = resolution
		}
		for name := range billingexpr.UsedUsageKeys(snap.ExprString) {
			if _, ok := facts[name]; !ok {
				return 0, tokens, "source_price_invalid"
			}
		}
		result, err := billingexpr.ComputeTieredQuotaWithRequest(snap, billingexpr.TokenParams{}, billingexpr.RequestInput{Usage: facts, At: time.Unix(price.EvaluatedAt, 0)})
		if err != nil || result.Clamp != nil || !(result.ActualQuotaBeforeGroup >= 0) {
			return 0, tokens, "source_price_invalid"
		}
		generationQuota = result.ActualQuotaAfterGroup
	case price.PerCallQuota != nil:
		if price.TokenRatios != nil {
			return 0, tokens, "source_price_invalid"
		}
		generationQuota = *price.PerCallQuota
	case price.TokenRatios != nil:
		r := price.TokenRatios
		if r.Model < 0 || r.Group < 0 || r.Other <= 0 {
			return 0, tokens, "source_price_invalid"
		}
		generationQuota, clamp = common.QuotaFromFloatChecked(float64(tokens) * r.Model * r.Group * r.Other * discount)
	default:
		return 0, tokens, "source_price_invalid"
	}
	if generationQuota < 0 || generationQuota > common.MaxQuota || clamp != nil {
		return 0, tokens, "source_price_invalid"
	}
	if price.TokenRatios == nil && discount != 1 {
		generationQuota, clamp = common.QuotaFromDecimalChecked(decimal.NewFromInt(int64(generationQuota)).Mul(decimal.NewFromFloat(discount)))
		if clamp != nil {
			return 0, tokens, "source_price_invalid"
		}
	}
	generationQuota, clamp, err = RealtimeCustomerQuota(generationQuota, price.CustomerRatio, price.RatioVersion)
	if err != nil || clamp != nil {
		return 0, tokens, "source_price_invalid"
	}
	return min(generationQuota, total), tokens, ""
}
