package model

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/QuantumNous/new-api/common"
	"gorm.io/gorm"
)

type CustomerBillRow struct {
	Key           string                  `json:"key,omitempty"`
	At            int64                   `json:"at"`
	Kind          string                  `json:"kind"`
	Request       string                  `json:"request_id,omitempty"`
	Reference     string                  `json:"reference,omitempty"`
	Refund        string                  `json:"refund_number,omitempty"`
	Model         string                  `json:"model,omitempty"`
	Amount        string                  `json:"amount,omitempty"`
	Balance       string                  `json:"balance,omitempty"`
	Adjustment    *CustomerBillAdjustment `json:"adjustment,omitempty"`
	Discount      string                  `json:"discount,omitempty"`
	Usage         map[string]float64      `json:"usage,omitempty"`
	fundingSource string
	pricing       *CustomerBillPricingDisplay
}

type CustomerBill struct {
	Customer                   int                       `json:"customer_id"`
	Name                       string                    `json:"name"`
	From                       int64                     `json:"from"`
	Until                      int64                     `json:"until"`
	AsOf                       int64                     `json:"as_of"`
	Currency                   string                    `json:"currency"`
	Opening                    string                    `json:"opening,omitempty"`
	Closing                    string                    `json:"closing,omitempty"`
	Inflow                     string                    `json:"inflow"`
	Outflow                    string                    `json:"outflow"`
	Consumption                string                    `json:"consumption"`
	Refund                     string                    `json:"refund"`
	Net                        string                    `json:"net"`
	Discount                   string                    `json:"discount,omitempty"`
	DiscountCoverage           BillingDiscountCoverage   `json:"discount_coverage"`
	ExpenseCoverageLimited     bool                      `json:"expense_coverage_limited,omitempty"`
	UnderReview                bool                      `json:"under_review"`
	WalletBalanceGap           string                    `json:"wallet_balance_gap,omitempty"`
	Wallet                     []CustomerBillRow         `json:"wallet"`
	Expenses                   []CustomerBillRow         `json:"expenses"`
	WalletMore                 bool                      `json:"wallet_more"`
	ExpensesMore               bool                      `json:"expenses_more"`
	Version                    string                    `json:"version"`
	HistoricalEvidenceVersion  string                    `json:"historical_evidence_version,omitempty"`
	ReconciliationPending      bool                      `json:"reconciliation_pending,omitempty"`
	WalletReceiptCutoffMissing bool                      `json:"wallet_receipt_cutoff_missing,omitempty"`
	Issued                     *CustomerBillIssueVersion `json:"issued,omitempty"`
	issueCharges               []CustomerBillIssuedCharge
	historicalProofs           []*customerBillDebitProof
	historicalProofAt          int64
	historicalInputs           string
}

// ReadCustomerBill projects confirmed amounts and wallet facts for a single
// platform customer. The version includes the unpaginated USD projection.
func ReadCustomerBill(ctx context.Context, filter BillingStatementFilter, walletPage, expensesPage int, expenseReference string) (*CustomerBill, error) {
	bill, err := readCustomerBill(ctx, filter, true)
	if err != nil {
		return nil, err
	}
	versioned := *bill
	versioned.WalletBalanceGap = ""
	payload, err := common.Marshal(&versioned)
	if err != nil {
		return nil, err
	}
	bill.Version = fmt.Sprintf("%s-%x", common.BillingReportFormat, sha256.Sum256(payload))
	bill.Wallet, bill.WalletMore = customerBillPage(bill.Wallet, walletPage)
	if expenseReference != "" {
		bill.Expenses = slices.DeleteFunc(bill.Expenses, func(row CustomerBillRow) bool {
			return row.Request != expenseReference && row.Reference != expenseReference && row.Refund != expenseReference
		})
	}
	bill.Expenses, bill.ExpensesMore = customerBillPage(bill.Expenses, expensesPage)
	return bill, nil
}

func readCustomerBill(ctx context.Context, filter BillingStatementFilter, detail bool) (*CustomerBill, error) {
	if filter.Customer <= 0 || filter.View != BillingStatementPlatform || ValidateBillingStatementFilter(filter) != nil || filter.AsOf > common.GetTimestamp() {
		return nil, ErrResellerInvalid
	}
	return readReconciledCustomerBill(ctx, filter, detail)
}

