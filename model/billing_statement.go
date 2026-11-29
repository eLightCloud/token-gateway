package model

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/types"
	"gorm.io/gorm"
)

const (
	BillingStatementPlatform    = "platform"
	BillingStatementAgent       = "agent"
	BillingStatementProcurement = "procurement"
	BillingStatementSelf        = "self"
	BillingStatementWallet      = "wallet"
)
const billingStatementLimit = 100000

type BillingStatementFilter struct {
	View                             string
	Viewer, Customer, Agent, Channel int
	Ownership, Request, Model        string
	From, Until, AsOf                int64
	USDOnly                          bool `json:",omitempty"`
	platformProcurement              bool
	historicalWalletBefore           int64
	customerBill                     bool
	customerBillLogs                 *customerBillLogRead
}

type BillingStatementRow struct {
	Usage                 map[string]float64       `json:"usage,omitempty"`
	PricingStatus         string                   `json:"pricing_status,omitempty"`
	ProcurementPricing    *BillingStatementPricing `json:"procurement_pricing,omitempty"`
	At                    int64                    `json:"at"`
	Operation             string                   `json:"operation,omitempty"`
	RefundNumber          string                   `json:"refund_number,omitempty"`
	Request               string                   `json:"request_id,omitempty"`
	Customer              int                      `json:"customer_id,omitempty"`
	Agent                 int                      `json:"agent_id,omitempty"`
	Model                 string                   `json:"model,omitempty"`
	Channel               int                      `json:"channel_id,omitempty"`
	Kind                  string                   `json:"kind"`
	Ownership             string                   `json:"ownership,omitempty"`
	Quota                 *int64                   `json:"quota,omitempty"`
	WalletDelta           *int64                   `json:"wallet_delta,omitempty"`
	Procurement           *int64                   `json:"procurement,omitempty"`
	Reservation           *int64                   `json:"reservation,omitempty"`
	PostedAt              int64                    `json:"posted_at,omitempty"`
	Account               string                   `json:"account,omitempty"`
	Pricing               *BillingStatementPricing `json:"pricing,omitempty"`
	HistoricalCNY         string                   `json:"historical_cny,omitempty"`
	walletAdjustment      *customerBillAdjustment
	walletBalanceAfter    *int64
	historicalWalletDebit *customerBillHistoricalDebit
}

type BillingStatementTotal struct {
	CustomerDiscount    BillingDiscountCoverage  `json:"customer_discount" gorm:"-"`
	ProcurementDiscount *BillingDiscountCoverage `json:"procurement_discount,omitempty" gorm:"-"`
	ProcurementSpend    int64                    `json:"procurement_spend,omitempty"`
	ProcurementReturn   int64                    `json:"procurement_return,omitempty"`
	RecordedNetOnly     int64                    `json:"recorded_net_only"`
	PendingPosting      int64                    `json:"pending_posting"`
	Customer            int                      `json:"customer_id"`
	Confirmed           int64                    `json:"confirmed"`
	Refund              int64                    `json:"refund"`
	Net                 int64                    `json:"net"`
	Records             int64                    `json:"records"`
	Review              int64                    `json:"review"`
	Pending             int64                    `json:"pending"`
	Procurement         int64                    `json:"procurement"`
	WalletIn            int64                    `json:"wallet_in"`
	WalletOut           int64                    `json:"wallet_out"`
}

type BillingStatement struct {
	Usage              map[string]float64      `json:"usage,omitempty"`
	BalanceObservedAt  int64                   `json:"balance_observed_at,omitempty"`
	Items              []BillingStatementRow   `json:"items"`
	Totals             BillingStatementTotal   `json:"totals"`
	Customers          []BillingStatementTotal `json:"customers"`
	Next               bool                    `json:"next"`
	AsOf               int64                   `json:"as_of"`
	RecordedUntil      int64                   `json:"recorded_until"`
	Balance            *int64                  `json:"balance,omitempty"`
	Reserved           *int64                  `json:"reserved,omitempty"`
	ProjectionRevision *int64                  `json:"projection_revision,omitempty"`
	// The raw source is a coverage indicator; it is not a transaction total.
	LoggingEnabled                  bool   `json:"logging_enabled"`
	Version                         string `json:"version,omitempty"`
	versionRows                     *billingStatementRows
	customerBillCharges             []CustomerBillIssuedCharge
	customerBillUnloggedSettlements []int64
}

