package model

import (
	"errors"
	"math"
	"slices"
	"sort"
	"strconv"

	"github.com/QuantumNous/new-api/common"
	"gorm.io/gorm"
)

type customerBillAdjustment struct {
	before, after int64
	mode          string
	operator      int
	key           string
}

func (a *customerBillAdjustment) valid(delta *int64) bool {
	return a != nil && delta != nil &&
		common.ValidateWalletQuota(a.before) == nil && common.ValidateWalletQuota(a.after) == nil &&
		a.after-a.before == *delta
}

type CustomerBillAdjustment struct {
	Operator string `json:"operator,omitempty"`
	Mode     string `json:"mode,omitempty"`
	Before   string `json:"before,omitempty"`
	After    string `json:"after,omitempty"`
}

type customerBillWalletSecond struct {
	at              int64
	first           int
	count           int
	delta           int64
	complete        bool
	adjustment      *customerBillAdjustment
	hasAdjustment   bool
	historical      bool
	historicalProof *customerBillDebitProof
}

type customerBillWalletBalance struct {
	quota int64
	known bool
}

// A committed adjustment establishes both sides of its own transaction.
// Other balances are derived only within a continuous span of recorded
// movement, with independent readings checked whenever both are available.
func customerBillWalletBalances(seconds []customerBillWalletSecond, left, current *int64) []customerBillWalletBalance {
	balances := make([]customerBillWalletBalance, len(seconds)+1)
	first := 0
	start := customerBillBalanceSource{Source: "account_creation"}
	for i, second := range seconds {
		if second.adjustment != nil {
			end := customerBillBalanceSource{Source: second.adjustment.key, At: second.at, Quota: second.adjustment.before}
			reconcileHistoricalWalletSpan(seconds[first:i], balances[first:i+1], left, &second.adjustment.before, start, end, true)
			left = &second.adjustment.after
			start = customerBillBalanceSource{Source: second.adjustment.key, At: second.at, Quota: second.adjustment.after}
		} else if !second.complete {
			reconcileHistoricalWalletSpan(seconds[first:i], balances[first:i+1], left, nil, start, customerBillBalanceSource{}, false)
			left = nil
		} else {
			continue
		}
		first = i + 1
	}
	// A present-day balance validates a known snapshot and its subsequent
	// ledger. It does not establish a historical balance by itself.
	if left != nil {
		end := customerBillBalanceSource{Source: "observed_wallet"}
		if current != nil {
			end.Quota = *current
		}
		reconcileHistoricalWalletSpan(seconds[first:], balances[first:], left, current, start, end, false)
	}
	return balances
}

func reconcileCustomerBillWalletSpan(seconds []customerBillWalletSecond, balances []customerBillWalletBalance, left, right *int64) {
	switch {
	case left != nil:
		balance := *left
		balances[0] = customerBillWalletBalance{balance, true}
		for i, second := range seconds {
			var err error
			balance, err = addOrganizationInvoiceSignedQuota(balance, second.delta)
			if err != nil || common.ValidateWalletQuota(balance) != nil {
				clear(balances)
				return
			}
			balances[i+1] = customerBillWalletBalance{balance, true}
		}
		if right != nil && balance != *right {
			clear(balances)
		}
	case right != nil:
		balance := *right
		balances[len(seconds)] = customerBillWalletBalance{balance, true}
		for i, second := range slices.Backward(seconds) {
			if second.delta == math.MinInt64 {
				clear(balances)
				return
			}
			var err error
			balance, err = addOrganizationInvoiceSignedQuota(balance, -second.delta)
			if err != nil || common.ValidateWalletQuota(balance) != nil {
				clear(balances)
				return
			}
			balances[i] = customerBillWalletBalance{balance, true}
		}
	}
}

