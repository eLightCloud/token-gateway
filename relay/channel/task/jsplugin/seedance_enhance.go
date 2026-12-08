package jsplugin

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/pkg/seedanceenhance"
	"github.com/QuantumNous/new-api/pluginkit"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/billing_setting"
	"github.com/gin-gonic/gin"
)

type enhanceSubmission struct {
	State           service.SeedanceEnhanceState
	Facts           map[string]any
	GenerationPrice *model.SeedanceGenerationPrice
	frozenState     []byte
}

func (a *TaskAdaptor) buildSeedanceEnhanceSubmit(c *gin.Context, info *relaycommon.RelayInfo) (any, error) {
	base, enhanced := seedanceenhance.SplitEnhanced(info.OriginModelName)
	if a.plugin.Meta.Key != "doubao" || !enhanced {
		return nil, nil
	}
	mapping := c.GetString("model_mapping")
	ch := &model.Channel{Type: info.ChannelType, Models: base, ModelMapping: &mapping}
	setting, err := common.Marshal(info.ChannelSetting)
	if err != nil {
		return nil, err
	}
	encoded := string(setting)
	ch.Setting = &encoded
	upstream, bound := ch.SeedanceVideoBase(base)
	if !bound {
		if !seedanceenhance.IsBaseModel(base) && !model.IsSeedanceEnhanceModel(info.OriginModelName) {
			return nil, nil
		}
		return nil, errors.New("enhancement requires a Seedance base model on a ModelArk V3 channel")
	}
	config, err := ch.SeedanceEnhanceConfig()
	if err != nil {
		return nil, err
	}
	if !config.Enabled {
		return nil, errors.New("video enhancement is not enabled on this channel")
	}
	if err = model.NormalizeSeedanceEnhanceChannel(ch); err != nil {
		return nil, err
	}
	settings, err := model.LoadSeedanceEnhanceSettings(0)
	if err != nil || !settings.Ready() {
		return nil, errors.New("MediaKit and OSS video enhancement settings are not ready")
	}
	// Reject missing or token-priced contracts before any generation work.
	expr, _, exists := billing_setting.ResolveTaskBillingExpr("doubao", info.OriginModelName, info.OriginModelName)
	schema, _ := a.plugin.Meta.UsageForModels(info.OriginModelName, seedanceenhance.UsageProfileModel)
	if !exists || seedanceenhance.ValidatePriceExpression(expr) != nil || !billing_setting.TaskExprCompatible(expr, schema) {
		return nil, errors.New("enhanced video requires its own complete per-second price expression")
	}
	ctx := a.submitContext(c, info)
	original, ok := ctx["requestBody"].(map[string]any)
	if !ok {
		return nil, errors.New("invalid enhancement request")
	}
	raw, err := common.Marshal(original)
	if err != nil {
		return nil, err
	}
	// Unmarshaling into a non-nil map reuses its storage. Keep the customer's
	// original target intact for a subsequent channel attempt.
	var request map[string]any
	if err = common.Unmarshal(raw, &request); err != nil {
		return nil, err
	}
	metadata, _ := request["metadata"].(map[string]any)
	vendorBody, native := request["vendorBody"].(map[string]any)
	if native {
		metadata = vendorBody
	}
	if metadata == nil {
		metadata = map[string]any{}
	}
	target, _ := metadata["resolution"].(string)
	if value, exists := request["resolution"]; exists {
		target, ok = value.(string)
		if !ok {
			return nil, errors.New("resolution must be 1080p or 2k")
		}
	}
	if target == "" {
		target = "1080p"
	}
	if target != "1080p" && target != "2k" {
		return nil, errors.New("enhanced video resolution must be 1080p or 2k")
	}
	if _, exists := request["size"]; exists {
		return nil, errors.New("enhanced video uses resolution; size is not supported")
	}
	if metadata["draft"] == true || metadata["draft_task"] != nil || len(info.OriginTasks) > 0 {
		return nil, errors.New("enhancement does not support draft or origin-task requests")
	}
	seconds := float64(5)
	duration := request["seconds"]
	if duration == nil {
		duration = request["duration"]
	}
	if duration == nil {
		duration = metadata["duration"]
	}
	if duration != nil {
		value, valid := usageNumber(duration)
		if !valid || value <= 0 || value > float64(relaycommon.MaxTaskDurationSeconds) || value != float64(int64(value)) {
			return nil, errors.New("enhanced video duration must be a positive whole number within the task limit")
		}
		seconds = value
	}
	videoInput := "none"
	if contents, ok := metadata["content"].([]any); ok {
		for _, item := range contents {
			entry, _ := item.(map[string]any)
			if entry["type"] == "video_url" || entry["video_url"] != nil {
				videoInput = "video"
			}
		}
	}
	request["model"] = base
	request["seconds"] = seconds
	delete(request, "resolution")
	metadata["resolution"] = "720p"
	if native {
		metadata["duration"] = seconds
	}
	request["metadata"] = metadata
	ctx["requestBody"] = request
	ctx["model"] = base
	ctx["upstreamModel"] = upstream
	if profile := model.SeedanceVideoProfileModel(a.plugin, base, upstream); profile != "" {
		ctx["seedanceProfileModel"] = profile
	}
	value, err := a.plugin.Engine.Call(c.Request.Context(), "buildSubmitRequest", ctx)
	if err != nil {
		return nil, err
	}
	descriptor, ok := value.(map[string]any)
	if !ok {
		return nil, errors.New("invalid generation request descriptor")
	}
	// The wire body already carries the actual generation model. Retain the
	// enhanced identity in host billing/profile selection throughout the task.
	descriptor["rewriteModel"] = info.OriginModelName
	protocol, profile := info.ChannelSetting.ResolvedVideoUpstream()
	a.enhance = &enhanceSubmission{
		State: service.SeedanceEnhanceState{ConfigID: settings.Version, Target: target, VideoInput: videoInput, SourceModel: upstream, SourceState: map[string]any{"video_upstream": map[string]any{"protocol": protocol, "profile": profile}}},
		Facts: map[string]any{"seconds": seconds, "output_resolution": target, "fps_tier": "le120", "video_input": videoInput},
	}
	price, tokens, billableSeconds := a.seedanceGenerationPrice(c, info, ctx, base, upstream)
	if price == nil {
		return nil, errors.New(i18n.T(c, i18n.MsgRelayTaskPriceNotConfigured, map[string]any{"Model": base, "Plugin": a.plugin.Meta.Key}))
	}
	generation, err := price.Charge(tokens, "", 1)
	if err != nil {
		var clamp *common.QuotaClamp
		if errors.As(err, &clamp) {
			info.QuotaClamp = clamp
		}
		logger.LogWarn(c, "Seedance source pricing failed for %s: %v", base, err)
		return nil, errors.New(i18n.T(c, i18n.MsgSeedancePricingInvalid, map[string]any{"Model": info.OriginModelName}))
	}
	a.enhance.GenerationPrice = price
	a.enhance.Facts["seconds"] = billableSeconds
	// The V3 query only needs the pinned protocol/profile. Keep a full,
	// validated fallback including the quote before any paid work is issued.
	a.enhance.frozenState, err = a.enhance.pluginState()
	if err != nil {
		logger.LogWarn(c, "Could not freeze Seedance pricing for %s: %v", info.OriginModelName, err)
		return nil, errors.New(i18n.T(c, i18n.MsgSeedancePricingInvalid, map[string]any{"Model": info.OriginModelName}))
	}
	info.TaskRelayInfo.SeedanceEnhancement = true
	info.TaskRelayInfo.SeedanceEstimate = &model.SeedanceDualCharge{Generation: generation, Tokens: tokens}
	return descriptor, nil
}

