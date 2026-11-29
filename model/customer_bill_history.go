package model

import (
	"context"
	"time"

	"github.com/QuantumNous/new-api/common"
)

const customerBillHistoryPageSize = 6

type CustomerBillMonth struct {
	From                  int64  `json:"from"`
	Until                 int64  `json:"until"`
	Opening               string `json:"opening,omitempty"`
	Inflow                string `json:"inflow"`
	Outflow               string `json:"outflow"`
	Closing               string `json:"closing,omitempty"`
	Net                   string `json:"net"`
	UnderReview           bool   `json:"under_review"`
	ReconciliationPending bool   `json:"reconciliation_pending,omitempty"`
}

type CustomerBillHistory struct {
	Name  string              `json:"name"`
	Items []CustomerBillMonth `json:"items"`
	More  bool                `json:"more"`
}

// ReadCustomerBillHistory lists completed Beijing months using the same wallet
// reconciliation and confirmed consumption totals as the opened monthly bill.
func ReadCustomerBillHistory(ctx context.Context, customer, page int) (*CustomerBillHistory, error) {
	if customer <= 0 || page < 1 || page > 2000 {
		return nil, ErrResellerInvalid
	}
	var user User
	if err := customerBillCustomers(DB.WithContext(ctx)).Select("id", "username", "display_name", "created_at").First(&user, customer).Error; err != nil {
		return nil, err
	}
	history := &CustomerBillHistory{Name: user.DisplayName, Items: []CustomerBillMonth{}}
	if history.Name == "" {
		history.Name = user.Username
	}

	asOf := common.GetTimestamp()
	now := time.Unix(asOf, 0).In(organizationInvoiceLocation)
	first := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location())
	until := first.AddDate(0, -(page-1)*customerBillHistoryPageSize, 0)
	for range customerBillHistoryPageSize {
		from := until.AddDate(0, -1, 0)
		if until.Unix() <= user.CreatedAt || from.Unix() <= 0 {
			return history, nil
		}
		bill, err := readCustomerBill(ctx, BillingStatementFilter{
			View: BillingStatementPlatform, Customer: customer,
			From: from.Unix(), Until: until.Unix(), AsOf: asOf,
		}, false)
		if err != nil {
			return nil, err
		}
		history.Items = append(history.Items, CustomerBillMonth{
			From: bill.From, Until: bill.Until, Opening: bill.Opening, Closing: bill.Closing,
			Inflow: bill.Inflow, Outflow: bill.Outflow, Net: bill.Net, UnderReview: bill.UnderReview,
			ReconciliationPending: bill.ReconciliationPending,
		})
		until = from
	}
	history.More = until.Unix() > user.CreatedAt && until.AddDate(0, -1, 0).Unix() > 0
	return history, nil
}
