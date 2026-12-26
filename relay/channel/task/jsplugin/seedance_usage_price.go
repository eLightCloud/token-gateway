package jsplugin

import (
	"maps"
	"math"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/pkg/billingexpr"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relay/helper"
	"github.com/QuantumNous/new-api/setting/billing_setting"
	"github.com/gin-gonic/gin"
)

// The ordinary source and the enhanced product may have different personal
// prices. Resolve the base model independently without mutating the request's
// selected channel, its admission filters, reservation or retail snapshot.
func (a *TaskAdaptor) seedanceGenerationPrice(c *gin.Context, info *relaycommon.RelayInfo, source map[string]any, base, upstream string) (*model.SeedanceGenerationPrice, int, float64) {
	if info.UserId <= 0 || info.ChannelId <= 0 || model.DB == nil {
		return nil, 0, 0
	}
	customers, err := model.LoadPersonalDisplayPricings(info.UserId, []string{base})
	if err != nil {
		return nil, 0, 0
	}
	price := &model.SeedanceGenerationPrice{
		Version: 1, BaseModel: base, ChannelID: info.ChannelId, CustomerRatio: model.ResellerRatioScale,
	}
	if customer := customers[base]; customer != nil {
		selected, exists := customer.PriceForChannel(info.ChannelId)
		if !exists && customer.RestrictsChannels() {
			return nil, 0, 0
		}
		price.PriceRevision = customer.Revision
		if exists {
			price.CustomerRatio, price.RatioVersion = selected.CustomerRatio, selected.PricingVersion
			if customer.AgentUserID > 0 {
				price.AgentRatio = selected.AgentRatio
			}
			if selected.Revision != 0 {
				price.PriceRevision = selected.Revision
			}
		}
		if price.RatioVersion == 0 && customer.Realtime != nil {
			price.RatioVersion = customer.Realtime.Version
		}
	}
	input := &relaycommon.RelayInfo{
		OriginModelName: base, UserId: info.UserId, UsingGroup: info.UsingGroup,
		UserGroup: info.UserGroup, UserSetting: info.UserSetting, CNYExchangeRate: info.CNYExchangeRate,
	}
	expr, overridden, found := billing_setting.ResolveTaskBillingExpr(a.plugin.Meta.Key, base, upstream)
	usageContext := maps.Clone(source)
	usageContext["usagePurpose"] = "facts"
	usageContext["seedanceEnhancementEstimate"] = true
	observed, err := a.plugin.CallUsage(c.Request.Context(), "extractUsage", usageContext)
	if err != nil {
		return nil, 0, 0
	}
	validated, _, err := a.validatedUsageRatios(observed, upstream, base)
	if err != nil {
		return nil, 0, 0
	}
	tokens, ok := usageNumber(observed["tokens"])
	if !ok || tokens <= 0 || tokens != math.Trunc(tokens) {
		return nil, 0, 0
	}
	seconds, ok := usageNumber(validated["seconds"])
	if !ok {
		// An administrator-installed driver may only expose the original facts.
		// An explicit duration in the normalized request is still authoritative
		// when frames have not overridden it on the outgoing Ark body.
		request, _ := source["requestBody"].(map[string]any)
		metadata, native := request["vendorBody"].(map[string]any)
		if !native {
			metadata, _ = request["metadata"].(map[string]any)
		}
		if _, present := metadata["frames"]; !present {
			seconds, ok = usageNumber(request["seconds"])
		}
	}
	if !ok || !(seconds > 0 && seconds <= float64(relaycommon.MaxTaskDurationSeconds)) {
		return nil, 0, 0
	}
	estimated, clamp := common.QuotaFromFloatChecked(tokens)
	if clamp != nil {
		info.QuotaClamp = clamp
		return nil, 0, 0
	}
	if found {
		if !billing_setting.TaskPriceExpr(expr, overridden, a.plugin.Meta.RelaysModel(base)) || billingexpr.UsesFixedPricing(expr) {
			return nil, 0, 0
		}
		// Freeze selectors separately; completion replaces estimated tokens with
		// the provider's actual meter.
		facts := make(map[string]any)
		for key, rule := range model.TaskUsageSchema(a.plugin, upstream, base) {
			if value, ok := validated[key]; ok && (len(rule.Enum) > 0 || rule.Type == "boolean") {
				facts[key] = value
			}
		}
		// Older base profiles also meter this selector for existing expressions.
		if value, ok := validated["video_input"].(string); ok && (value == "none" || value == "video") {
			facts["video_input"] = value
		}
		for key := range billingexpr.UsedUsageKeys(expr) {
			if _, ok := facts[key]; !ok && key != "tokens" {
				return nil, 0, 0
			}
		}
		rate, err := helper.RequestCNYExchangeRate(info, expr)
		if err != nil {
			return nil, 0, 0
		}
		price.EvaluatedAt = time.Now().Unix()
		price.Tiered = &billingexpr.BillingSnapshot{
			BillingMode: billing_setting.BillingModeTieredExpr, ModelName: base,
			ExprString: expr, ExprHash: billingexpr.ExprHashString(expr), ExprVersion: billingexpr.ExprVersion(expr),
			GroupRatio: helper.HandleGroupRatio(c, input).GroupRatio, QuotaPerUnit: common.QuotaPerUnit,
			CNYExchangeRate: rate, TaskUsageBilling: true, UsageFacts: facts,
		}
		price.Group = input.UsingGroup
		return price, estimated, seconds
	}
	if billing_setting.GetBillingMode(base) == billing_setting.BillingModeTieredExpr {
		return nil, 0, 0
	}
	legacy, err := helper.ModelPriceHelperPerCall(c, input)
	if err != nil || (!legacy.UsePrice && (a.plugin.Meta.RelaysModel(base) || !helper.HasPriceOrRatioEntry(base))) {
		return nil, 0, 0
	}
	price.Group = input.UsingGroup
	usageContext["usagePurpose"] = "billing_ratios"
	ratios, err := a.usageRatios(c.Request.Context(), []string{upstream, base}, "extractUsage", usageContext)
	if err != nil {
		return nil, 0, 0
	}
	for key, ratio := range ratios {
		legacy.AddOtherRatio(key, ratio)
	}
	if legacy.UsePrice || common.StringsContains(constant.TaskPricePatches, base) {
		quota := legacy.Quota
		if !common.StringsContains(constant.TaskPricePatches, base) {
			quota, err = common.QuotaFromFloatStrict(legacy.ApplyOtherRatiosToFloat(float64(quota)))
			if err != nil {
				return nil, 0, 0
			}
		}
		price.PerCallQuota = &quota
	} else {
		price.TokenRatios = &model.SeedanceTokenRatios{Model: legacy.ModelRatio, Group: legacy.GroupRatioInfo.GroupRatio, Other: legacy.OtherRatioMultiplier()}
	}
	return price, estimated, seconds
}

// Persist the reported source tier with the private meter only. Some providers
// omit resolution, in which case the source's frozen outgoing tier applies.
func (a *TaskAdaptor) seedanceGenerationUsage(body map[string]any, upstream, public string) map[string]any {
	raw, _ := body["usage"].(map[string]any)
	usage := maps.Clone(raw)
	if usage == nil {
		return nil
	}
	delete(usage, "allocation_output_resolution")
	content, _ := body["content"].(map[string]any)
	resolution, _ := content["resolution"].(string)
	if resolution == "" {
		resolution, _ = body["resolution"].(string)
	}
	resolution = strings.ToLower(strings.TrimSpace(resolution))
	if rule, ok := model.TaskUsageSchema(a.plugin, upstream, public)["resolution"]; ok && resolution != "" {
		if _, err := validateUsageValue(resolution, rule); err == nil {
			usage["allocation_output_resolution"] = resolution
		}
	}
	return usage
}
