package controller

import (
	"context"
	"net/http"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/relay/channel"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
)

// Only the authenticated manual entry points supply a payer. Scheduled
// probes also have a test user for routing, but never receive this marker.
type manualChannelTestKey struct{}

func withManualChannelTest(ctx context.Context, actorID int) context.Context {
	return context.WithValue(ctx, manualChannelTestKey{}, actorID)
}

func manualChannelTestActor(ctx context.Context) int {
	actor, _ := ctx.Value(manualChannelTestKey{}).(int)
	return actor
}

func reserveManualChannelTest(c *gin.Context, info *relaycommon.RelayInfo, adaptor channel.Adaptor, body []byte) *types.NewAPIError {
	// The operator owns the wallet. Like playground requests there is no
	// API token to debit and the operator's subscription is not involved.
	info.UserSetting.BillingPreference = "wallet_only"
	info.IsPlayground = true
	info.ForcePreConsume = true
	if !info.PriceData.FreeModel || info.QuotaClamp != nil {
		if err := service.PreConsumeBilling(c, info.PriceData.QuotaToPreConsume, info); err != nil {
			return err
		}
	}
	if _, ok := info.Request.(*dto.ImageRequest); !ok {
		return nil
	}
	// Overrides may have changed the final quantity after pricing.
	var quantity struct {
		N *uint `json:"n"`
	}
	err := common.Unmarshal(body, &quantity)
	if counter, ok := adaptor.(interface{ OutboundImageCount([]byte) (*uint, error) }); ok && err == nil {
		quantity.N, err = counter.OutboundImageCount(body)
	}
	if err != nil {
		return types.NewErrorWithStatusCode(err, types.ErrorCodeInvalidRequest, http.StatusBadRequest)
	}
	req := dto.ImageRequest{N: quantity.N}
	count, err := req.ImageCount(false)
	if err != nil {
		return types.NewErrorWithStatusCode(err, types.ErrorCodeInvalidRequest, http.StatusBadRequest)
	}
	return service.PrepareImageBillingForRequest(c, info, count)
}

func finishManualChannelTest(c *gin.Context, info *relaycommon.RelayInfo, result *testResult) {
	result.info = info
	result.receipt = &channelTestLog{At: info.StartTime.Unix(), RequestID: info.RequestId}
	c.Request = c.Request.WithContext(context.WithoutCancel(c.Request.Context()))
	// A committed or ambiguous settlement owns recovery. Never issue a
	// compensating refund or a second log for that operation.
	if info.Billing != nil {
		defer func() {
			if !info.Billing.NeedsRefund() {
				return
			}
			info.Billing.Refund(c)
			if info.Billing.NeedsRefund() {
				// Do not present a failed refund as a confirmed zero charge.
				result.receipt.ChargedQuota = nil
				result.billingFailed = true
				result.localErr = common.NewMessage("Channel test settlement unconfirmed. Check Common Logs before retrying.")
			}
		}()
	}
	if result.localErr != nil || result.newAPIError != nil || result.usage == nil {
		other := model.NewLogOther()
		other.SetPublic("channel_test", true)
		message := "Channel test failed"
		if result.billingFailed {
			message = "Channel test billing failed"
		}
		other.SetPublic("content_parts", []*common.Message{common.NewMessage(message)})
		model.RecordErrorLog(c, info.UserId, info.ChannelId, info.OriginModelName, "", message, 0,
			int(time.Since(info.StartTime).Seconds()), info.IsStream, info.UsingGroup, other)
		result.receipt.ChargedQuota = common.GetPointer(0)
		return
	}
	usage := result.usage
	if _, ok := info.Request.(*dto.ImageRequest); ok {
		// Match the image relay for providers that bill per image.
		usage.PromptTokens = max(usage.PromptTokens, 1)
		usage.TotalTokens = max(usage.TotalTokens, 1)
	}
	proof := &service.RelaySettlement{}
	c.Request = c.Request.WithContext(service.WithRelaySettlement(c.Request.Context(), proof))
	service.PostTextConsumeQuota(c, info, usage, nil)
	if proof.Commit != nil {
		if err := proof.Commit(); err != nil {
			logger.LogError(c, "manual channel test settlement: "+err.Error())
		}
	}
	charge, ok := common.GetContextKeyType[*model.RecordConsumeLogParams](c, constant.ContextKeyConsumeLog)
	if !proof.Durable || !ok || charge == nil {
		result.localErr = common.NewMessage("Channel test settlement unconfirmed. Check Common Logs before retrying.")
		result.billingFailed = true
		return
	}
	result.receipt.ChargedQuota = &charge.Quota
	result.receipt.PromptTokens = &charge.PromptTokens
	result.receipt.CompletionTokens = &charge.CompletionTokens
	result.receipt.TokensEstimated = common.GetContextKeyBool(c, constant.ContextKeyLocalCountTokens) ||
		(usage.BillingUsage != nil && usage.BillingUsage.Estimated)
}