func (a *TaskAdaptor) preflightSeedanceEnhancement(ctx context.Context, info *relaycommon.RelayInfo) error {
	if a.enhance == nil {
		return a.preflightSeedanceVideoStorage(ctx, info)
	}
	ch, err := model.CacheGetChannel(info.ChannelId)
	if err != nil || ch == nil {
		return errors.New("video enhancement channel is not ready for this model")
	}
	base, _ := seedanceenhance.SplitEnhanced(info.OriginModelName)
	if _, published := ch.SeedanceVideoBase(base); !published || !model.SeedanceEnhanceChannelAvailable(ch, info.OriginModelName) {
		return errors.New("video enhancement channel is not ready for this model")
	}
	cfg, err := model.LoadSeedanceEnhanceSettings(a.enhance.State.ConfigID)
	if err != nil {
		return errors.New("video configuration is unavailable")
	}
	return service.VerifySeedanceEnhanceStorage(ctx, cfg)
}

func (a *TaskAdaptor) freezeSeedanceEnhanceResponse(parsed *pluginkit.SubmitResult) error {
	if a.enhance == nil {
		return a.freezeSeedanceVideoStorageResponse(parsed)
	}
	if parsed.Immediate != nil {
		return errors.New("enhancement generation must return an asynchronous task")
	}
	if parsed.State != nil {
		if err := common.Unmarshal(parsed.State, &a.enhance.State.SourceState); err != nil {
			return err
		}
	}
	encoded, err := a.enhance.pluginState()
	if err != nil {
		if len(a.enhance.frozenState) == 0 {
			return err
		}
		encoded = a.enhance.frozenState
	}
	parsed.State = encoded
	parsed.TaskData = map[string]any{"status": "running"}
	return nil
}