func readCustomerBillProjection(ctx context.Context, filter BillingStatementFilter, detail bool, historicalBefore int64, cached *CustomerBillReconciliation) (*CustomerBill, error) {
	if filter.Customer <= 0 || filter.View != BillingStatementPlatform || ValidateBillingStatementFilter(filter) != nil || filter.AsOf > common.GetTimestamp() {
		return nil, ErrResellerInvalid
	}
	usd, err := customerBillUSDFormatter()
	if err != nil {
		return nil, err
	}
	bill := &CustomerBill{Customer: filter.Customer, From: filter.From, Until: filter.Until, AsOf: filter.AsOf, Currency: "USD",
		Wallet: []CustomerBillRow{}, Expenses: []CustomerBillRow{}}
	filter.USDOnly, filter.customerBill = true, true
	var statement *BillingStatement
	err = withBillingStatementSources(ctx, filter, func(main, logs *gorm.DB) error {
		// Both projections use one read of the consume logs, including any
		// prior-period logs matched to committed wallet movements.
		filter.customerBillLogs = &customerBillLogRead{}
		if err := readCustomerBillWallet(main, logs, filter, bill, usd, historicalBefore, cached); err != nil {
			return err
		}
		var err error
		statement, err = readBillingStatement(filter, 0, detail, func(read func(main, logs *gorm.DB) error) error {
			return read(main, logs)
		})
		return err
	})
	if err != nil {
		return nil, err
	}
	bill.Consumption, bill.Refund, bill.Net = usd(statement.Totals.Confirmed), usd(statement.Totals.Refund), usd(statement.Totals.Net)
	bill.DiscountCoverage = statement.Totals.CustomerDiscount
	bill.DiscountCoverage.UnknownScope = bill.DiscountCoverage.UnknownScope || bill.ExpenseCoverageLimited
	if bill.DiscountCoverage.Discount > 0 {
		bill.Discount = usd(bill.DiscountCoverage.Discount)
	}
	bill.issueCharges = statement.customerBillCharges
	bill.UnderReview = bill.UnderReview || bill.ExpenseCoverageLimited || statement.Totals.Review > 0 || statement.Totals.Pending > 0 || statement.Totals.RecordedNetOnly != 0
	for _, row := range slices.Backward(statement.Items) {
		if row.Quota == nil || row.Kind != "settle" && row.Kind != "refund" {
			continue
		}
		item := CustomerBillRow{At: row.At, Kind: row.Kind, Request: row.Request, Reference: row.Operation, Refund: row.RefundNumber, Model: row.Model, Amount: usd(*row.Quota), fundingSource: row.Account}
		if row.Kind == "settle" {
			item.Usage = row.Usage
			if row.Pricing != nil {
				if customerBillAppliedDiscount(row.Pricing) {
					item.Discount = usd(row.Pricing.Discount)
				}
				if row.Pricing.Ratio != "1" {
					item.pricing = &CustomerBillPricingDisplay{
						Base: usd(row.Pricing.Base), Source: row.Pricing.Source, Ratio: row.Pricing.Ratio,
					}
				}
			}
		}
		bill.Expenses = append(bill.Expenses, item)
	}
	return bill, nil
}

func customerBillPage(rows []CustomerBillRow, page int) ([]CustomerBillRow, bool) {
	if page < 1 {
		return rows, false
	}
	start := min((page-1)*BillingStatementPageSize, len(rows))
	end := min(start+BillingStatementPageSize, len(rows))
	return rows[start:end], end < len(rows)
}

// The last committed adjustment before the period bounds the lookback.
func lastCustomerBillAdjustmentAt(main *gorm.DB, customer int, from int64) (int64, error) {
	var admin UserQuotaAdjustment
	if err := main.Select("created_at").Where("user_id = ? AND created_at < ?", customer, from).Order("created_at DESC, id DESC").Limit(1).Find(&admin).Error; err != nil {
		return 0, err
	}
	var agent ResellerQuotaAdjustment
	if err := main.Select("occurred_at").Where("user_id = ? AND account_kind = ? AND occurred_at < ?", customer, "customer", from).Order("occurred_at DESC, id DESC").Limit(1).Find(&agent).Error; err != nil {
		return 0, err
	}
	return max(agent.OccurredAt, admin.CreatedAt), nil
}

