package model

import (
	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/types"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

// The values explain a verified original charge. Subsequent adjustments keep
// their own signed amounts, without reapplying the original discount.
type BillingStatementPricing struct {
	Source   string `json:"source,omitempty"`
	Ratio    string `json:"ratio"`
	Base     int64  `json:"base_quota"`
	Discount int64  `json:"discount_quota"`
	Markup   int64  `json:"markup_quota"`
}

func (row *BillingStatementRow) attachConfirmedPricing(fact types.PersonalBillingFact) {
	if row.Quota == nil || fact.Kind != "settle" || fact.Saturated || fact.BaseQuota < 0 ||
		fact.BaseQuota > int64(common.MaxQuota) || fact.CustomerTarget != *row.Quota || fact.CustomerRatio <= 0 {
		return
	}
	amount, clamp, err := RealtimeCustomerQuota(int(fact.BaseQuota), fact.CustomerRatio, fact.PricingVersion)
	if err != nil || clamp != nil || int64(amount) != *row.Quota {
		return
	}
	source := fact.PricingSource
	if source == "" && fact.AgentUserID > 0 {
		source = "agent"
	}
	row.Pricing = &BillingStatementPricing{
		Source: source, Ratio: decimal.NewFromInt(fact.CustomerRatio).Shift(-6).String(),
		Base: fact.BaseQuota, Discount: max(0, fact.BaseQuota-*row.Quota), Markup: max(0, *row.Quota-fact.BaseQuota),
	}
}

func (row *BillingStatementRow) attachConfirmedLogEvidence(log Log) {
	if row.Quota == nil {
		return
	}
	row.Pricing = BillingLogCustomerDiscount(log)
	row.attachHistoricalCNY(log)
}

func (row *BillingStatementRow) attachHistoricalCNY(log Log) {
	if money := VerifiedBillingLogMoneySnapshot(log.Type, *row.Quota, log.Other); money != nil {
		row.HistoricalCNY = money.Amount
	}
}

func separateStatementHistoryIsOptional(filter BillingStatementFilter) bool {
	return DB != LOG_DB && (filter.View == BillingStatementAgent || filter.View == BillingStatementProcurement ||
		filter.Agent > 0 || filter.Ownership == "agent")
}

// Receipts and reseller events own the charge. The linked consume log can
// explain its historical currency conversion but cannot change the charge.
func (s *BillingStatement) addRowsWithHistoricalCNY(logs *gorm.DB, rows []BillingStatementRow, filter BillingStatementFilter) error {
	var evidence map[string]*Log
	if !filter.USDOnly {
		var err error
		evidence, err = readStatementHistoricalCNY(logs, rows, filter.AsOf)
		if err != nil && !separateStatementHistoryIsOptional(filter) {
			return err
		}
	}
	for _, row := range rows {
		if row.Kind == "settle" && row.PricingStatus != "not_applicable" && row.Quota != nil {
			if fact := evidence["settle:"+row.Request]; fact != nil &&
				fact.UserId == row.Customer && fact.ModelName == row.Model && fact.ChannelId == row.Channel && int64(fact.Quota) == *row.Quota &&
				BillingLogDiscountStatus(*fact, nil) != "pending" {
				row.attachHistoricalCNY(*fact)
			}
		}
		if filter.View == BillingStatementSelf {
			row.Agent, row.Channel, row.Operation = 0, 0, ""
		}
		s.addRow(row)
	}
	return nil
}

func readStatementHistoricalCNY(logs *gorm.DB, rows []BillingStatementRow, asOf int64) (map[string]*Log, error) {
	operations := make([]string, 0, len(rows))
	for _, row := range rows {
		if row.Kind == "settle" && row.PricingStatus != "not_applicable" && row.Quota != nil && row.Request != "" {
			operations = append(operations, "settle:"+row.Request)
		}
	}
	evidence := make(map[string]*Log, len(operations))
	if len(operations) > 0 {
		originals := logs.Model(&Log{}).Where("type = ? AND created_at <= ?", LogTypeConsume, asOf)
		duplicates, err := duplicateBillingLogOperations(originals, operations)
		if err != nil {
			return nil, err
		}
		unique := operations[:0]
		for _, operation := range operations {
			if !duplicates[operation] {
				unique = append(unique, operation)
			}
		}
		var facts []Log
		if len(unique) > 0 {
			if err := originals.Session(&gorm.Session{}).Select(tokenBillDiscountColumns).
				Where("billing_operation_id IN ?", unique).Find(&facts).Error; err != nil {
				return nil, err
			}
			for i := range facts {
				if fact := &facts[i]; originalBillingConsumeLog(*fact) {
					evidence[*fact.BillingOperationId] = fact
				}
			}
		}
	}
	return evidence, nil
}

// Returns nil for adjustments and legacy facts with no provable original price.
func resellerStatementEventPricing(e ResellerEvent) *BillingStatementPricing {
	if e.Kind != "settle" || e.OriginalOperationID != e.OperationID || e.Snapshot == "" {
		return nil
	}
	var fact types.PersonalBillingFact
	if common.UnmarshalJsonStr(e.Snapshot, &fact) != nil || !originalResellerPriceFact(e, fact) {
		return nil
	}
	row := BillingStatementRow{Quota: &e.CustomerDelta}
	row.attachConfirmedPricing(fact)
	return row.Pricing
}