func (bill *CustomerBill) projectWallet(main *gorm.DB, filter BillingStatementFilter, rows []BillingStatementRow, coveredFrom int64, current *int64, createdAt, coverageSince int64, usd func(int64) string) error {
	slices.SortStableFunc(rows, func(a, b BillingStatementRow) int { return compareBillingStatementRow(b, a) })
	var seconds []customerBillWalletSecond
	for i, row := range rows {
		if row.Account == "subscription" || row.At < coveredFrom {
			continue
		}
		if len(seconds) == 0 || seconds[len(seconds)-1].at != row.At {
			seconds = append(seconds, customerBillWalletSecond{at: row.At, first: i, complete: true})
		}
		second := &seconds[len(seconds)-1]
		second.count++
		second.adjustment = nil
		second.hasAdjustment = second.hasAdjustment || row.walletAdjustment != nil
		quota := row.Quota
		if row.historicalWalletDebit != nil {
			quota = &row.historicalWalletDebit.Delta
			second.historical = true
		}
		if row.Account != "wallet" || quota == nil ||
			(row.walletAdjustment != nil && !row.walletAdjustment.valid(row.Quota)) ||
			(second.historical && second.hasAdjustment) {
			second.complete = false
			continue
		}
		sum, err := addOrganizationInvoiceSignedQuota(second.delta, *quota)
		if err != nil {
			second.complete = false
			continue
		}
		second.delta = sum
		if second.count == 1 {
			second.adjustment = row.walletAdjustment
			if row.walletBalanceAfter != nil && row.walletAdjustment == nil {
				after := *row.walletBalanceAfter
				anchor := &customerBillAdjustment{before: after - *quota, after: after, key: row.Operation}
				if anchor.valid(quota) {
					second.adjustment = anchor
				}
			}
		}
	}

	genesisKnown := createdAt >= filter.From && (len(rows) == 0 || rows[0].At >= createdAt)
	var initial *int64
	if genesisKnown && filter.From >= coveredFrom && current != nil {
		zero := int64(0)
		initial = &zero
	}
	balances := customerBillWalletBalances(seconds, initial, current)
	if coverageSince > 0 && coverageSince <= filter.From {
		reconcileWalletAfterCutover(seconds, balances, coverageSince, current)
	}
	open := sort.Search(len(seconds), func(i int) bool { return seconds[i].at >= filter.From })
	closeAt := sort.Search(len(seconds), func(i int) bool { return seconds[i].at >= filter.Until })
	var openingQuota int64
	if filter.From >= coveredFrom && balances[open].known {
		openingQuota = balances[open].quota
		bill.Opening = usd(openingQuota)
	} else if genesisKnown {
		// Immediately before the account existed its wallet was empty.
		bill.Opening = usd(0)
	}
	if filter.Until >= coveredFrom && balances[closeAt].known {
		bill.Closing = usd(balances[closeAt].quota)
	}
	bill.UnderReview = bill.Opening == "" || bill.Closing == "" ||
		(coveredFrom > filter.From && (!genesisKnown || createdAt < coveredFrom))
	for _, proof := range balances[open : closeAt+1] {
		bill.UnderReview = bill.UnderReview || !proof.known
	}
	afterByRow := make(map[int]string)
	confirmedHistorical := make(map[int64]*customerBillDebitProof)
	for i, second := range seconds[open:closeAt] {
		if second.historicalProof != nil {
			confirmedHistorical[second.at] = second.historicalProof
		}
		if snapshot := balances[open+i+1]; second.count == 1 && second.complete && snapshot.known {
			afterByRow[second.first] = usd(snapshot.quota)
		}
	}

	operatorIDs := make(map[int]bool)
	for _, row := range rows {
		if a := row.walletAdjustment; a != nil && a.operator > 0 && row.At >= filter.From && row.At < filter.Until && row.Quota != nil && *row.Quota != 0 {
			operatorIDs[a.operator] = true
		}
	}
	var ids []int
	for id := range operatorIDs {
		ids = append(ids, id)
	}
	operators := make(map[int]string, len(ids))
	for batch := range slices.Chunk(ids, 500) {
		var users []User
		if err := main.Unscoped().Select("id", "username", "display_name").Where("id IN ?", batch).Find(&users).Error; err != nil {
			return err
		}
		for _, user := range users {
			name := user.DisplayName
			if name == "" {
				name = user.Username
			}
			operators[user.Id] = name
		}
	}

	var inflow, outflow int64
	for i, row := range rows {
		if row.Account == "subscription" || row.At < filter.From || row.At >= filter.Until {
			continue
		}
		if proof := confirmedHistorical[row.At]; row.historicalWalletDebit != nil && proof != nil {
			row.Quota = &row.historicalWalletDebit.Delta
			row.Kind = "usage"
			proof.Debits = append(proof.Debits, *row.historicalWalletDebit)
			if len(bill.historicalProofs) == 0 || bill.historicalProofs[len(bill.historicalProofs)-1] != proof {
				bill.historicalProofs = append(bill.historicalProofs, proof)
			}
		}
		if row.Account != "wallet" || row.Quota == nil {
			bill.UnderReview = true
			continue
		}
		delta := *row.Quota
		if delta == 0 {
			continue
		}
		var err error
		if delta > 0 {
			inflow, err = addOrganizationInvoiceSignedQuota(inflow, delta)
		} else if delta == math.MinInt64 {
			return errors.New("invalid wallet movement")
		} else {
			outflow, err = addOrganizationInvoiceSignedQuota(outflow, -delta)
		}
		if err != nil {
			return err
		}
		item := CustomerBillRow{
			At: row.At, Kind: row.Kind, Request: row.Request, Reference: row.Operation,
			Refund: row.RefundNumber, Model: row.Model, Amount: usd(delta), Balance: afterByRow[i],
		}
		if row.walletBalanceAfter != nil {
			if after := *row.walletBalanceAfter; common.ValidateWalletQuota(after) == nil {
				item.Balance = usd(after)
			}
		}
		switch row.Kind {
		case "topup", "redemption", "checkin", "subscription_purchase":
			item.Reference, item.Request = row.Request, ""
		case "adjustment":
			item.Reference, item.Request = "", ""
			if a := row.walletAdjustment; a != nil {
				item.Key = a.key
				operator := operators[a.operator]
				if operator == "" && a.operator > 0 {
					operator = "#" + strconv.Itoa(a.operator)
				}
				item.Adjustment = &CustomerBillAdjustment{Operator: operator, Mode: a.mode}
				if a.valid(row.Quota) {
					item.Adjustment.Before, item.Adjustment.After = usd(a.before), usd(a.after)
					item.Balance = item.Adjustment.After
				} else {
					bill.UnderReview = true
				}
			}
		}
		bill.Wallet = append(bill.Wallet, item)
	}
	bill.Inflow, bill.Outflow = usd(inflow), usd(outflow)
	if bill.Opening != "" && bill.Closing != "" {
		bill.recordWalletBalanceGap(openingQuota, balances[closeAt].quota, inflow, outflow, usd)
	}
	return nil
}