func withBillingStatementRead(ctx context.Context, db *gorm.DB, kind common.DatabaseType, read func(*gorm.DB) error) error {
	isolation := sql.LevelRepeatableRead
	if kind == common.DatabaseTypeSQLite {
		isolation = sql.LevelSerializable
	}
	return db.WithContext(ctx).Transaction(read, &sql.TxOptions{Isolation: isolation, ReadOnly: true})
}

func WithBillingStatementMainRead(ctx context.Context, read func(*gorm.DB) error) error {
	return withBillingStatementRead(ctx, DB, common.MainDatabaseType(), read)
}

type billingStatementSnapshot func(func(main, logs *gorm.DB) error) error

func withBillingStatementSources(ctx context.Context, filter BillingStatementFilter, read func(main, logs *gorm.DB) error) error {
	return WithBillingStatementMainRead(ctx, func(main *gorm.DB) error {
		if DB == LOG_DB {
			return read(main, main)
		}
		if separateStatementHistoryIsOptional(filter) {
			// The reseller ledger owns all of these charges. A separate
			// log store supplies display evidence only.
			historyCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
			defer cancel()
			return read(main, LOG_DB.WithContext(historyCtx))
		}
		if common.UsingLogDatabase(common.DatabaseTypeClickHouse) {
			return read(main, LOG_DB.WithContext(ctx))
		}
		return withBillingStatementRead(ctx, LOG_DB, common.LogDatabaseType(), func(logs *gorm.DB) error {
			return read(main, logs)
		})
	})
}

func ReadBillingStatement(ctx context.Context, filter BillingStatementFilter, page int, detail bool) (*BillingStatement, error) {
	return readBillingStatement(filter, page, detail, func(read func(main, logs *gorm.DB) error) error {
		return withBillingStatementSources(ctx, filter, read)
	})
}

func readBillingStatement(filter BillingStatementFilter, page int, detail bool, snapshot billingStatementSnapshot) (*BillingStatement, error) {
	if filter.View == BillingStatementSelf || filter.View == BillingStatementWallet {
		filter.Customer, filter.Agent, filter.Channel, filter.Ownership = filter.Viewer, 0, 0, ""
	}
	result := &BillingStatement{Items: []BillingStatementRow{}, Customers: []BillingStatementTotal{}, AsOf: filter.AsOf, RecordedUntil: filter.Until, LoggingEnabled: common.LogConsumeEnabled}
	if detail {
		result.versionRows = &billingStatementRows{}
		if page > 0 {
			result.versionRows.keep = page*BillingStatementPageSize + 1
		}
	}
	err := snapshot(func(main, logs *gorm.DB) error {
		if filter.View == BillingStatementAgent || filter.View == BillingStatementProcurement {
			identity, err := GetResellerIdentity(main, filter.Viewer)
			if err != nil {
				return err
			}
			if identity == nil || identity.Kind != "agent" || (!filter.platformProcurement && identity.Activation != "active") {
				return ErrResellerForbidden
			}
			var account ResellerAccount
			if err := main.First(&account, "user_id = ?", filter.Viewer).Error; err != nil {
				return err
			}
			if !account.Enabled && !filter.platformProcurement {
				return ErrResellerForbidden
			}
			if filter.Customer > 0 {
				if err := ResellerManageTarget(main, filter.Viewer, filter.Customer, false); err != nil {
					return err
				}
			}
			if filter.View == BillingStatementProcurement {
				result.Balance, result.Reserved, result.ProjectionRevision = &account.Balance, &account.Reserved, &account.Revision
				result.BalanceObservedAt = filter.AsOf
			}
		}
		if filter.View == BillingStatementWallet {
			return readPersonalWalletStatement(main, logs, filter, result)
		}
		groups := make(map[int]*BillingStatementTotal)
		if filter.Ownership != "direct" && filter.Ownership != "review" {
			if err := readResellerStatement(main, logs, filter, result, groups, detail); err != nil {
				return err
			}
		}
		if filter.View == BillingStatementPlatform || filter.View == BillingStatementSelf {
			if filter.Ownership != "agent" && filter.Agent == 0 {
				known, err := readDirectStatement(main, logs, filter, result, groups, detail)
				if err != nil {
					return err
				}
				if filter.Ownership != "review" {
					if err := readDirectStatementPending(main, filter, groups); err != nil {
						return err
					}
				}
				if err := readDirectTaskStatement(main, logs, filter, result, groups, known, detail); err != nil {
					return err
				}
				if err := readUnlinkedStatementLogs(main, logs, filter, result, groups, known, detail); err != nil {
					return err
				}
			}
		}
		for _, total := range groups {
			total.Net = total.Confirmed - total.Refund
			result.Customers = append(result.Customers, *total)
			result.Totals.Confirmed += total.Confirmed
			result.Totals.RecordedNetOnly += total.RecordedNetOnly
			result.Totals.PendingPosting += total.PendingPosting
			result.Totals.Refund += total.Refund
			result.Totals.Records += total.Records
			result.Totals.Review += total.Review
			result.Totals.Pending += total.Pending
			result.Totals.Procurement += total.Procurement
			result.Totals.mergeDiscountTotals(total)
		}
		result.Totals.Net = result.Totals.Confirmed - result.Totals.Refund
		if filter.View == BillingStatementProcurement && result.Totals.ProcurementDiscount == nil {
			result.Totals.ProcurementDiscount = &BillingDiscountCoverage{}
		}
		sort.Slice(result.Customers, func(i, j int) bool { return result.Customers[i].Customer < result.Customers[j].Customer })
		return nil
	})
	if err != nil {
		return nil, err
	}
	if result.versionRows != nil {
		if err := result.finishVersion(filter); err != nil {
			return nil, err
		}
	} else {
		slices.SortStableFunc(result.Items, compareBillingStatementRow)
	}
	if page > 0 {
		start := min((page-1)*BillingStatementPageSize, len(result.Items))
		end := min(start+BillingStatementPageSize, len(result.Items))
		result.Next = end < len(result.Items)
		result.Items = result.Items[start:end]
	}
	return result, nil
}

