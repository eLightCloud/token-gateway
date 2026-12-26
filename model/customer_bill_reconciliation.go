package model

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const customerBillReconciliationBudget = time.Second
const customerBillReconciliationReadLimited = -1
const customerBillReconciliationNeedsEvidence = -2
const customerBillReconciliationReviewCooldown = 30 * time.Minute

var errCustomerBillReconciliationChanged = errors.New("customer bill reconciliation changed during calculation")

// CustomerBillReconciliation is the latest reconciliation and queued work for a
// single completed customer month. This table is only used by bill readers.
type CustomerBillReconciliation struct {
	CustomerID int   `gorm:"primaryKey;autoIncrement:false"`
	MonthStart int64 `gorm:"primaryKey;autoIncrement:false"`
	Revision   int64
	RetryAt    int64 `gorm:"index"`
	ObservedAt int64
	Version    string `gorm:"size:64"`
	Evidence   []byte
	Inputs     string `gorm:"size:64"`
	Wallet     []byte
}

type customerBillWalletSnapshot struct {
	Opening string            `json:"opening"`
	Closing string            `json:"closing"`
	Inflow  string            `json:"inflow"`
	Outflow string            `json:"outflow"`
	Rows    []CustomerBillRow `json:"rows"`
}

type customerBillHistoricalDebit struct {
	LogID     int64  `json:"log_id"`
	At        int64  `json:"at"`
	Request   string `json:"request_id"`
	Operation string `json:"operation_id"`
	Delta     int64  `json:"wallet_delta"`
}

type customerBillBalanceSource struct {
	Source string `json:"source"`
	At     int64  `json:"at,omitempty"`
	Quota  int64  `json:"quota"`
}

type customerBillDebitProof struct {
	Debits []customerBillHistoricalDebit `json:"debits"`
	Start  customerBillBalanceSource     `json:"start"`
	End    customerBillBalanceSource     `json:"end"`
}

// Each installation configures the first instant of complete receipt
// coverage. The unset value disables historical inference until verified.
func customerWalletReceiptCutoff() int64 {
	common.OptionMapRWMutex.RLock()
	defer common.OptionMapRWMutex.RUnlock()
	value, _ := strconv.ParseInt(common.OptionMap[operation_setting.CustomerWalletReceiptCutoffOptionKey], 10, 64)
	return max(value, 0)
}

func CustomerBillReconciliationWorkDue() bool {
	if DB == nil || !common.LogConsumeEnabled || customerWalletReceiptCutoff() <= 0 {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), customerBillReconciliationBudget)
	defer cancel()
	var state CustomerBillReconciliation
	result := DB.WithContext(ctx).Select("customer_id").
		Where("retry_at > 0 AND retry_at <= ?", common.GetTimestamp()).Limit(1).Find(&state)
	return result.Error == nil && state.CustomerID != 0
}

func customerBillReconciliationCutoff(f BillingStatementFilter) int64 {
	cutoff := customerWalletReceiptCutoff()
	if cutoff <= f.From || !customerBillReconciliationPeriod(f) {
		return 0
	}
	return cutoff
}

func customerBillReconciliationPeriod(f BillingStatementFilter) bool {
	start := time.Unix(f.From, 0).In(organizationInvoiceLocation)
	periodEnd := start.AddDate(0, 1, 0).Unix()
	return f.From == customerBillHistoricalWalletBefore(f.From) && f.Until <= min(periodEnd, f.AsOf+1) &&
		(f.Until == periodEnd || f.From >= customerBillHistoricalWalletBefore(f.AsOf))
}

