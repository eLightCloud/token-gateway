package service

import (
	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/pkg/billingexpr"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/gin-gonic/gin"
)

type ChannelTestUsage struct {
	PromptTokens     *int `json:"prompt_tokens,omitempty"`
	CompletionTokens *int `json:"completion_tokens,omitempty"`
	CacheReadTokens  int  `json:"cache_read_tokens,omitempty"`
	CacheWriteTokens int  `json:"cache_write_tokens,omitempty"`
	TokensEstimated  bool `json:"tokens_estimated,omitempty"`
	EstimatedQuota   *int `json:"estimated_quota,omitempty"`
}

// EstimateChannelTestUsage applies the gateway's pricing snapshot for display only.
// Diagnostics never reserve funds, settle a bill or create customer usage.
func EstimateChannelTestUsage(c *gin.Context, info *relaycommon.RelayInfo, usage *dto.Usage) ChannelTestUsage {
	var log ChannelTestUsage
	if c == nil || info == nil || usage == nil {
		return log
	}
	usage = effectiveBillingUsage(usage)
	// Never turn malformed provider counts into a plausible diagnostic price.
	input, output := usage.PromptTokensDetails, usage.CompletionTokenDetails
	for _, count := range [...]int{
		usage.PromptTokens, usage.CompletionTokens, input.CachedTokens,
		input.CachedCreationTokens, input.CacheWriteTokens, input.CacheCreationInputTokens,
		usage.ClaudeCacheCreation5mTokens, usage.ClaudeCacheCreation1hTokens,
		input.ImageTokens, input.AudioTokens, output.ImageTokens, output.AudioTokens,
	} {
		if count < 0 || count > common.MaxQuota {
			return log
		}
	}
	if usage.PromptTokens > common.MaxQuota-usage.CompletionTokens ||
		usage.ClaudeCacheCreation5mTokens > common.MaxQuota-usage.ClaudeCacheCreation1hTokens {
		return log
	}

	summary := calculateTextQuotaSummary(c, info, usage)
	log.CacheReadTokens = summary.CacheTokens
	log.CacheWriteTokens = cacheWriteTokensTotal(summary)
	if usage.PromptTokens > 0 || usage.CompletionTokens > 0 || log.CacheReadTokens > 0 || log.CacheWriteTokens > 0 {
		log.TokensEstimated = common.GetContextKeyBool(c, constant.ContextKeyLocalCountTokens) ||
			(usage.BillingUsage != nil && usage.BillingUsage.Estimated)
		if !log.TokensEstimated || usage.PromptTokens > 0 {
			log.PromptTokens = &usage.PromptTokens
		}
		log.CompletionTokens = &usage.CompletionTokens
	}
	if snap := info.TieredBillingSnapshot; snap != nil {
		vars := billingexpr.UsedVarsByHash(snap.ExprString, snap.ExprHash)
		params := BuildTieredTokenParams(usage, summary.IsClaudeUsageSemantic, vars)
		ok, quota, result := TryTieredSettle(info, params)
		if !ok || result == nil {
			// The normal fallback is a reservation. A test has none.
			return log
		}
		summary.Quota = composeTieredTextQuota(info, summary, quota, result)
		summary.FixedPriceBilling = isFixedPriceSettlement(info, result)
	}
	// A diagnostic does not pre-count its prompt. A local fallback can
	// therefore know the output without knowing the input cost.
	if log.TokensEstimated && log.PromptTokens == nil && !summary.FixedPriceBilling && !info.PriceData.UsePrice {
		return log
	}
	if summary.hasBillableUsage() && info.QuotaClamp == nil && summary.Quota >= 0 {
		log.EstimatedQuota = &summary.Quota
	}
	return log
}