func statementGroup(groups map[int]*BillingStatementTotal, id int) *BillingStatementTotal {
	if groups[id] == nil {
		groups[id] = &BillingStatementTotal{Customer: id}
	}
	return groups[id]
}

func resellerStatementEvents(tx *gorm.DB, f BillingStatementFilter) *gorm.DB {
	q := tx.Model(&ResellerEvent{}).Where("occurred_at < ?", f.Until)
	if f.View == BillingStatementAgent || f.View == BillingStatementProcurement {
		q = q.Where("agent_user_id = ?", f.Viewer)
	} else if f.Agent > 0 {
		q = q.Where("agent_user_id = ?", f.Agent)
	}
	if f.Customer > 0 {
		q = q.Where("customer_user_id = ?", f.Customer)
	}
	if f.Channel > 0 {
		q = q.Where("channel_id = ?", f.Channel)
	}
	if f.Request != "" {
		q = q.Where("request_id = ?", f.Request)
	}
	if f.Model != "" {
		q = q.Where("model = ?", f.Model)
	}
	return q
}

func readResellerStatement(tx, logs *gorm.DB, f BillingStatementFilter, result *BillingStatement, groups map[int]*BillingStatementTotal, detail bool) error {
	periodEvents := resellerStatementEvents(tx, f).Where("occurred_at >= ?", f.From)
	query := periodEvents.Session(&gorm.Session{})
	if f.View != BillingStatementProcurement {
		query = query.Where("kind = ? OR (kind = ? AND original_operation_id <> '')", "settle", "refund")
	}
	const grouped = `customer_user_id AS customer, count(*) AS records,
		COALESCE(sum(CASE WHEN kind = 'settle' THEN customer_delta ELSE 0 END),0) AS confirmed,
		COALESCE(sum(CASE WHEN kind = 'refund' AND original_operation_id <> '' THEN -customer_delta ELSE 0 END),0) AS refund`
	fields := grouped
	if f.View == BillingStatementProcurement {
		fields += ", COALESCE(sum(spend_delta),0) AS procurement, COALESCE(sum(CASE WHEN spend_delta > 0 THEN spend_delta ELSE 0 END),0) AS procurement_spend, COALESCE(sum(CASE WHEN spend_delta < 0 THEN -spend_delta ELSE 0 END),0) AS procurement_return, COALESCE(sum(CASE WHEN processed_at IS NULL OR processed_at = 0 OR processed_at > ? THEN 1 ELSE 0 END),0) AS pending_posting"
	}
	var amounts []BillingStatementTotal
	groupQuery := query.Session(&gorm.Session{})
	if f.View == BillingStatementProcurement {
		groupQuery = groupQuery.Select(fields, f.AsOf)
	} else {
		groupQuery = groupQuery.Select(fields)
	}
	if err := groupQuery.Group("customer_user_id").Limit(billingStatementLimit + 1).Scan(&amounts).Error; err != nil {
		return err
	}
	if len(amounts) > billingStatementLimit {
		return ErrBillingReadLimit
	}
	for _, total := range amounts {
		*statementGroup(groups, total.Customer) = total
	}

	// Respect the event-time fence when determining whether a reservation
	// is still pending. Posted time is an independent observation.
	newer := tx.Table("reseller_events AS newer").Select("1").
		Where("newer.request_id = reseller_events.request_id AND newer.version > reseller_events.version AND newer.occurred_at < ?", f.Until)
	var pending []BillingStatementTotal
	if err := resellerStatementEvents(tx, f).Where("kind = ? AND NOT EXISTS (?)", "reserve", newer).
		Select("customer_user_id AS customer,count(*) AS pending").Group("customer_user_id").Limit(billingStatementLimit + 1).Scan(&pending).Error; err != nil {
		return err
	}
	if len(pending) > billingStatementLimit {
		return ErrBillingReadLimit
	}
	for _, item := range pending {
		statementGroup(groups, item.Customer).Pending = item.Pending
	}

	var refundNumbers map[string]string
	if detail {
		var err error
		refundNumbers, err = resellerStatementRefundNumbers(tx, f)
		if err != nil {
			return err
		}
	}
	var walletByOperation map[string]*int64
	if detail && f.View == BillingStatementPlatform && f.Request != "" {
		query = periodEvents
		var receipts []ResellerBillingReceipt
		operations := periodEvents.Session(&gorm.Session{}).Select("operation_id")
		if err := tx.Select("operation_id,wallet_delta").Where("operation_id IN (?) AND wallet_delta IS NOT NULL", operations).
			Limit(billingStatementLimit + 1).Find(&receipts).Error; err != nil {
			return err
		}
		if len(receipts) > billingStatementLimit {
			return ErrBillingReadLimit
		}
		walletByOperation = make(map[string]*int64, len(receipts))
		for _, receipt := range receipts {
			walletByOperation[receipt.OperationID] = receipt.WalletDelta
		}
	}
	const batchSize = 500
	list := query.Select("id,operation_id,request_id,kind,customer_user_id,agent_user_id,model,channel_id,customer_delta,spend_delta,reserve_delta,occurred_at,processed_at,original_operation_id,snapshot,base_quota,agent_target")
	var last int64
	for count := 0; ; {
		var events []ResellerEvent
		if err := list.Session(&gorm.Session{}).Where("id > ?", last).Order("id").Limit(batchSize).Find(&events).Error; err != nil {
			return err
		}
		count += len(events)
		if count > billingStatementLimit {
			return ErrBillingReadLimit
		}
		var rows []BillingStatementRow
		for _, e := range events {
			row := BillingStatementRow{At: e.OccurredAt, Operation: e.OperationID, Request: e.RequestID, Customer: e.CustomerUserID, Agent: e.AgentUserID, Model: e.Model,
				Channel: e.ChannelID, Kind: e.Kind, Ownership: "agent", Quota: &e.CustomerDelta, RefundNumber: refundNumbers[e.OperationID], WalletDelta: walletByOperation[e.OperationID]}
			if e.Kind == "settle" {
				statementGroup(groups, e.CustomerUserID).recordOriginalResellerDiscount(&row, e, f.View == BillingStatementProcurement, f.customerBill)
			}
			if e.Kind == "reserve" {
				row.Quota = nil
				if row.WalletDelta != nil && *row.WalletDelta < 0 {
					row.Kind = "wallet_reserve"
				}
			}
			if e.Kind == "refund" && e.OriginalOperationID == "" {
				row.Kind, row.Quota = "release", nil
			}
			if f.View == BillingStatementProcurement {
				row.Procurement, row.Reservation = &e.SpendDelta, &e.ReserveDelta
				if e.ProcessedAt <= f.AsOf {
					row.PostedAt = e.ProcessedAt
				}
			}
			if detail {
				rows = append(rows, row)
			}
		}
		if err := result.addRowsWithHistoricalCNY(logs, rows, f); err != nil {
			return err
		}
		if len(events) < batchSize {
			return nil
		}
		last = events[len(events)-1].ID
	}
}