func readReconciledCustomerBill(ctx context.Context, f BillingStatementFilter, detail bool) (*CustomerBill, error) {
	cutoff := customerBillReconciliationCutoff(f)
	if cutoff == 0 || !common.LogConsumeEnabled {
		bill, err := readCustomerBillProjection(ctx, f, detail, 0, nil)
		if err == nil && (bill.Opening == "" || bill.Closing == "") {
			bill.WalletReceiptCutoffMissing = common.LogConsumeEnabled && customerWalletReceiptCutoff() == 0 &&
				customerBillReconciliationPeriod(f) && f.Until <= customerBillHistoricalWalletBefore(f.AsOf)
		}
		return bill, err
	}
	var state CustomerBillReconciliation
	if err := DB.WithContext(ctx).Where("customer_id = ? AND month_start = ?", f.Customer, f.From).Limit(1).Find(&state).Error; err != nil {
		return nil, err
	}
	if state.RetryAt > 0 {
		return readCustomerBillWithoutReconciliation(ctx, f, detail, true)
	}
	if state.RetryAt == customerBillReconciliationReadLimited ||
		(state.RetryAt == customerBillReconciliationNeedsEvidence && common.GetTimestamp() < state.ObservedAt+int64(customerBillReconciliationReviewCooldown/time.Second)) {
		return readCustomerBillWithoutReconciliation(ctx, f, detail, false)
	}

	run := ctx
	if state.Version == "" {
		var cancel context.CancelFunc
		run, cancel = context.WithTimeout(ctx, customerBillReconciliationBudget)
		defer cancel()
	}
	bill, err := readCustomerBillProjection(run, f, detail, cutoff, &state)
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	limited := errors.Is(err, ErrBillingReadLimit)
	if limited || errors.Is(run.Err(), context.DeadlineExceeded) || errors.Is(err, context.DeadlineExceeded) {
		retryAt := common.GetTimestamp() + 30
		if limited {
			retryAt = customerBillReconciliationReadLimited
		}
		if err := saveCustomerBillReconciliation(ctx, state, f, nil, retryAt); err != nil && !errors.Is(err, errCustomerBillReconciliationChanged) {
			return nil, err
		}
		return readCustomerBillWithoutReconciliation(ctx, f, detail, !limited)
	}
	if err != nil {
		return nil, err
	}
	if bill.HistoricalEvidenceVersion == "" && (len(bill.historicalProofs) > 0 || state.CustomerID != 0) {
		if err := saveCustomerBillReconciliation(ctx, state, f, bill, 0); errors.Is(err, errCustomerBillReconciliationChanged) {
			return readCustomerBillProjection(ctx, f, detail, 0, nil)
		} else if err != nil {
			return nil, err
		}
	}
	return bill, nil
}

