package service

import (
	"context"
	"errors"
	"fmt"
	"math"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/model"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/shopspring/decimal"
)

// ErrSeedanceDeliveryReservation keeps a completed movie available for a
// delivery top-up retry without counting the funding failure as a failed poll.
var ErrSeedanceDeliveryReservation = errors.New("video_delivery_reservation_unavailable")

var errSeedanceFinalUsagePending = errors.New("Seedance final usage is pending")

func usesSeedanceDualBilling(task *model.Task) bool {
	return task.UsesSeedanceDualBilling()
}

// The completion receipt uses the same two measured prices for both delivery
// admission and settlement. A missing meter cannot inherit a submission estimate.
func seedanceFinalCharge(task *model.Task, execution *model.SeedanceEnhanceExecution) (*model.SeedanceDualCharge, map[string]any, string, error) {
	if execution.Stage != "succeeded" {
		return nil, nil, "", errors.New("Seedance enhancement is not complete")
	}
	bc := task.PrivateData.BillingContext
	if bc == nil || bc.TieredSnapshot == nil {
		return nil, nil, "", errors.New("enhanced video billing snapshot is unavailable")
	}
	price, err := task.SeedanceGenerationPrice()
	if err != nil {
		return nil, nil, "", err
	}
	if execution.DurationMS <= 0 || execution.DurationMS > int64(relaycommon.MaxTaskDurationSeconds)*1000 ||
		!(execution.FPS > 0 && execution.FPS <= 120) ||
		(execution.TargetResolution != "1080p" && execution.TargetResolution != "2k") ||
		(execution.VideoInput != "video" && execution.VideoInput != "none") {
		return nil, nil, "", errSeedanceFinalUsagePending
	}
	tokens, sourceResolution, err := model.SeedanceSourceMeter(execution.SourceUsage)
	if err != nil {
		return nil, nil, "", errSeedanceFinalUsagePending
	}
	discount := 1.0
	if bc.Discount != nil {
		if bc.Discount.ChannelId != task.ChannelId || !(bc.Discount.Ratio > 0) || math.IsInf(bc.Discount.Ratio, 0) {
			return nil, nil, "", errors.New("invalid Seedance billing discount")
		}
		discount = bc.Discount.Ratio
	}
	generation, err := price.Charge(tokens, sourceResolution, discount)
	if err != nil {
		return nil, nil, "", err
	}
	tier := "le30"
	if execution.FPS > 60 {
		tier = "le120"
	} else if execution.FPS > 30 {
		tier = "le60"
	}
	facts := map[string]any{"seconds": float64(execution.DurationMS) / 1000, "fps_tier": tier, "output_resolution": execution.TargetResolution, "video_input": execution.VideoInput, UsagePendingFact: false}
	result, facts, err := EvaluateTaskCompletionUsage(bc.TieredSnapshot, facts)
	if err != nil {
		return nil, nil, "", err
	}
	base := result.ActualQuotaAfterGroup
	clamp := result.Clamp
	if clamp == nil && discount != 1 {
		base, clamp = common.QuotaFromDecimalChecked(decimal.NewFromInt(int64(base)).Mul(decimal.NewFromFloat(discount)))
	}
	if clamp != nil {
		return nil, nil, "", clamp
	}
	customerRatio, pricingVersion, agentRatio := int64(model.ResellerRatioScale), 0, int64(0)
	if fact := bc.PersonalPricing; fact != nil {
		customerRatio, pricingVersion = fact.CustomerRatio, fact.PricingVersion
		if fact.AgentUserID > 0 {
			agentRatio = fact.AgentRatio
		}
	}
	enhancement, err := model.SeedanceChargeForBase(base, customerRatio, pricingVersion, agentRatio)
	if err != nil {
		return nil, nil, "", err
	}
	return &model.SeedanceDualCharge{Generation: generation, Enhancement: enhancement, Tokens: tokens}, facts, result.MatchedTier, nil
}