func (submission *enhanceSubmission) pluginState() ([]byte, error) {
	privateState := struct {
		service.SeedanceEnhanceState
		GenerationPrice *model.SeedanceGenerationPrice `json:"generation_price,omitempty"`
	}{submission.State, submission.GenerationPrice}
	state := map[string]any{"video_upstream": map[string]any{"protocol": "ark", "profile": "standard"}, "seedance_enhance": privateState}
	encoded, err := common.Marshal(state)
	if err != nil {
		return nil, err
	}
	if len(encoded) > maxTaskPluginPersistedJSONBytes {
		return nil, errors.New("enhanced video pricing snapshot exceeds the task storage limit")
	}
	return encoded, nil
}

func (a *TaskAdaptor) fetchSeedanceEnhancement(baseURL, key string, task *model.Task, proxy string) (*http.Response, error) {
	snapshot, err := service.AdvanceSeedanceEnhancement(context.Background(), task, func(ctx context.Context) (*service.SeedanceSourceResult, error) {
		state, err := service.SeedanceTaskState(task)
		if err != nil {
			return nil, err
		}
		source := *task
		source.PrivateData = task.PrivateData
		source.Properties = task.Properties
		source.Properties.OriginModelName, _ = seedanceenhance.SplitEnhanced(task.Properties.OriginModelName)
		source.Properties.UpstreamModelName = state.SourceModel
		source.PrivateData.PluginState, err = common.Marshal(state.SourceState)
		if err != nil {
			return nil, err
		}
		source.Data = nil
		hookContext, err := a.queryContext(&source, key, baseURL, proxy)
		if err != nil {
			return nil, err
		}
		descriptor, err := a.plugin.CallRequestDescriptor(ctx, "buildQueryRequest", hookContext)
		if err != nil {
			return nil, err
		}
		if descriptor.Method != http.MethodGet {
			return nil, errors.New("enhanced video source polling requires GET")
		}
		response, err := a.doFetchDescriptor(ctx, baseURL, key, proxy, descriptor)
		if err != nil {
			return nil, err
		}
		defer response.Body.Close()
		if response.StatusCode < 200 || response.StatusCode >= 300 {
			return nil, &service.SeedanceProcessingError{Code: fmt.Sprintf("source_query_http_%d", response.StatusCode), HTTPStatus: response.StatusCode}
		}
		data, err := io.ReadAll(io.LimitReader(response.Body, maxTaskPluginPersistedJSONBytes+1))
		if err != nil {
			return nil, err
		}
		if len(data) > maxTaskPluginPersistedJSONBytes {
			return nil, errors.New("generation response too large")
		}
		var body map[string]any
		if err = common.Unmarshal(data, &body); err != nil {
			return nil, err
		}
		parsed, err := a.plugin.CallParseTaskResult(ctx, hookContext, body, pluginkit.HookHTTPResponse(response))
		if err != nil {
			return nil, err
		}
		result := &service.SeedanceSourceResult{Status: parsed.Status, URL: parsed.URL, State: state.SourceState}
		result.Usage = a.seedanceGenerationUsage(body, state.SourceModel, source.Properties.OriginModelName)
		if result.Status == string(model.TaskStatusSuccess) && result.URL == "" {
			// Authenticated source downloads use only the selected generation host.
			descriptorValue, hookErr := a.plugin.Engine.Call(ctx, "buildContentRequest", map[string]any{"data": body, "state": state.SourceState, "artifactKey": "video", "apiKey": key, "baseUrl": baseURL, "clientRequest": map[string]any{"method": "GET"}})
			if hookErr != nil {
				return nil, hookErr
			}
			var descriptor requestDescriptor
			if err = convert(descriptorValue, &descriptor); err != nil {
				return nil, err
			}
			sourceURL, parseErr := url.Parse(descriptor.URL)
			base, baseErr := url.Parse(baseURL)
			if parseErr != nil || baseErr != nil || sourceURL.Host != base.Host {
				return nil, errors.New("authenticated source download changes upstream host")
			}
			result.URL, result.Headers = descriptor.URL, descriptor.Headers
		}
		return result, nil
	})
	if err != nil {
		// Poll failures eventually become public FailReason. Never let source
		// hook errors, signed download URLs or private database details escape.
		return nil, errors.New("video_processing_unavailable")
	}
	if snapshot["status"] == "succeeded" {
		if err := service.ReserveSeedanceEnhanceDelivery(context.Background(), task); err != nil {
			if bc := task.PrivateData.BillingContext; bc != nil && bc.SeedanceBillingVersion == model.SeedanceAdditiveBilling {
				return nil, service.ErrSeedanceDeliveryReservation
			}
			return nil, errors.New("video_delivery_reservation_unavailable")
		}
	}
	data, err := common.Marshal(snapshot)
	if err != nil {
		return nil, err
	}
	return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": []string{"application/json"}}, Body: io.NopCloser(bytes.NewReader(data))}, nil
}

