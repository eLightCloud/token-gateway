package types

import (
	"errors"

	"github.com/QuantumNous/new-api/common"
)

// SeedanceStageCharge keeps each money owner's target after the stage's
// own pricing, discounts and rounding. Only Customer is charged to the caller.
type SeedanceStageCharge struct {
	Base     int `json:"base"`
	Customer int `json:"customer"`
	Agent    int `json:"agent"`
}

type SeedanceDualCharge struct {
	Generation  SeedanceStageCharge `json:"generation"`
	Enhancement SeedanceStageCharge `json:"enhancement"`
	Tokens      int                 `json:"tokens"`
}

func (c SeedanceDualCharge) Totals() (SeedanceStageCharge, error) {
	g, e := c.Generation, c.Enhancement
	if min(g.Base, g.Customer, g.Agent, e.Base, e.Customer, e.Agent) < 0 {
		return SeedanceStageCharge{}, errors.New("negative Seedance stage charge")
	}
	base, err := common.QuotaFromFloatStrict(float64(g.Base) + float64(e.Base))
	if err != nil {
		return SeedanceStageCharge{}, err
	}
	customer, err := common.QuotaFromFloatStrict(float64(g.Customer) + float64(e.Customer))
	if err != nil {
		return SeedanceStageCharge{}, err
	}
	agent, err := common.QuotaFromFloatStrict(float64(g.Agent) + float64(e.Agent))
	if err != nil {
		return SeedanceStageCharge{}, err
	}
	return SeedanceStageCharge{Base: base, Customer: customer, Agent: agent}, nil
}