func reserveSeedanceDualDelivery(ctx context.Context, task, current *model.Task, execution *model.SeedanceEnhanceExecution) error {
	if current.Status == model.TaskStatusSuccess {
		if !current.UsagePending {
			return current.ValidateSeedanceSettlement()
		}
		if state := current.PrivateData.UsageReconciliation; state != nil && state.SeedanceCharge != nil {
			// The final journal now owns the reservation. A stale GET must not
			// reopen it, e.g. after a refund but before queue acknowledgement.
			total, err := state.SeedanceCharge.Totals()
			if err != nil {
				return err
			}
			if current.Quota < total.Customer {
				return errors.New("Seedance delivery reservation does not cover the settlement receipt")
			}
			return nil
		}
	}
	charge, facts, tier, err := seedanceFinalCharge(current, execution)
	if errors.Is(err, errSeedanceFinalUsagePending) {
		return nil // The terminal task will await a read-only meter refresh.
	}
	if err != nil {
		auditSeedanceDualChargeError(ctx, task, err)
		return err
	}
	total, err := charge.Totals()
	if err != nil {
		auditSeedanceDualChargeError(ctx, task, err)
		return err
	}
	if TaskHasPersonalPricing(current) {
		return reservePersonalTaskDelivery(ctx, task, current, total.Base, facts, tier, charge)
	}
	return reserveSeedanceCustomerDelivery(ctx, task, current, total.Customer, facts, tier)
}

func auditSeedanceDualChargeError(ctx context.Context, task *model.Task, err error) {
	logger.LogWarn(ctx, "Seedance dual billing task_id=%s: %v", task.TaskID, err)
	var clamp *common.QuotaClamp
	if !errors.As(err, &clamp) {
		return
	}
	other := taskBillingOther(task)
	attachQuotaSaturationToOther(other, clamp)
	if logErr := model.RecordTaskBillingLog(model.RecordTaskBillingLogParams{
		OperationId: fmt.Sprintf("task-seedance-saturation:%d", task.ID),
		UserId:      task.UserId, LogType: model.LogTypeError, Content: "Video billing quota saturation",
		ChannelId: task.ChannelId, ModelName: taskModelName(task), TokenId: task.PrivateData.TokenId,
		Group: task.Group, Other: other, NodeName: task.PrivateData.NodeName,
	}); logErr != nil {
		logger.LogWarn(ctx, "Could not record Seedance quota saturation task_id=%s: %v", task.TaskID, logErr)
	}
}

func settleSeedanceDualUsage(ctx context.Context, task *model.Task) bool {
	state := task.PrivateData.UsageReconciliation
	if state.SeedanceCharge == nil {
		execution, err := model.GetSeedanceEnhancement(task.TaskID)
		if err != nil {
			logger.LogWarn(ctx, "Could not load Seedance usage task_id=%s: %v", task.TaskID, err)
			return false
		}
		charge, facts, tier, err := seedanceFinalCharge(task, execution)
		if err != nil {
			if errors.Is(err, errSeedanceFinalUsagePending) {
				state.Facts = map[string]any{UsagePendingFact: true}
			} else {
				auditSeedanceDualChargeError(ctx, task, err)
			}
			return false
		}
		state.SeedanceCharge, state.Facts, state.SeedanceTier = charge, facts, tier
	}
	total, err := state.SeedanceCharge.Totals()
	if err != nil {
		auditSeedanceDualChargeError(ctx, task, err)
		return false
	}
	// Freeze the two stage targets and their shared funding predecessor before
	// touching money. Crash recovery must never reprice a paid generation.
	if err = model.PersistTaskUsage(task, false); err != nil {
		if errors.Is(err, model.ErrSeedanceUsageAlreadySettled) {
			return true
		}
		logger.LogWarn(ctx, "Could not freeze Seedance billing receipt task_id=%s: %v", task.TaskID, err)
		return false
	}
	state = task.PrivateData.UsageReconciliation
	task.Quota = state.ReservedQuota
	if snapshot := task.PrivateData.BillingContext.TieredSnapshot; snapshot != nil {
		snapshot.EstimatedTier = state.SeedanceTier
		snapshot.UsageFacts = state.Facts
	}
	if TaskHasPersonalPricing(task) {
		return settlePersonalTask(ctx, task, total.Base, false, "Settled by the task usage expression", model.TaskSettlementEntityTask, state.SeedanceCharge)
	}
	return RecalculateTaskQuota(ctx, task, total.Customer, common.NewMessage("Settled by the task usage expression"))
}