func readCustomerBillWallet(main, logs *gorm.DB, filter BillingStatementFilter, bill *CustomerBill, usd func(int64) string, historicalBefore int64, cached *CustomerBillReconciliation) error {
	var user User
	if err := customerBillCustomers(main).Select("id", "username", "display_name", "quota", "created_at", "reseller_kind").First(&user, filter.Customer).Error; err != nil {
		return err
	}
	bill.Name = user.DisplayName
	if bill.Name == "" {
		bill.Name = user.Username
	}
	var retention OrganizationInvoiceLogRetention
	if err := main.Where("id = ?", 1).Limit(1).Find(&retention).Error; err != nil {
		return err
	}
	// A wallet coverage cutover proves balance movements only. Ordinary
	// synchronous consumption can still depend on the retained consume logs.
	if user.ResellerKind != "agent_customer" {
		clearedBefore := retention.ClearedBefore
		if common.UsingLogDatabase(common.DatabaseTypeClickHouse) {
			if ttl := int64(clickHouseLogTTLDays()); ttl > 0 && ttl <= filter.AsOf/86400 {
				clearedBefore = max(clearedBefore, common.GetTimestamp()-ttl*86400+1)
			}
		}
		bill.ExpenseCoverageLimited = !common.LogConsumeEnabled || max(filter.From, user.CreatedAt) < clearedBefore
	}
	walletFilter := filter
	walletFilter.Viewer = user.Id
	var statement BillingStatement
	var current *int64
	coveredFrom := int64(math.MaxInt64)
	coverageSince := customerWalletReceiptCutoff()
	if common.LogConsumeEnabled {
		prior, err := lastCustomerBillAdjustmentAt(main, user.Id, filter.From)
		if err != nil {
			return err
		}
		proof := walletFilter
		if prior > 0 {
			proof.From = prior
		}
		proof.AsOf = common.GetTimestamp()
		proof.Until = proof.AsOf + 1
		proof.historicalWalletBefore = historicalBefore
		bill.historicalProofAt = proof.AsOf
		coveredFrom = max(proof.From, retention.ClearedBefore)
		if err := readPersonalWalletStatement(main, logs, proof, &statement); err != nil {
			if !errors.Is(err, ErrBillingReadLimit) {
				return err
			}
			if proof.historicalWalletBefore > 0 {
				return err
			}
			coveredFrom = max(walletFilter.From, retention.ClearedBefore)
			statement = BillingStatement{}
		} else {
			current = &user.Quota
		}
		if common.UsingLogDatabase(common.DatabaseTypeClickHouse) {
			if ttl := int64(clickHouseLogTTLDays()); ttl > 0 && ttl <= proof.AsOf/86400 {
				coveredFrom = max(coveredFrom, proof.AsOf-ttl*86400+1)
			}
		}
		if coverageSince > 0 && filter.From >= coverageSince {
			coveredFrom = max(proof.From, coverageSince)
		}
	} else if coverageSince > 0 && coverageSince <= filter.AsOf {
		coveredFrom = max(filter.From, coverageSince)
		walletFilter.AsOf = common.GetTimestamp()
		walletFilter.Until = walletFilter.AsOf + 1
		current = &user.Quota
		if err := readPersonalWalletStatement(main, logs, walletFilter, &statement); err != nil {
			return err
		}
	}
	if current == nil {
		if err := readPersonalWalletStatement(main, logs, walletFilter, &statement); err != nil {
			return err
		}
	}
	for _, at := range statement.customerBillUnloggedSettlements {
		if at >= filter.From && at < filter.Until {
			bill.ExpenseCoverageLimited = true
			break
		}
	}
	if current != nil && historicalBefore > 0 &&
		slices.ContainsFunc(statement.Items, func(row BillingStatementRow) bool { return row.historicalWalletDebit != nil }) {
		var err error
		bill.historicalInputs, err = customerBillWalletInputs(statement.Items, coveredFrom, current, user.CreatedAt, historicalBefore, filter.Until)
		if err != nil {
			return err
		}
		if cached != nil && cached.Version != "" && cached.Inputs == bill.historicalInputs {
			var snapshot customerBillWalletSnapshot
			if err := common.Unmarshal(cached.Wallet, &snapshot); err != nil {
				return err
			}
			if err := common.Unmarshal(cached.Evidence, &bill.historicalProofs); err != nil {
				return err
			}
			bill.Opening, bill.Closing = snapshot.Opening, snapshot.Closing
			bill.Inflow, bill.Outflow, bill.Wallet = snapshot.Inflow, snapshot.Outflow, snapshot.Rows
			bill.HistoricalEvidenceVersion = cached.Version
			return nil
		}
	}
	return bill.projectWallet(main, filter, statement.Items, coveredFrom, current, user.CreatedAt, coverageSince, usd)
}
