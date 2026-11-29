package model

import (
	"cmp"
	"crypto/sha256"
	"fmt"
	"slices"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/shopspring/decimal"
)

// The signed bill version identifies its official CSV. The filtered export
// additionally depends on the payment sources used by the request projection.
func (b *CustomerBill) TransactionsVersion() (string, error) {
	sources := make([]string, len(b.Expenses))
	for i, expense := range b.Expenses {
		sources[i] = expense.fundingSource
	}
	payload, err := common.Marshal(struct {
		Bill    string
		Sources []string
	}{b.Version, sources})
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("customer-transactions-%s-%x", common.BillingReportFormat, sha256.Sum256(payload)), nil
}

const (
	CustomerBillWalletVerified       = "wallet_verified"
	CustomerBillWalletReview         = "wallet_review"
	CustomerBillWalletBalancePending = "balance_pending"
	CustomerBillSubscription         = "subscription"
)

func (t CustomerBillTransaction) ReconciliationStatus() string {
	switch {
	case t.Expense != nil && t.Expense.fundingSource == "subscription":
		return CustomerBillSubscription
	case t.Expense != nil && t.Wallet == nil && len(t.Movements) == 0:
		return CustomerBillWalletReview
	case len(t.Movements) > 0:
		if t.WalletBalance() == "" {
			return CustomerBillWalletBalancePending
		}
		return CustomerBillWalletVerified
	case t.Wallet != nil && t.Wallet.Balance == "":
		return CustomerBillWalletBalancePending
	case t.Expense != nil && t.Wallet != nil:
		return CustomerBillWalletVerified
	default:
		return ""
	}
}

func (t CustomerBillTransaction) WalletBalance() string {
	last := len(t.Movements) - 1
	if last < 0 || (last > 0 && t.Movements[last-1].At == t.Movements[last].At) {
		return ""
	}
	return t.Movements[last].Balance
}

type customerBillRequestGroup struct {
	positions []int
	movements []*CustomerBillRow
	expenses  []*CustomerBillRow
}

// Group only wallet operations backed by the same confirmed settlement or a
// complete failed-request reversal. Independent refunds keep their own rows.
func groupCustomerBillRequests(rows []CustomerBillTransaction) []CustomerBillTransaction {
	groups := make(map[string]*customerBillRequestGroup)
	for i, tx := range rows {
		row := tx.Primary()
		if row.Request == "" || row.Refund != "" {
			continue
		}
		if tx.Expense != nil && tx.Expense.Kind != "settle" ||
			tx.Wallet != nil && tx.Wallet.Kind != "usage" && tx.Wallet.Kind != "wallet_reserve" && tx.Wallet.Kind != "movement_return" {
			continue
		}
		group := groups[row.Request]
		if group == nil {
			group = &customerBillRequestGroup{}
			groups[row.Request] = group
		}
		group.positions = append(group.positions, i)
		if tx.Wallet != nil {
			group.movements = append(group.movements, tx.Wallet)
		}
		if tx.Expense != nil {
			group.expenses = append(group.expenses, tx.Expense)
		}
	}
	for request, group := range groups {
		if len(group.positions) < 2 {
			continue
		}
		tx, ok := group.reconcile(request)
		if !ok {
			continue
		}
		rows[group.positions[0]] = tx
		for _, i := range group.positions[1:] {
			rows[i] = CustomerBillTransaction{}
		}
	}
	return slices.DeleteFunc(rows, func(tx CustomerBillTransaction) bool { return tx.Primary() == nil })
}

func (g *customerBillRequestGroup) reconcile(request string) (CustomerBillTransaction, bool) {
	var tx CustomerBillTransaction
	if len(g.movements) == 0 || len(g.expenses) > 1 {
		return tx, false
	}
	if len(g.expenses) == 1 {
		tx.Expense = g.expenses[0]
		if tx.Expense.Reference == "" || tx.Expense.fundingSource == "subscription" {
			return tx, false
		}
	}
	operations := make(map[string]bool, len(g.movements))
	net := decimal.Zero
	var reserved, settled, released bool
	for _, movement := range g.movements {
		ref := movement.Reference
		if ref == "" || operations[ref] || movement.Request != request {
			return tx, false
		}
		operations[ref] = true
		amount, err := decimal.NewFromString(movement.Amount)
		if err != nil {
			return tx, false
		}
		switch {
		case tx.Expense != nil &&
			customerBillOperation(*tx.Expense).reference == customerBillOperation(CustomerBillRow{
				Kind: "settle", Request: request, Reference: ref,
			}).reference &&
			(movement.Kind == "usage" && amount.IsNegative() || movement.Kind == "movement_return" && amount.IsPositive()):
			if settled || movement.At != tx.Expense.At {
				return tx, false
			}
			settled = true
		case movement.Kind == "wallet_reserve" && amount.IsNegative() &&
			(ref == "preconsume:"+request || ref == PersonalOperationID(request, "preconsume") ||
				strings.HasPrefix(ref, "wallet-reserve:"+request+":")):
			reserved = true
		case tx.Expense == nil && movement.Kind == "movement_return" && amount.IsPositive() &&
			(ref == "refund:"+request || ref == PersonalOperationID(request, "refund") ||
				ref == PersonalOperationID(request, "refund:"+request)):
			if released {
				return tx, false
			}
			released = true
		default:
			return tx, false
		}
		net = net.Add(amount)
	}
	if tx.Expense != nil {
		expense, err := decimal.NewFromString(tx.Expense.Amount)
		if err != nil || !net.Neg().Equal(expense) || (!settled && tx.Expense.fundingSource != "wallet") {
			return tx, false
		}
	} else {
		if !reserved || !released || !net.IsZero() {
			return tx, false
		}
		tx.Outcome = "failed"
	}
	slices.SortStableFunc(g.movements, func(a, b *CustomerBillRow) int {
		if order := cmp.Compare(a.At, b.At); order != 0 {
			return order
		}
		if a.Kind == "wallet_reserve" && b.Kind != "wallet_reserve" {
			return -1
		}
		if b.Kind == "wallet_reserve" && a.Kind != "wallet_reserve" {
			return 1
		}
		return 0
	})
	tx.Movements = g.movements
	tx.WalletAmount = net.String()
	return tx, true
}
