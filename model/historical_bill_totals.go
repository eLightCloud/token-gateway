package model

import (
	"context"

	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

// HistoricalBillTotals represents only verified amounts from money snapshots.
type HistoricalBillTotals struct {
	ConsumeCNY decimal.Decimal `json:"consume_cny"`
	RefundCNY  decimal.Decimal `json:"refund_cny"`
	Net        decimal.Decimal `json:"net_cny"`
	Recorded   int64           `json:"recorded"`
	Missing    int64           `json:"missing"`
}

func (totals HistoricalBillTotals) NetCNY() decimal.Decimal {
	return totals.ConsumeCNY.Add(totals.RefundCNY)
}

func (totals *HistoricalBillTotals) readLogs(query *gorm.DB) error {
	rows, err := query.Select("type, quota, other").Rows()
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var kind int
		var quota int64
		var other *string
		if err := rows.Scan(&kind, &quota, &other); err != nil {
			return err
		}
		totals.observeLog(kind, quota, other)
	}
	totals.Net = totals.NetCNY()
	return rows.Err()
}

func (totals *HistoricalBillTotals) observeLog(kind int, quota int64, other *string) {
	var snapshot *BillingMoneySnapshot
	if other != nil {
		snapshot = VerifiedBillingLogMoneySnapshot(kind, quota, *other)
	}
	if snapshot == nil {
		totals.Missing++
		return
	}
	amount := decimal.RequireFromString(snapshot.Amount)
	if kind == LogTypeRefund {
		totals.RefundCNY = totals.RefundCNY.Sub(amount.Abs())
	} else {
		totals.ConsumeCNY = totals.ConsumeCNY.Add(amount)
	}
	totals.Recorded++
}

// organizationUsageHistoricalTotals aggregates the exact same published cells
// and filters as usage. Decimal strings avoid SQLite's floating-point SUM.
func organizationUsageHistoricalTotals(ctx context.Context, snapshot *OrganizationUsageSnapshot, cover []OrganizationUsageSlice) (*HistoricalBillTotals, error) {
	rows, err := organizationUsageCellQuery(ctx, snapshot, snapshotScope(snapshot), cover).
		Select("c.historical_cny, c.historical_count, c.request_count").Rows()
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var totals HistoricalBillTotals
	for rows.Next() {
		var amount string
		var recorded, requests int64
		if err := rows.Scan(&amount, &recorded, &requests); err != nil {
			return nil, err
		}
		if recorded > 0 {
			value, err := decimal.NewFromString(amount)
			if err != nil {
				return nil, err
			}
			totals.ConsumeCNY = totals.ConsumeCNY.Add(value)
		}
		totals.Recorded += recorded
		totals.Missing += requests - recorded
	}
	totals.Net = totals.NetCNY()
	return &totals, rows.Err()
}
