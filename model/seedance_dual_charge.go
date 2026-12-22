package model

import (
	"encoding/json"
	"errors"
	"maps"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/pkg/billingexpr"
	"github.com/QuantumNous/new-api/pkg/seedanceenhance"
	"github.com/QuantumNous/new-api/types"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

// Orders submitted before additive pricing have no contract marker, even if
// they already have a generation price snapshot for usage-log reporting.
const SeedanceAdditiveBilling = 2

type SeedanceDualCharge = types.SeedanceDualCharge
type SeedanceStageCharge = types.SeedanceStageCharge

var errSeedancePriceMissing = errors.New("Seedance source price is unavailable")
var ErrSeedanceUsageAlreadySettled = errors.New("Seedance usage was already settled")

// SeedanceSourceMeter uses the provider's first-choice completion meter even
// when it explicitly reports zero. Only absence permits the fallback meter.
func SeedanceSourceMeter(sourceUsage string) (tokens int, resolution string, err error) {
	var usage map[string]json.RawMessage
	if err := common.UnmarshalJsonStr(sourceUsage, &usage); err != nil {
		return 0, "", err
	}
	raw, present := usage["completion_tokens"]
	if !present {
		raw = usage["total_tokens"]
	}
	value := string(raw)
	if strings.HasPrefix(value, "\"") {
		if err := common.Unmarshal(raw, &value); err != nil {
			return 0, "", err
		}
	}
	count, err := strconv.ParseUint(value, 10, 31)
	if err != nil || count == 0 {
		return 0, "", errors.New("Seedance source token usage is unavailable")
	}
	if raw, ok := usage["allocation_output_resolution"]; ok {
		if err := common.Unmarshal(raw, &resolution); err != nil {
			return 0, "", err
		}
	}
	return int(count), resolution, nil
}

func (task *Task) SeedanceGenerationPrice() (*SeedanceGenerationPrice, error) {
	var state struct {
		Enhance struct {
			Price *SeedanceGenerationPrice `json:"generation_price"`
		} `json:"seedance_enhance"`
	}
	if task == nil || common.Unmarshal(task.PrivateData.PluginState, &state) != nil || state.Enhance.Price == nil {
		return nil, errSeedancePriceMissing
	}
	price := state.Enhance.Price
	base, ok := seedanceenhance.SplitEnhanced(task.Properties.OriginModelName)
	if !ok || price.Version != 1 || price.ChannelID <= 0 || price.ChannelID != task.ChannelId || price.BaseModel != base {
		return nil, errors.New("Seedance source price does not match the order")
	}
	return price, nil
}

// Charge evaluates the same frozen source price for estimated and measured usage.
func (price *SeedanceGenerationPrice) Charge(tokens int, resolution string, discount float64) (SeedanceStageCharge, error) {
	var zero SeedanceStageCharge
	if price == nil || price.Version != 1 || price.BaseModel == "" || price.ChannelID <= 0 || tokens <= 0 || tokens > common.MaxQuota || !(discount > 0) || math.IsInf(discount, 0) {
		return zero, errors.New("invalid Seedance source price or usage")
	}
	var base int
	var err error
	switch {
	case price.Tiered != nil:
		snap := price.Tiered
		if price.PerCallQuota != nil || price.TokenRatios != nil || price.EvaluatedAt <= 0 || !snap.TaskUsageBilling ||
			!(snap.QuotaPerUnit > 0) || snap.GroupRatio < 0 || snap.ModelName != price.BaseModel || snap.ExprHash != billingexpr.ExprHashString(snap.ExprString) {
			return zero, errors.New("invalid Seedance source expression snapshot")
		}
		facts := make(map[string]any, len(snap.UsageFacts)+1)
		maps.Copy(facts, snap.UsageFacts)
		facts["tokens"] = float64(tokens)
		if resolution != "" {
			facts["resolution"] = resolution
		}
		for name := range billingexpr.UsedUsageKeys(snap.ExprString) {
			if _, ok := facts[name]; !ok {
				return zero, errors.New("missing Seedance source billing fact: " + name)
			}
		}
		result, err := billingexpr.ComputeTieredQuotaWithRequest(snap, billingexpr.TokenParams{}, billingexpr.RequestInput{Usage: facts, At: time.Unix(price.EvaluatedAt, 0)})
		if err != nil {
			return zero, err
		}
		if result.Clamp != nil {
			return zero, result.Clamp
		}
		if !(result.ActualQuotaBeforeGroup >= 0) {
			return zero, errors.New("invalid Seedance source price expression result")
		}
		base = result.ActualQuotaAfterGroup
	case price.PerCallQuota != nil && price.TokenRatios == nil:
		base = *price.PerCallQuota
	case price.TokenRatios != nil && price.PerCallQuota == nil:
		r := price.TokenRatios
		if r.Model < 0 || r.Group < 0 || r.Other <= 0 {
			return zero, errors.New("invalid Seedance source token ratios")
		}
		base, err = common.QuotaFromFloatStrict(float64(tokens) * r.Model * r.Group * r.Other * discount)
	default:
		return zero, errors.New("invalid Seedance source price snapshot")
	}
	if err != nil {
		return zero, err
	}
	if base < 0 || base > common.MaxQuota {
		return zero, errors.New("invalid Seedance source base quota")
	}
	if price.TokenRatios == nil && discount != 1 {
		base, err = common.QuotaFromDecimalStrict(decimal.NewFromInt(int64(base)).Mul(decimal.NewFromFloat(discount)))
		if err != nil {
			return zero, err
		}
	}
	return SeedanceChargeForBase(base, price.CustomerRatio, price.RatioVersion, price.AgentRatio)
}

// SeedanceChargeForBase applies each stage's own customer and procurement
// prices to its platform amount after group and organization discounts.
func SeedanceChargeForBase(base int, customerRatio int64, version int, agentRatio int64) (SeedanceStageCharge, error) {
	stage := SeedanceStageCharge{Base: base}
	if base < 0 || base > common.MaxQuota {
		return SeedanceStageCharge{}, errors.New("invalid Seedance base quota")
	}
	var clamp *common.QuotaClamp
	var err error
	stage.Customer, clamp, err = RealtimeCustomerQuota(base, customerRatio, version)
	if err != nil {
		return SeedanceStageCharge{}, err
	}
	if clamp != nil {
		return SeedanceStageCharge{}, clamp
	}
	if agentRatio != 0 {
		stage.Agent, clamp, err = ResellerProcurementQuota(base, agentRatio)
		if err != nil {
			return SeedanceStageCharge{}, err
		}
		if clamp != nil {
			return SeedanceStageCharge{}, clamp
		}
	}
	return stage, nil
}

// ValidateSeedanceSettlement compares the locked task and the confirmed customer
// invoice with the independently rounded charges on its durable receipt.
func (task *Task) ValidateSeedanceSettlement() error {
	state := task.PrivateData.UsageReconciliation
	if state == nil || state.SeedanceCharge == nil || state.SeedanceCharge.Tokens <= 0 || state.SeedanceCharge.Tokens > common.MaxQuota {
		return errors.New("missing or invalid Seedance settlement receipt")
	}
	total, err := state.SeedanceCharge.Totals()
	if err != nil {
		return err
	}
	if task.Status != TaskStatusSuccess || !task.InvoiceExpenseApplied || task.InvoiceExpenseQuota == nil ||
		strings.HasPrefix(task.InvoiceExpenseSource, "task-refund:") || *task.InvoiceExpenseQuota != int64(total.Customer) || task.Quota != total.Customer {
		return errors.New("Seedance settlement receipt differs from invoiced funding")
	}
	return nil
}

// Once a meter revision enters settlement, no concurrent poll or queue retry
// may replace the monetary targets used for its journal.
func mergeSeedanceSettlementReceipt(task, current *Task, settled bool) error {
	previous := current.PrivateData.UsageReconciliation
	if !settled && (!current.UsagePending || current.Status != TaskStatusSuccess || strings.HasPrefix(current.InvoiceExpenseSource, "task-refund:")) {
		if !current.UsagePending && previous != nil && previous.SettledAt > 0 && current.ValidateSeedanceSettlement() == nil {
			*task = *current
			return ErrSeedanceUsageAlreadySettled
		}
		return errors.New("Seedance settlement is no longer pending")
	}
	next := task.PrivateData.UsageReconciliation
	if next == nil {
		return errors.New("missing Seedance settlement reconciliation")
	}
	if previous != nil && previous.SeedanceCharge != nil {
		if next.SeedanceCharge != nil && *previous.SeedanceCharge != *next.SeedanceCharge {
			return errors.New("conflicting Seedance settlement receipt")
		}
		task.PrivateData.UsageReconciliation = previous
		next = previous
	} else if next.SeedanceCharge != nil {
		// A later delivery check may already have topped up the order since
		// this poll was read. Bind the first charge to the locked funding state.
		next.ReservedQuota = current.Quota
	}
	if settled {
		return current.ValidateSeedanceSettlement()
	}
	if next.SeedanceCharge != nil {
		if next.SeedanceCharge.Tokens <= 0 || next.SeedanceCharge.Tokens > common.MaxQuota {
			return errors.New("invalid Seedance settlement token usage")
		}
		_, err := next.SeedanceCharge.Totals()
		return err
	}
	return nil
}

// A successful submission accounts for one request. Additive delivery top-ups,
// refunds and final corrections move usage only. The funding path already
// holds the task's row lock, so the billing contract is stable at this point.
func taskSettlementCountsRequest(tx *gorm.DB, journal *TaskSettlementJournal) (bool, error) {
	// A task was counted at submission. Settling the final cost is not another request.
	if journal.EntityType == TaskSettlementEntityTask && journal.Operation == TaskSettlementOperationRecalculate {
		return false, nil
	}
	if journal.EntityType != TaskSettlementEntityTask || journal.Operation == TaskSettlementOperationSettle {
		return journal.EntityType != TaskSettlementEntityMidjourney || journal.Operation != TaskSettlementOperationRefund, nil
	}
	var task Task
	if err := tx.Select("private_data").First(&task, journal.EntityId).Error; err != nil {
		return false, err
	}
	bc := task.PrivateData.BillingContext
	return bc == nil || bc.SeedanceBillingVersion != SeedanceAdditiveBilling, nil
}
