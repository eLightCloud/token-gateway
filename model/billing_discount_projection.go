package model

import (
	"context"
	"slices"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/types"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

type BillingDiscountCoverage struct {
	Base         int64                               `json:"base_quota"`
	Charged      int64                               `json:"charged_quota"`
	Discount     int64                               `json:"discount_quota"`
	Markup       int64                               `json:"markup_quota"`
	Eligible     int64                               `json:"eligible"`
	Verified     int64                               `json:"verified"`
	UnknownScope bool                                `json:"unknown_scope,omitempty"`
	Rates        map[string]BillingDiscountRateTotal `json:"rates,omitempty"`
}

type BillingDiscountRateTotal struct {
	Source   string `json:"source,omitempty"`
	Ratio    string `json:"ratio"`
	Base     int64  `json:"base_quota"`
	Charged  int64  `json:"charged_quota"`
	Discount int64  `json:"discount_quota"`
	Markup   int64  `json:"markup_quota"`
}

func (c *BillingDiscountCoverage) Observe(price *BillingStatementPricing, charged int64) {
	c.Eligible++
	if price != nil {
		c.Verified++
		c.Base += price.Base
		c.Charged += charged
		c.Discount += price.Discount
		c.Markup += price.Markup
		c.addRate(price.Source+"/"+price.Ratio, BillingDiscountRateTotal{
			Source: price.Source, Ratio: price.Ratio, Base: price.Base, Charged: charged, Discount: price.Discount, Markup: price.Markup,
		})
	}
}

func (c *BillingDiscountCoverage) merge(other BillingDiscountCoverage) {
	c.Base += other.Base
	c.Charged += other.Charged
	c.Discount += other.Discount
	c.Markup += other.Markup
	c.Eligible += other.Eligible
	c.Verified += other.Verified
	c.UnknownScope = c.UnknownScope || other.UnknownScope
	for key, rate := range other.Rates {
		c.addRate(key, rate)
	}
}

func (c *BillingDiscountCoverage) addRate(key string, rate BillingDiscountRateTotal) {
	if c.Rates == nil {
		c.Rates = make(map[string]BillingDiscountRateTotal)
	}
	total := c.Rates[key]
	total.Source, total.Ratio = rate.Source, rate.Ratio
	total.Base += rate.Base
	total.Charged += rate.Charged
	total.Discount += rate.Discount
	total.Markup += rate.Markup
	c.Rates[key] = total
}

func (c BillingDiscountCoverage) Status() string {
	switch {
	case !c.UnknownScope && c.Eligible == 0:
		return "not_applicable"
	case c.Verified == 0:
		return "unavailable"
	case !c.UnknownScope && c.Eligible == c.Verified:
		return "complete"
	default:
		return "partial"
	}
}

func BillingDiscountRowStatus(kind string, price *BillingStatementPricing) string {
	switch {
	case price != nil:
		return "verified"
	case kind == "reserve" || kind == "wallet_reserve" || kind == "pending":
		return "pending"
	case kind == "settle" || kind == "net" || kind == "review" || kind == TokenBillTypeConsume:
		return "missing"
	default:
		return "not_applicable"
	}
}

func originalResellerPriceFact(e ResellerEvent, fact types.PersonalBillingFact) bool {
	return e.Kind == "settle" && fact.Kind == "settle" && e.OperationID != "" && e.OriginalOperationID == e.OperationID &&
		fact.OperationID == e.OperationID && fact.RequestID == e.RequestID && fact.UserID == e.CustomerUserID &&
		fact.AgentUserID == e.AgentUserID && fact.Model == e.Model && fact.ChannelID == e.ChannelID
}

func resellerProcurementDiscount(e ResellerEvent, fact types.PersonalBillingFact) *BillingStatementPricing {
	if fact.Saturated || fact.AgentUserID <= 0 || fact.BaseQuota < 0 || fact.BaseQuota > int64(common.MaxQuota) ||
		fact.BaseQuota != e.BaseQuota || fact.AgentTarget != e.SpendDelta || e.AgentTarget != e.SpendDelta {
		return nil
	}
	quota, clamp, err := ResellerProcurementQuota(int(fact.BaseQuota), fact.AgentRatio)
	if err != nil || clamp != nil || int64(quota) != e.SpendDelta {
		return nil
	}
	return &BillingStatementPricing{
		Ratio: decimal.NewFromInt(fact.AgentRatio).Shift(-6).String(), Base: fact.BaseQuota,
		Discount: max(0, fact.BaseQuota-e.SpendDelta), Markup: max(0, e.SpendDelta-fact.BaseQuota),
	}
}

func (row *BillingStatementRow) attachResellerDiscounts(e ResellerEvent, fact types.PersonalBillingFact, procurement bool) {
	if !originalResellerPriceFact(e, fact) {
		return
	}
	row.attachConfirmedPricing(fact)
	row.Usage = fact.Usage
	if procurement {
		row.ProcurementPricing = resellerProcurementDiscount(e, fact)
	}
}

func (t *BillingStatementTotal) mergeDiscountTotals(other *BillingStatementTotal) {
	t.CustomerDiscount.merge(other.CustomerDiscount)
	t.ProcurementSpend += other.ProcurementSpend
	t.ProcurementReturn += other.ProcurementReturn
	if other.ProcurementDiscount != nil {
		if t.ProcurementDiscount == nil {
			t.ProcurementDiscount = &BillingDiscountCoverage{}
		}
		t.ProcurementDiscount.merge(*other.ProcurementDiscount)
	}
}

func billingLogTokenUsage(log Log) map[string]float64 {
	if log.PromptTokens == 0 && log.CompletionTokens == 0 {
		return nil
	}
	return map[string]float64{"input_tokens": float64(log.PromptTokens), "output_tokens": float64(log.CompletionTokens)}
}

func originalBillingConsumeLog(log Log) bool {
	return log.Type == LogTypeConsume && log.RequestId != "" && log.Quota >= 0 &&
		log.BillingOperationId != nil && *log.BillingOperationId == "settle:"+log.RequestId
}

func BillingLogDiscountStatus(log Log, price *BillingStatementPricing) string {
	if log.Type != LogTypeConsume {
		return "not_applicable"
	}
	var metadata organizationInvoiceTaskLogMetadata
	if common.UnmarshalJsonStr(log.Other, &metadata) == nil && metadata.BillingStage == "reservation" {
		return "pending"
	}
	return BillingDiscountRowStatus(TokenBillTypeConsume, price)
}

// BillingLogCustomerDiscount reads pricing only from a provable original
// settlement. The gateway's recorded charge can still be used independently.
func BillingLogCustomerDiscount(log Log) *BillingStatementPricing {
	if !originalBillingConsumeLog(log) {
		return nil
	}
	proof, ok := organizationInvoiceDiscountEvidence(organizationInvoiceExpenseLog{
		UserId: log.UserId, ModelName: log.ModelName, Quota: int64(log.Quota), Other: log.Other,
	})
	if !ok {
		return nil
	}
	return &BillingStatementPricing{
		Source: proof.Source, Ratio: decimal.NewFromInt(proof.Ratio).Shift(-6).String(), Base: proof.Base,
		Discount: max(0, proof.Base-proof.Charged), Markup: max(0, proof.Charged-proof.Base),
	}
}

// The relational stores enforce unique delivery IDs. A ClickHouse delivery
// retried after acknowledgement loss can leave several copies. Without a
// unique source row, withhold the price proof consistently across pages.
func duplicateBillingLogOperations(query *gorm.DB, operations []string) (map[string]bool, error) {
	if len(operations) == 0 || !common.UsingLogDatabase(common.DatabaseTypeClickHouse) {
		return nil, nil
	}
	ctx, cancel := context.WithTimeout(query.Statement.Context, 5*time.Second)
	defer cancel()
	query = query.WithContext(ctx)
	keys := slices.Clone(operations)
	slices.Sort(keys)
	duplicates := make(map[string]bool)
	for batch := range slices.Chunk(slices.Compact(keys), 1000) {
		var repeated []string
		if err := query.Session(&gorm.Session{}).Select("billing_operation_id").
			Where("billing_operation_id IN ?", batch).Group("billing_operation_id").
			Having("count(*) > 1").Scan(&repeated).Error; err != nil {
			return nil, err
		}
		for _, operation := range repeated {
			duplicates[operation] = true
		}
	}
	return duplicates, nil
}

func projectOriginalBillingLogDiscounts(logDB *gorm.DB, logs []*Log) ([]*BillingStatementPricing, map[string]bool, error) {
	prices := make([]*BillingStatementPricing, len(logs))
	var duplicates map[string]bool
	if common.UsingLogDatabase(common.DatabaseTypeClickHouse) {
		operations := make([]string, 0, len(logs))
		for _, log := range logs {
			if originalBillingConsumeLog(*log) {
				operations = append(operations, *log.BillingOperationId)
			}
		}
		var err error
		duplicates, err = duplicateBillingLogOperations(logDB.Model(&Log{}).Where("type = ?", LogTypeConsume), operations)
		if err != nil {
			return prices, nil, err
		}
	}
	for i, log := range logs {
		if originalBillingConsumeLog(*log) && !duplicates[*log.BillingOperationId] {
			prices[i] = BillingLogCustomerDiscount(*log)
		}
	}
	return prices, duplicates, nil
}

// BillingLogCustomerDiscounts projects the original evidence in a matched
// display export. Financial or usage data stays available if proof is missing.
func BillingLogCustomerDiscounts(ctx context.Context, logs []*Log) []*BillingStatementPricing {
	prices, _, _ := projectOriginalBillingLogDiscounts(LOG_DB.WithContext(ctx), logs)
	return prices
}

func projectOrganizationUsageBillingEvidence(ctx context.Context, rows []OrganizationUsageLogItem) {
	logs := make([]*Log, len(rows))
	for i, row := range rows {
		logs[i] = &Log{Type: row.Type, UserId: row.UserId, ModelName: row.ModelName, Quota: row.Quota, Other: row.Other,
			RequestId: row.RequestId, BillingOperationId: row.BillingOperationId}
	}
	prices := BillingLogCustomerDiscounts(ctx, logs)
	for i, log := range logs {
		row := &rows[i]
		row.MoneySnapshot = VerifiedBillingLogMoneySnapshot(log.Type, int64(log.Quota), log.Other)
		row.Pricing, row.PricingStatus = prices[i], BillingLogDiscountStatus(*log, prices[i])
		row.Other = ""
	}
}

func (d *OrganizationInvoiceDiscounts) CustomerCoverage() *BillingDiscountCoverage {
	if d == nil {
		return nil
	}
	total := BillingDiscountCoverage{Eligible: d.RawRows}
	for _, row := range d.Rows {
		total.Base += row.Base
		total.Charged += row.Charged
		total.Discount += max(0, row.Base-row.Charged)
		total.Markup += max(0, row.Charged-row.Base)
		total.Verified += row.Records
	}
	total.UnknownScope = d.Status != "complete" && d.RawRows <= total.Verified
	return &total
}

func (t *BillingStatementTotal) recordOriginalResellerDiscount(row *BillingStatementRow, event ResellerEvent, procurement, customerBill bool) {
	if event.OriginalOperationID != "" && event.OriginalOperationID != event.OperationID {
		row.PricingStatus = "not_applicable"
		return
	}
	var fact types.PersonalBillingFact
	if common.UnmarshalJsonStr(event.Snapshot, &fact) == nil {
		row.attachResellerDiscounts(event, fact, procurement)
	}
	if customerBill {
		observeCustomerBillDiscount(&t.CustomerDiscount, row.Pricing, event.CustomerDelta, customerBillReceiptClaimsDiscount(fact))
	} else {
		t.CustomerDiscount.Observe(row.Pricing, event.CustomerDelta)
	}
	if procurement {
		if t.ProcurementDiscount == nil {
			t.ProcurementDiscount = &BillingDiscountCoverage{}
		}
		t.ProcurementDiscount.Observe(row.ProcurementPricing, event.SpendDelta)
	}
}

func readResellerActivityDiscounts(query *gorm.DB, procurement bool) (*BillingStatementTotal, error) {
	total := &BillingStatementTotal{}
	if procurement {
		total.ProcurementDiscount = &BillingDiscountCoverage{}
	}
	query = query.Session(&gorm.Session{}).Where("kind = ? OR (kind = ? AND original_operation_id <> '')", "settle", "refund")
	rows, err := query.Select("id,operation_id,request_id,kind,customer_user_id,agent_user_id,model,channel_id,customer_delta,spend_delta,original_operation_id,snapshot,base_quota,agent_target").Limit(billingStatementLimit + 1).Rows()
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for count := 0; rows.Next(); count++ {
		if count >= billingStatementLimit {
			return nil, ErrBillingReadLimit
		}
		var event ResellerEvent
		if err := query.ScanRows(rows, &event); err != nil {
			return nil, err
		}
		if procurement {
			total.Procurement += event.SpendDelta
			total.ProcurementSpend += max(0, event.SpendDelta)
			total.ProcurementReturn += max(0, -event.SpendDelta)
		}
		if event.Kind == "refund" {
			total.Refund -= event.CustomerDelta
			continue
		}
		total.Confirmed += event.CustomerDelta
		row := BillingStatementRow{Quota: &event.CustomerDelta}
		total.recordOriginalResellerDiscount(&row, event, procurement, false)
	}
	total.Net = total.Confirmed - total.Refund
	return total, rows.Err()
}