func (a *TaskAdaptor) parseSeedanceEnhancement(task *model.Task, body []byte) (*relaycommon.TaskInfo, error) {
	var data struct {
		Status     string  `json:"status"`
		Duration   float64 `json:"duration"`
		Resolution string  `json:"resolution"`
		FPS        float64 `json:"fps"`
		Error      struct {
			Code string `json:"code"`
		} `json:"error"`
		Content struct {
			URL string `json:"video_url"`
		} `json:"content"`
	}
	if err := common.Unmarshal(body, &data); err != nil {
		return nil, err
	}
	result := &relaycommon.TaskInfo{Status: string(model.TaskStatusInProgress), Progress: "50%"}
	if data.Status == "failed" {
		result.Status = string(model.TaskStatusFailure)
		result.Reason = data.Error.Code
		return result, nil
	}
	if data.Status != "succeeded" {
		return result, nil
	}
	ms, durationErr := seedanceenhance.Seconds(data.Duration, relaycommon.MaxTaskDurationSeconds)
	if durationErr != nil || data.FPS <= 0 || data.FPS > 120 || (data.Resolution != "1080p" && data.Resolution != "2k") {
		result.Status, result.Progress, result.Url = string(model.TaskStatusSuccess), "100%", data.Content.URL
		result.UsageFacts = map[string]any{service.UsagePendingFact: true}
		return result, nil
	}
	state, err := service.SeedanceTaskState(task)
	if err != nil {
		return nil, err
	}
	tier := "le30"
	if data.FPS > 60 {
		tier = "le120"
	} else if data.FPS > 30 {
		tier = "le60"
	}
	result.Status, result.Progress, result.Url = string(model.TaskStatusSuccess), "100%", data.Content.URL
	result.UsageFacts = map[string]any{"seconds": float64(ms) / 1000, "output_resolution": data.Resolution, "fps_tier": tier, "video_input": state.VideoInput, service.UsagePendingFact: false}
	if bc := task.PrivateData.BillingContext; bc != nil && bc.SeedanceBillingVersion == model.SeedanceAdditiveBilling {
		execution, loadErr := model.GetSeedanceEnhancement(task.TaskID)
		if loadErr != nil {
			return nil, loadErr
		}
		_, _, meterErr := model.SeedanceSourceMeter(execution.SourceUsage)
		result.UsageFacts[service.UsagePendingFact] = meterErr != nil
	}
	return result, nil
}
