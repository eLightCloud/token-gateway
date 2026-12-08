package model

import (
	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/types"
	"github.com/shopspring/decimal"
)

func walletRefundCustomerTarget(price types.PersonalBillingFact, base int) (int, *common.QuotaClamp, error) {
	if original := price.SeedanceOriginalTargets; original != nil {
		if price.BaseQuota != int64(original.Base) || price.CustomerTarget != int64(original.Customer) || price.AgentTarget != int64(original.Agent) {
			return 0, nil, ErrResellerConflict
		}
		customer, _, err := seedanceRemainingTargets(*original, base)
		return customer, nil, err
	}
	return RealtimeCustomerQuota(base, price.CustomerRatio, price.PricingVersion)
}

// A remaining-base refund is cumulative. Scale the original payable amount,
// so repeated partial refunds cannot reprice both stages at the enhancement rate.
func seedanceRemainingTargets(original types.SeedanceStageCharge, remaining int) (customer, agent int, err error) {
	if remaining < 0 || remaining > original.Base || original.Base > common.MaxQuota ||
		min(original.Customer, original.Agent) < 0 || max(original.Customer, original.Agent) > common.MaxQuota {
		return 0, 0, ErrResellerInvalid
	}
	if remaining == 0 {
		return 0, 0, nil
	}
	n, d := decimal.NewFromInt(int64(remaining)), decimal.NewFromInt(int64(original.Base))
	customer, err = common.QuotaFromDecimalStrict(decimal.NewFromInt(int64(original.Customer)).Mul(n).DivRound(d, 0))
	if err != nil {
		return 0, 0, err
	}
	agent, err = common.QuotaFromDecimalStrict(decimal.NewFromInt(int64(original.Agent)).Mul(n).DivRound(d, 0))
	return customer, agent, err
}