type billingStatementRequest struct {
	User int
	ID   string
}

// Personal receipts survive journal cleanup. Only an initial confirmation
// linked by the original operation key has an unambiguous full amount.
// Later historical target-only receipts stay visible without inventing a delta.
func readDirectStatement(tx, logs *gorm.DB, f BillingStatementFilter, result *BillingStatement, groups map[int]*BillingStatementTotal, detail bool) (map[billingStatementRequest]bool, error) {
	q := tx.Model(&ResellerBillingReceipt{}).Where("occurred_at >= ? AND occurred_at < ?", f.From, f.Until).
		Where("fact LIKE ?", `%"agent_user_id":0,%`)
	if f.Customer > 0 {
		q = q.Where("fact LIKE ?", fmt.Sprintf(`%%"user_id":%d,%%`, f.Customer))
	}
	for _, filter := range []struct{ field, value string }{{"request_id", f.Request}, {"model", f.Model}} {
		if filter.value != "" {
			pattern, err := billingReceiptTextPattern(filter.field, filter.value)
			if err != nil {
				return nil, err
			}
			q = q.Where("fact LIKE ? ESCAPE '!'", pattern)
		}
	}
	trace := detail && f.View == BillingStatementPlatform && f.Request != "" && f.Ownership != "review"
	known := make(map[billingStatementRequest]bool)
	seen := 0
	var last ResellerBillingReceipt
	for {
		var receipts []ResellerBillingReceipt
		batch := q.Session(&gorm.Session{})
		if last.OperationID != "" {
			batch = batch.Where("(occurred_at > ? OR (occurred_at = ? AND operation_id > ?))", last.OccurredAt, last.OccurredAt, last.OperationID)
		}
		if err := batch.Order("occurred_at,operation_id").Limit(1000).Find(&receipts).Error; err != nil {
			return nil, err
		}
		requests := make([]string, 0, len(receipts))
		facts := make([]types.PersonalBillingFact, 0, len(receipts))
		for _, r := range receipts {
			var fact types.PersonalBillingFact
			if err := common.UnmarshalJsonStr(r.Fact, &fact); err != nil {
				return nil, err
			}
			if fact.AgentUserID != 0 || !directStatementFactMatches(fact, f) {
				continue
			}
			requests = append(requests, fact.RequestID)
			facts = append(facts, fact)
		}
		seen += len(facts)
		if seen > billingStatementLimit {
			return nil, ErrBillingReadLimit
		}
		states := make(map[string]ResellerRequest, len(requests))
		if len(requests) > 0 {
			var rows []ResellerRequest
			if err := tx.Select("id,customer_user_id,agent_user_id,original_operation_id").Where("id IN ?", requests).Find(&rows).Error; err != nil {
				return nil, err
			}
			for _, r := range rows {
				states[r.ID] = r
			}
		}
		changes, err := directStatementChanges(tx, states, facts, f.Until)
		if err != nil {
			return nil, err
		}
		var issued map[string]CustomerBillIssuedCharge
		if f.customerBill {
			issued, err = readCustomerBillIssuedCharges(tx, f.Customer, requests)
			if err != nil {
				return nil, err
			}
		}
		byOperation := make(map[string]ResellerBillingReceipt, len(receipts))
		for _, r := range receipts {
			byOperation[r.OperationID] = r
		}
		var rows []BillingStatementRow
		for _, fact := range facts {
			state, exists := states[fact.RequestID]
			if !exists || state.CustomerUserID != fact.UserID || state.AgentUserID != 0 {
				continue
			}
			known[billingStatementRequest{fact.UserID, fact.RequestID}] = true
			receipt := byOperation[fact.OperationID]
			row := BillingStatementRow{At: receipt.OccurredAt, Operation: fact.OperationID, Request: fact.RequestID, Customer: fact.UserID, Model: fact.Model,
				Channel: fact.ChannelID, Kind: "review", Ownership: "direct"}
			if trace {
				row.WalletDelta = receipt.WalletDelta
			}
			if fact.Kind == "reserve" || fact.Kind == "pending" || (fact.Kind == "refund" && state.OriginalOperationID == "") {
				if trace {
					row.Kind = "reserve"
					switch {
					case fact.Kind == "refund":
						row.Kind = "release"
					case row.WalletDelta != nil && *row.WalletDelta < 0:
						row.Kind = "wallet_reserve"
					}
					result.addRow(row)
				}
				continue
			}
			if f.Ownership == "review" {
				continue
			}
			if fact.Kind == "settle" && state.OriginalOperationID == fact.OperationID && fact.CustomerTarget >= 0 {
				claim, issued := issued[fact.RequestID]
				if issued && claim.Quota != fact.CustomerTarget {
					statementGroup(groups, fact.UserID).Review++
					continue
				}
				if issued {
					row.At = claim.At
					if row.At < f.From || row.At >= f.Until {
						continue
					}
				}
				total := statementGroup(groups, fact.UserID)
				total.Records++
				row.Kind, row.Quota = "settle", &fact.CustomerTarget
				row.attachConfirmedPricing(fact)
				row.Usage = fact.Usage
				if f.customerBill {
					observeCustomerBillDiscount(&total.CustomerDiscount, row.Pricing, fact.CustomerTarget, customerBillReceiptClaimsDiscount(fact))
				} else {
					total.CustomerDiscount.Observe(row.Pricing, fact.CustomerTarget)
				}
				total.Confirmed += fact.CustomerTarget
				if f.customerBill && detail {
					result.customerBillCharges = append(result.customerBillCharges,
						customerBillCharge(fact.UserID, fact.RequestID, row.At, fact.CustomerTarget, issued && claim.Historical))
				}
			} else if change, exists := changes[fact.OperationID]; exists {
				total := statementGroup(groups, fact.UserID)
				total.Records++
				row.Kind, row.Quota, row.PricingStatus = change.kind, &change.quota, "not_applicable"
				if change.kind == "refund" {
					total.Refund -= change.quota
				} else {
					total.Confirmed += change.quota
				}
			} else {
				total := statementGroup(groups, fact.UserID)
				total.Records++
				total.Review++
			}
			if detail {
				rows = append(rows, row)
			}
		}
		if err := result.addRowsWithHistoricalCNY(logs, rows, f); err != nil {
			return nil, err
		}
		if len(receipts) < 1000 {
			return known, nil
		}
		last = receipts[len(receipts)-1]
	}
}

