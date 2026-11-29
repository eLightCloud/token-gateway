package model

import (
	"cmp"
	"slices"
)

// CustomerBillTransaction presents the two amounts from their original facts.
type CustomerBillTransaction struct {
	Wallet       *CustomerBillRow            `json:"wallet,omitempty"`
	Expense      *CustomerBillRow            `json:"expense,omitempty"`
	Movements    []*CustomerBillRow          `json:"wallet_movements,omitempty"`
	WalletAmount string                      `json:"wallet_amount,omitempty"`
	Outcome      string                      `json:"outcome,omitempty"`
	Status       string                      `json:"reconciliation_status,omitempty"`
	Pricing      *CustomerBillPricingDisplay `json:"pricing,omitempty"`
}

func (t CustomerBillTransaction) Primary() *CustomerBillRow {
	if t.Expense != nil {
		return t.Expense
	}
	if len(t.Movements) > 0 {
		return t.Movements[0]
	}
	return t.Wallet
}

func (t CustomerBillTransaction) At() int64 {
	if len(t.Movements) > 0 {
		return t.Movements[0].At
	}
	return t.Primary().At
}

type CustomerBillTransactionFilter struct {
	Kind, Reference string
}

func (f CustomerBillTransactionFilter) matches(t CustomerBillTransaction) bool {
	if (f.Kind == "wallet" && t.Wallet == nil && len(t.Movements) == 0) || (f.Kind == "expenses" && t.Expense == nil) {
		return false
	}
	if f.Reference == "" {
		return true
	}
	for _, row := range append([]*CustomerBillRow{t.Wallet, t.Expense}, t.Movements...) {
		if row == nil {
			continue
		}
		if row.Request == f.Reference || row.Reference == f.Reference || row.Refund == f.Reference {
			return true
		}
		if row.Request != "" && (row.Kind == "usage" || row.Kind == "settle") {
			relayOperation := "settle:" + row.Request
			if (row.Reference == relayOperation && f.Reference == PersonalOperationID(row.Request, relayOperation)) ||
				(f.Reference == relayOperation && row.Reference == PersonalOperationID(row.Request, relayOperation)) {
				return true
			}
		}
	}
	return false
}

type customerBillTransactionOperation struct {
	reference string
	refund    bool
}

func customerBillOperation(row CustomerBillRow) customerBillTransactionOperation {
	ref := row.Reference
	switch row.Kind {
	case "usage", "settle":
		if row.Request != "" && ref == "settle:"+row.Request {
			ref = PersonalOperationID(row.Request, ref)
		}
		return customerBillTransactionOperation{reference: ref}
	case "movement_return", "refund":
		if row.Kind == "refund" && ref == "" && row.Request != "" && row.Refund != "" {
			ref = PersonalOperationID(row.Request, platformWalletRefundLogPrefix+row.Refund)
		}
		return customerBillTransactionOperation{reference: ref, refund: true}
	default:
		return customerBillTransactionOperation{}
	}
}

// Transactions takes an unpaginated bill. Each wallet movement and each
// settlement appears exactly once, even if no safe one-to-one match exists.
func (b *CustomerBill) Transactions(filter CustomerBillTransactionFilter) []CustomerBillTransaction {
	wallets := make(map[customerBillTransactionOperation]int, len(b.Wallet))
	rows := make([]CustomerBillTransaction, len(b.Wallet), len(b.Wallet)+len(b.Expenses))
	for i := range b.Wallet {
		row := &b.Wallet[i]
		key := customerBillOperation(*row)
		if row.Kind == "refund" && row.Reference == "" && key.reference != "" {
			// The approval has its own operation even when the expense is on
			// another row. Retain the original projection for formal CSV.
			projected := *row
			projected.Reference = key.reference
			row = &projected
		}
		rows[i].Wallet = row
		if key.reference == "" {
			continue
		}
		if _, found := wallets[key]; found {
			wallets[key] = -1
		} else {
			wallets[key] = i
		}
	}
	expenseCounts := make(map[customerBillTransactionOperation]int, len(b.Expenses))
	for _, row := range b.Expenses {
		expenseCounts[customerBillOperation(row)]++
	}
	for i := range b.Expenses {
		expense := &b.Expenses[i]
		key := customerBillOperation(*expense)
		if walletIndex, found := wallets[key]; key.reference != "" && found && walletIndex >= 0 && expenseCounts[key] == 1 && expense.fundingSource != "subscription" {
			wallet := rows[walletIndex].Wallet
			// Precharges, residual settlements and independent refunds each
			// retain their own cash movement and time. A matched operation
			// must represent the same amount in the two opposite conventions.
			sameAmount := wallet.Amount == "-"+expense.Amount
			if key.refund {
				sameAmount = expense.Amount == "-"+wallet.Amount
			}
			if wallet.At == expense.At && sameAmount &&
				(wallet.Request == "" || expense.Request == "" || wallet.Request == expense.Request) &&
				(wallet.Refund == "" || expense.Refund == "" || wallet.Refund == expense.Refund) {
				rows[walletIndex].Expense = expense
				continue
			}
		}
		rows = append(rows, CustomerBillTransaction{Expense: expense})
	}
	rows = groupCustomerBillRequests(rows)
	rows = slices.DeleteFunc(rows, func(row CustomerBillTransaction) bool {
		return !filter.matches(row)
	})
	for i := range rows {
		rows[i].Status = rows[i].ReconciliationStatus()
		if rows[i].Expense != nil {
			rows[i].Pricing = rows[i].Expense.pricing
		}
	}
	slices.SortStableFunc(rows, func(a, b CustomerBillTransaction) int {
		return cmp.Compare(a.At(), b.At())
	})
	return rows
}

func CustomerBillTransactionPage(rows []CustomerBillTransaction, page int) ([]CustomerBillTransaction, bool) {
	if page < 1 || page-1 > len(rows)/BillingStatementPageSize {
		return rows[len(rows):], false
	}
	start := (page - 1) * BillingStatementPageSize
	end := min(start+BillingStatementPageSize, len(rows))
	return rows[start:end], end < len(rows)
}