func readCustomerBillWithoutReconciliation(ctx context.Context, f BillingStatementFilter, detail, queued bool) (*CustomerBill, error) {
	run, cancel := context.WithTimeout(ctx, customerBillReconciliationBudget)
	defer cancel()
	bill, err := readCustomerBillProjection(run, f, detail, 0, nil)
	if err == nil {
		bill.UnderReview = bill.UnderReview || !queued
		bill.ReconciliationPending = queued && bill.UnderReview
		return bill, nil
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if IsBillingStatementForbidden(err) || errors.Is(err, ErrResellerInvalid) {
		return nil, err
	}
	if !queued && !errors.Is(run.Err(), context.DeadlineExceeded) && !errors.Is(err, context.DeadlineExceeded) && !errors.Is(err, ErrBillingReadLimit) {
		return nil, err
	}
	var user User
	if err := customerBillCustomers(DB.WithContext(ctx)).Select("id", "username", "display_name").First(&user, f.Customer).Error; err != nil {
		return nil, err
	}
	name := user.DisplayName
	if name == "" {
		name = user.Username
	}
	return &CustomerBill{
		Customer: f.Customer, Name: name, From: f.From, Until: f.Until, AsOf: f.AsOf, Currency: "USD",
		UnderReview: true, ReconciliationPending: queued, Wallet: []CustomerBillRow{}, Expenses: []CustomerBillRow{},
	}, nil
}

func saveCustomerBillReconciliation(ctx context.Context, old CustomerBillReconciliation, f BillingStatementFilter, bill *CustomerBill, retryAt int64) error {
	next := CustomerBillReconciliation{CustomerID: f.Customer, MonthStart: f.From, Revision: old.Revision + 1, RetryAt: retryAt}
	if retryAt == customerBillReconciliationNeedsEvidence {
		next.ObservedAt = common.GetTimestamp()
	} else if retryAt != 0 || (bill != nil && !bill.UnderReview && bill.HistoricalEvidenceVersion != "" && bill.HistoricalEvidenceVersion == old.Version) {
		next.Version, next.Evidence, next.Inputs, next.Wallet = old.Version, old.Evidence, old.Inputs, old.Wallet
		next.ObservedAt = old.ObservedAt
	} else if bill != nil && len(bill.historicalProofs) > 0 && !bill.UnderReview {
		var err error
		next.Evidence, err = common.Marshal(bill.historicalProofs)
		if err != nil {
			return err
		}
		wallet := customerBillWalletSnapshot{
			Opening: bill.Opening, Closing: bill.Closing, Inflow: bill.Inflow, Outflow: bill.Outflow, Rows: bill.Wallet,
		}
		next.Wallet, err = common.Marshal(wallet)
		if err != nil {
			return err
		}
		next.Inputs = bill.historicalInputs
		next.Version = fmt.Sprintf("%x", sha256.Sum256(append([]byte(next.Inputs), next.Evidence...)))
		bill.HistoricalEvidenceVersion = next.Version
		next.ObservedAt = bill.historicalProofAt
	}
	if old.CustomerID != 0 && old.Version == next.Version && old.RetryAt == next.RetryAt && old.ObservedAt == next.ObservedAt {
		return nil
	}
	query := DB.WithContext(ctx)
	var result *gorm.DB
	if old.CustomerID == 0 {
		result = query.Clauses(clause.OnConflict{DoNothing: true}).Create(&next)
	} else {
		result = query.Model(&CustomerBillReconciliation{}).
			Where("customer_id = ? AND month_start = ? AND revision = ?", old.CustomerID, old.MonthStart, old.Revision).
			Updates(map[string]any{"revision": next.Revision, "version": next.Version, "retry_at": next.RetryAt,
				"observed_at": next.ObservedAt, "evidence": next.Evidence, "inputs": next.Inputs, "wallet": next.Wallet})
	}
	if result.Error != nil || result.RowsAffected > 0 {
		return result.Error
	}
	var winner CustomerBillReconciliation
	if err := query.Where("customer_id = ? AND month_start = ?", f.Customer, f.From).First(&winner).Error; err != nil {
		return err
	}
	if winner.Version != next.Version || winner.RetryAt != next.RetryAt {
		return errCustomerBillReconciliationChanged
	}
	// Completed proofs can be observed in different seconds. Keep the
	// winner's timestamp when the evidence and wallet projection agree.
	if next.RetryAt == 0 && next.Version != "" {
		if !bytes.Equal(winner.Wallet, next.Wallet) {
			return errCustomerBillReconciliationChanged
		}
	} else if winner.ObservedAt != next.ObservedAt {
		// Pending reviews use the observation time for their cooldown.
		return errCustomerBillReconciliationChanged
	}
	return nil
}

// RunCustomerBillReconciliation runs one due retry. System task leases serialize
// background execution and the period revision prevents stale overwrites.
func RunCustomerBillReconciliation(ctx context.Context) error {
	now := common.GetTimestamp()
	var state CustomerBillReconciliation
	if err := DB.WithContext(ctx).Where("retry_at > 0 AND retry_at <= ?", now).
		Order("retry_at, customer_id, month_start").Limit(1).Find(&state).Error; err != nil || state.CustomerID == 0 {
		return err
	}
	month := time.Unix(state.MonthStart, 0).In(organizationInvoiceLocation)
	f := BillingStatementFilter{View: BillingStatementPlatform, Customer: state.CustomerID,
		From: state.MonthStart, Until: min(month.AddDate(0, 1, 0).Unix(), now+1), AsOf: now}
	cutoff := customerBillReconciliationCutoff(f)
	if cutoff == 0 || !common.LogConsumeEnabled {
		return saveCustomerBillReconciliation(ctx, state, f, nil, 0)
	}
	run, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	bill, err := readCustomerBillProjection(run, f, false, cutoff, &state)
	if IsBillingStatementForbidden(err) {
		return saveCustomerBillReconciliation(ctx, state, f, nil, 0)
	}
	if errors.Is(err, ErrBillingReadLimit) {
		return saveCustomerBillReconciliation(ctx, state, f, nil, customerBillReconciliationReadLimited)
	}
	if err != nil {
		return errors.Join(err, saveCustomerBillReconciliation(ctx, state, f, nil, now+300))
	}
	if bill.UnderReview {
		return saveCustomerBillReconciliation(ctx, state, f, bill, customerBillReconciliationNeedsEvidence)
	}
	return saveCustomerBillReconciliation(ctx, state, f, bill, 0)
}

// Check the current source data before reusing a stored result. A late receipt
// changes the verified rows even when the wallet's total stays the same.
func customerBillWalletInputs(rows []BillingStatementRow, coveredFrom int64, balance *int64, createdAt, cutoff, until int64) (string, error) {
	header, err := common.Marshal(struct {
		Version   int
		Covered   int64
		CreatedAt int64
		Cutoff    int64
		Until     int64
		Balance   *int64
		QuotaUnit float64
	}{3, coveredFrom, createdAt, cutoff, until, balance, common.QuotaPerUnit})
	if err != nil {
		return "", err
	}
	keys := make([]string, 0, len(rows))
	for _, row := range rows {
		var adjustment *CustomerBillAdjustment
		var reference string
		if a := row.walletAdjustment; a != nil {
			adjustment = &CustomerBillAdjustment{
				Operator: strconv.Itoa(a.operator), Mode: a.mode,
				Before: strconv.FormatInt(a.before, 10), After: strconv.FormatInt(a.after, 10),
			}
			reference = a.key
		}
		data, err := common.Marshal(struct {
			BillingStatementRow
			Debit        *customerBillHistoricalDebit
			Adjustment   *CustomerBillAdjustment
			Reference    string
			BalanceAfter *int64
		}{row, row.historicalWalletDebit, adjustment, reference, row.walletBalanceAfter})
		if err != nil {
			return "", err
		}
		digest := sha256.Sum256(data)
		keys = append(keys, string(digest[:]))
	}
	slices.Sort(keys)
	hash := sha256.New()
	hash.Write(header)
	for _, key := range keys {
		hash.Write([]byte(key))
	}
	return fmt.Sprintf("%x", hash.Sum(nil)), nil
}