func readUnlinkedStatementLogs(main, logs *gorm.DB, f BillingStatementFilter, result *BillingStatement, groups map[int]*BillingStatementTotal, known map[billingStatementRequest]bool, detail bool) error {
	base := excludeLegacyBillingDiagnostics(logs.Model(&Log{})).Where("created_at >= ? AND created_at < ? AND type IN ?", f.From, f.Until, []int{LogTypeConsume, LogTypeRefund})
	if f.Customer > 0 {
		base = base.Where("user_id = ?", f.Customer)
	}
	if f.Channel > 0 {
		base = base.Where("channel_id = ?", f.Channel)
	}
	if f.Request != "" {
		base = base.Where("(request_id = ? OR upstream_request_id = ?)", f.Request, f.Request)
	}
	if f.Model != "" {
		base = base.Where("model_name = ?", f.Model)
	}
	const associationBatch = 500
	clickhouse := common.UsingLogDatabase(common.DatabaseTypeClickHouse)
	capRows := billingStatementLimit
	if clickhouse {
		capRows = tokenBillClickHouseExportMaxRows
	} else if f.View == BillingStatementPlatform {
		capRows = tokenBillExportMaxRows
	}
	base = base.Select(tokenBillDiscountColumns + ",billing_source,prompt_tokens,completion_tokens")
	seen := make(map[string]bool)
	var ambiguous map[string]bool
	evidenceAvailable := true
	// All lookups share the main read snapshot, including negative results.
	ordinary := make(map[int]bool)
	readBatch := func(batch []Log) error {
		keys := make([]string, 0, len(batch))
		for _, l := range batch {
			if l.RequestId != "" && !known[billingStatementRequest{l.UserId, l.RequestId}] {
				keys = append(keys, l.RequestId)
			}
		}
		if len(keys) > 0 {
			var requests []ResellerEvent
			if err := main.Model(&ResellerEvent{}).Distinct("request_id", "customer_user_id").Where("request_id IN ?", keys).Find(&requests).Error; err != nil {
				return err
			}
			for _, r := range requests {
				known[billingStatementRequest{r.CustomerUserID, r.RequestID}] = true
			}
		}
		var issued map[string]CustomerBillIssuedCharge
		var originalReceipts map[string]int64
		if f.customerBill && len(keys) > 0 {
			var err error
			issued, err = readCustomerBillIssuedCharges(main, f.Customer, keys)
			if err != nil {
				return err
			}
			originalReceipts, err = customerBillOriginalReceipts(main, f.Customer, keys)
			if err != nil {
				return err
			}
		}
		ids := make([]int, 0, len(batch))
		for _, log := range batch {
			if log.RequestId == "" || log.BillingOperationId == nil || *log.BillingOperationId != "settle:"+log.RequestId ||
				known[billingStatementRequest{log.UserId, log.RequestId}] {
				continue
			}
			if _, checked := ordinary[log.UserId]; !checked {
				ordinary[log.UserId] = false
				ids = append(ids, log.UserId)
			}
		}
		if len(ids) > 0 {
			var users []User
			identities := main.Model(&ResellerIdentity{}).Select("user_id")
			if err := main.Unscoped().Select("id").Where("id IN ? AND (reseller_kind = '' OR reseller_kind IS NULL) AND id NOT IN (?)", ids, identities).Find(&users).Error; err != nil {
				return err
			}
			for _, user := range users {
				ordinary[user.Id] = true
			}
		}
		for _, log := range batch {
			if known[billingStatementRequest{log.UserId, log.RequestId}] {
				continue
			}
			operation := ""
			if log.BillingOperationId != nil {
				operation = *log.BillingOperationId
			}
			if operation != "" && seen[operation] {
				continue
			}
			if operation != "" {
				seen[operation] = true
			}
			at := log.CreatedAt
			var postedAt int64
			var hasMovement bool
			if f.customerBillLogs != nil && billingWalletSource(log) == "wallet" {
				postedAt, hasMovement = f.customerBillLogs.settlementTimes[operation]
			}
			claim, wasIssued := issued[log.RequestId]
			if f.customerBill && originalBillingConsumeLog(log) {
				switch {
				case wasIssued:
					at = claim.At
				case hasMovement:
					at = postedAt
				}
				if at < f.From || at >= f.Until {
					continue
				}
				receiptQuota, hasReceipt := originalReceipts[log.RequestId]
				switch {
				case wasIssued && (claim.Quota != int64(log.Quota) || (hasReceipt && receiptQuota != claim.Quota)):
					statementGroup(groups, log.UserId).Review++
					continue
				case wasIssued && !claim.Historical && (hasReceipt || !hasMovement):
					continue
				case !wasIssued && hasReceipt:
					continue
				}
			} else if at < f.From || at >= f.Until {
				continue
			}
			var meta organizationInvoiceTaskLogMetadata
			parsed := common.UnmarshalJsonStr(log.Other, &meta) == nil
			if parsed && meta.TaskId != "" && known[billingStatementRequest{log.UserId, meta.TaskId}] {
				continue
			}
			verified := ordinary[log.UserId] && log.Type == LogTypeConsume && log.Quota >= 0 &&
				operation == "settle:"+log.RequestId && parsed && !meta.IsTask && meta.TaskId == "" && meta.BillingStage == "" &&
				(billingWalletSource(log) == "wallet" || billingWalletSource(log) == "subscription")
			if f.Ownership == "direct" && !verified || f.Ownership == "review" && verified {
				continue
			}
			total := statementGroup(groups, log.UserId)
			total.Records++
			row := BillingStatementRow{At: at, Operation: operation, Request: log.RequestId, Customer: log.UserId, Model: log.ModelName, Channel: log.ChannelId, Kind: "review", Ownership: "review"}
			if verified {
				quota := int64(log.Quota)
				row.Kind, row.Ownership, row.Quota = "settle", "direct", &quota
				if f.customerBill {
					row.Account = billingWalletSource(log)
				}
				if evidenceAvailable && !ambiguous[operation] {
					row.attachConfirmedLogEvidence(log)
				}
				row.Usage = billingLogTokenUsage(log)
				if f.customerBill {
					observeCustomerBillDiscount(&total.CustomerDiscount, row.Pricing, quota, row.Pricing == nil && customerBillLogClaimsDiscount(log))
				} else {
					total.CustomerDiscount.Observe(row.Pricing, quota)
				}
				total.Confirmed += quota
				if f.customerBill && detail && hasMovement {
					result.customerBillCharges = append(result.customerBillCharges,
						customerBillCharge(log.UserId, log.RequestId, at, quota, wasIssued && claim.Historical))
				}
			} else {
				total.Review++
			}
			if f.View == BillingStatementSelf {
				row.Channel = 0
				row.Operation = ""
			}
			if detail {
				result.addRow(row)
			}
		}
		return nil
	}
	if clickhouse || f.customerBillLogs != nil {
		var rows []Log
		if f.customerBillLogs != nil {
			for _, row := range f.customerBillLogs.rows {
				if row.CreatedAt <= f.AsOf && (row.CreatedAt >= f.From && row.CreatedAt < f.Until ||
					originalBillingConsumeLog(row) && billingWalletSource(row) == "wallet") {
					rows = append(rows, row)
				}
			}
		} else if err := base.Limit(capRows + 1).Find(&rows).Error; err != nil {
			return err
		}
		if len(rows) > capRows {
			return ErrBillingReadLimit
		}
		if clickhouse {
			operations := make([]string, 0, len(rows))
			for _, row := range rows {
				if originalBillingConsumeLog(row) && !known[billingStatementRequest{row.UserId, row.RequestId}] {
					operations = append(operations, *row.BillingOperationId)
				}
			}
			var err error
			ambiguous, err = duplicateBillingLogOperations(logs.Model(&Log{}).Where("type = ? AND created_at <= ?", LogTypeConsume, f.AsOf), operations)
			evidenceAvailable = err == nil
		}
		for batch := range slices.Chunk(rows, associationBatch) {
			if err := readBatch(batch); err != nil {
				return err
			}
		}
		return nil
	}
	const logBatch = 2000
	count := 0
	var last Log
	for {
		q := base.Session(&gorm.Session{})
		if count > 0 {
			if common.UsingLogDatabase(common.DatabaseTypePostgreSQL) {
				q = q.Where("(created_at, id) < (?, ?)", last.CreatedAt, last.Id)
			} else {
				q = q.Where("(created_at < ? OR (created_at = ? AND id < ?))", last.CreatedAt, last.CreatedAt, last.Id)
			}
		}
		var rows []Log
		if err := q.Order("created_at desc,id desc").Limit(logBatch).Find(&rows).Error; err != nil {
			return err
		}
		count += len(rows)
		if count > capRows {
			return ErrBillingReadLimit
		}
		for batch := range slices.Chunk(rows, associationBatch) {
			if err := readBatch(batch); err != nil {
				return err
			}
		}
		if len(rows) < logBatch {
			return nil
		}
		last = rows[len(rows)-1]
	}

}

func ValidateBillingStatementFilter(f BillingStatementFilter) error {
	if f.From <= 0 || f.Until <= f.From || f.AsOf < f.Until-1 || f.Until-f.From > 92*86400 ||
		len(f.Model) > 512 || len(f.Request) > 128 || f.Customer < 0 || f.Agent < 0 || f.Channel < 0 {
		return ErrResellerInvalid
	}
	if f.Ownership != "" && f.Ownership != "direct" && f.Ownership != "agent" && f.Ownership != "review" {
		return ErrResellerInvalid
	}
	return nil
}

func IsBillingStatementForbidden(err error) bool {
	return errors.Is(err, ErrResellerForbidden) || errors.Is(err, gorm.ErrRecordNotFound)
}

func billingWalletSource(log Log) string {
	if log.BillingSource != "" {
		return log.BillingSource
	}
	var metadata struct {
		Source string `json:"billing_source"`
	}
	_ = common.UnmarshalJsonStr(strings.TrimSpace(log.Other), &metadata)
	return metadata.Source
}
