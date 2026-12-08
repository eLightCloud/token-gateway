package service

import (
	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/types"
)

func seedanceSubmissionEstimate(info *relaycommon.RelayInfo) *types.SeedanceDualCharge {
	if info.TaskRelayInfo == nil {
		return nil
	}
	return info.TaskRelayInfo.SeedanceEstimate
}

// Each component of a dual charge already includes its own retail and
// procurement rates. Their summed targets go to the existing funding journal.
func personalChargeTargets(fact *types.PersonalBillingFact, base int, dual *types.SeedanceDualCharge) (customer, agent int, customerClamp, agentClamp *common.QuotaClamp, err error) {
	if dual != nil {
		total, err := dual.Totals()
		if err != nil {
			return 0, 0, nil, nil, err
		}
		if base != total.Base || (fact.AgentUserID == 0 && total.Agent != 0) {
			return 0, 0, nil, nil, model.ErrResellerConflict
		}
		return total.Customer, total.Agent, nil, nil, nil
	}
	customer, customerClamp, err = model.RealtimeCustomerQuota(base, fact.CustomerRatio, fact.PricingVersion)
	if err == nil && fact.AgentUserID > 0 {
		agent, agentClamp, err = model.ResellerProcurementQuota(base, fact.AgentRatio)
	}
	return
}
