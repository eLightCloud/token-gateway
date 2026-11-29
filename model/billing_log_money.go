package model

import (
	"encoding/json"

	"github.com/QuantumNous/new-api/common"
	"github.com/shopspring/decimal"
)

// LogMoneySnapshot reads historical conversion evidence from a billing log.
func LogMoneySnapshot(other string) *BillingMoneySnapshot {
	var metadata struct {
		Money json.RawMessage `json:"money_snapshot"`
	}
	if common.UnmarshalJsonStr(other, &metadata) != nil {
		return nil
	}
	return ReadBillingMoneyFact(string(metadata.Money))
}

// VerifiedBillingLogMoneySnapshot requires the frozen conversion and its
// stored amount to agree with the signed log charge.
func VerifiedBillingLogMoneySnapshot(kind int, quota int64, other string) *BillingMoneySnapshot {
	money := LogMoneySnapshot(other)
	if money == nil {
		return nil
	}
	if kind == LogTypeRefund && quota > 0 {
		quota = -quota
	}
	expected, err := money.WithQuota(quota)
	if err != nil {
		return nil
	}
	recordedAmount := decimal.RequireFromString(money.Amount)
	expectedAmount := decimal.RequireFromString(expected.Amount)
	if kind == LogTypeRefund {
		// Older refund logs captured the same monetary fact as a positive
		// amount. The refund type determines the display sign.
		recordedAmount, expectedAmount = recordedAmount.Abs(), expectedAmount.Abs()
	}
	if !recordedAmount.Equal(expectedAmount) {
		return nil
	}
	return expected
}
