package model

type OrganizationUsageHistoricalCoverage struct {
	Status   string `json:"status"`
	Reason   string `json:"reason,omitempty"`
	Verified int64  `json:"verified"`
	Missing  int64  `json:"missing"`
}

func (payload *OrganizationUsageSummaryPayload) setHistoricalAmounts(amounts *HistoricalBillTotals, readErr error) {
	coverage := OrganizationUsageHistoricalCoverage{Status: "unavailable", Missing: payload.RequestCount}
	switch {
	case readErr != nil:
		coverage.Reason = "source_read_failed"
	case amounts == nil || amounts.Recorded+amounts.Missing != payload.RequestCount:
		coverage.Reason = "different_record_count"
	default:
		coverage.Verified, coverage.Missing = amounts.Recorded, amounts.Missing
		payload.HistoricalAmounts = amounts
		switch {
		case coverage.Missing == 0:
			coverage.Status = "complete"
		case coverage.Verified > 0:
			coverage.Status = "partial"
			coverage.Reason = "missing_amount_evidence"
		default:
			coverage.Reason = "missing_amount_evidence"
		}
	}
	payload.HistoricalAmountCoverage = &coverage
}
