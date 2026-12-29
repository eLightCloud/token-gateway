package model

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"

	"github.com/QuantumNous/new-api/common"
	"github.com/klauspost/compress/zstd"
)

// Daily wallet_payload owns the accounts, their recorded wallet evidence and
// the row totals. payload owns the cells in that same order and discount
// evidence. The two columns are published by a single conditional UPDATE.
// Historical month rows retain their original wallet carry format.
type organizationInvoiceOverview struct {
	OrganizationInvoice
	Owner    int                                       `json:"owner"`
	Names    map[int]string                            `json:"names"`
	Wallets  map[int]organizationInvoiceSnapshotWallet `json:"wallets"`
	Discount *BillingDiscountCoverage                  `json:"discount"`
	Deltas   map[string]int64                          `json:"deltas,omitempty"`
}

type organizationInvoiceDetails struct {
	Owner     int                           `json:"owner"`
	Start     int64                         `json:"start"`
	Revision  int                           `json:"revision"`
	Cells     [][]int64                     `json:"cells"`
	Discounts *OrganizationInvoiceDiscounts `json:"discounts"`
}

// EncodeAll and DecodeAll support concurrent calls. Limit each frame to a
// single bounded decoder, including when a damaged snapshot declares its size.
const invoiceFrameLimit = 128 << 20

var invoiceEncoder = sync.OnceValues(func() (*zstd.Encoder, error) {
	return zstd.NewWriter(nil, zstd.WithEncoderConcurrency(1), zstd.WithEncoderCRC(true))
})
var invoiceDecoder = sync.OnceValues(func() (*zstd.Decoder, error) {
	return zstd.NewReader(nil, zstd.WithDecoderConcurrency(1), zstd.WithDecoderMaxMemory(invoiceFrameLimit))
})

func encodeInvoiceFrame(data any) ([]byte, error) {
	raw, err := common.Marshal(data)
	if err != nil {
		return nil, err
	}
	if len(raw) > invoiceFrameLimit {
		return nil, errors.New("invoice snapshot exceeds frame limit")
	}
	enc, err := invoiceEncoder()
	if err != nil {
		return nil, err
	}
	return enc.EncodeAll(raw, nil), nil
}

func decodeInvoiceFrame(frame []byte, target any) error {
	dec, err := invoiceDecoder()
	if err != nil {
		return err
	}
	raw, err := dec.DecodeAll(frame, nil)
	if err != nil {
		return err
	}
	return common.Unmarshal(raw, target)
}

func splitOrganizationInvoiceDay(summary OrganizationInvoicePeriodSummary, invoice *OrganizationInvoice) ([]byte, []byte, error) {
	if invoice.OverviewOnly {
		return nil, nil, errors.New("cannot publish an invoice without details")
	}
	header := organizationInvoiceOverview{
		OrganizationInvoice: *invoice,
		Owner:               summary.OrganizationId,
		Names:               make(map[int]string, len(invoice.Accounts)),
		Wallets:             make(map[int]organizationInvoiceSnapshotWallet, len(invoice.Accounts)),
	}
	if header.Revision == 0 {
		header.Revision = summary.Revision
	}
	details := organizationInvoiceDetails{Owner: summary.OrganizationId, Start: invoice.Period.StartTimestamp, Revision: header.Revision, Discounts: invoice.Discounts}
	if d := invoice.Discounts; d != nil {
		header.Discounts = &OrganizationInvoiceDiscounts{Status: d.Status, RawRows: d.RawRows, Reason: d.Reason}
		header.Discount = &BillingDiscountCoverage{Eligible: d.RawRows}
		header.Deltas = make(map[string]int64)
		for _, r := range d.Rows {
			for _, field := range []struct {
				target *int64
				value  int64
			}{
				{&header.Discount.Base, r.Base}, {&header.Discount.Charged, r.Charged}, {&header.Discount.Verified, r.Records},
			} {
				if err := addOrganizationInvoiceQuota(field.target, field.value); err != nil {
					return nil, nil, err
				}
			}
			if r.Base == r.Charged {
				continue
			}
			// Same grouping key as the review file. Source is a fixed enum;
			// the unbounded model name is the final component.
			key := fmt.Sprintf("%d/%d/%s/%s", r.UserID, r.Ratio, r.Source, r.Model)
			header.Deltas[key] += r.Base - r.Charged
		}
	}
	for _, a := range invoice.Accounts {
		if _, exists := header.Names[a.UserId]; exists || a.UserId <= 0 {
			return nil, nil, errors.New("invalid invoice account")
		}
		header.Names[a.UserId] = a.exportName
		f := a.Financials
		if f.Flow != nil && f.walletBalances != nil {
			header.Wallets[a.UserId] = organizationInvoiceSnapshotWallet{Flow: *f.Flow, Balances: *f.walletBalances}
		}
	}
	header.CategoryRows = slices.Clone(invoice.CategoryRows)
	header.ModelRows = slices.Clone(invoice.ModelRows)
	details.Cells = make([][]int64, len(header.CategoryRows)+len(header.ModelRows))
	for i := range details.Cells {
		var amounts []OrganizationInvoiceAccountAmount
		if i < len(header.CategoryRows) {
			amounts = header.CategoryRows[i].AccountAmounts
			header.CategoryRows[i].AccountAmounts = nil
		} else {
			row := &header.ModelRows[i-len(header.CategoryRows)]
			amounts = row.AccountAmounts
			row.AccountAmounts = nil
		}
		if len(amounts) != len(invoice.Accounts) {
			return nil, nil, errors.New("incomplete invoice cells")
		}
		quotas := make([]int64, len(amounts))
		for j, a := range amounts {
			if a.UserId != invoice.Accounts[j].UserId || a.GrossQuota < 0 {
				return nil, nil, errors.New("invalid invoice cell")
			}
			quotas[j] = a.GrossQuota
		}
		details.Cells[i] = quotas
	}
	wallet, err := encodeInvoiceFrame(header)
	if err != nil {
		return nil, nil, err
	}
	payload, err := encodeInvoiceFrame(details)
	return wallet, payload, err
}

func decodeOrganizationInvoiceDay(row OrganizationInvoicePeriodSummary, overviewOnly bool) (*OrganizationInvoice, error) {
	var header organizationInvoiceOverview
	if err := decodeInvoiceFrame(row.WalletPayload, &header); err != nil {
		return nil, fmt.Errorf("decode invoice overview: %w", err)
	}
	inv := &header.OrganizationInvoice
	if header.Owner != row.OrganizationId || inv.Period.StartTimestamp != row.PeriodStart || inv.Period.EndTimestamp != row.PeriodEnd ||
		inv.GenerationStatus != OrganizationInvoiceGenerationStatusReady || inv.Revision <= 0 || inv.Revision > row.Revision ||
		(row.Status == OrganizationInvoiceSummaryStatusReady && inv.Revision != row.Revision) || inv.Accounts == nil || inv.CategoryRows == nil || inv.ModelRows == nil {
		return nil, errors.New("invalid invoice overview")
	}
	inv.publicationReference = organizationInvoicePublicationReference{ID: row.Id, OrganizationID: row.OrganizationId, Revision: inv.Revision, WalletDependencyPending: row.WalletDependencyPending}
	for i := range inv.Accounts {
		a := &inv.Accounts[i]
		a.exportName = header.Names[a.UserId]
		if wallet, ok := header.Wallets[a.UserId]; ok {
			a.Financials.Flow = &wallet.Flow
			a.Financials.walletBalances = &wallet.Balances
		}
	}
	if overviewOnly {
		inv.OverviewOnly = true
		inv.OverviewDiscount = header.Discount
		inv.discountDeltas = header.Deltas
		return inv, nil
	}
	var details organizationInvoiceDetails
	if err := decodeInvoiceFrame(row.Payload, &details); err != nil {
		return nil, fmt.Errorf("decode invoice details: %w", err)
	}
	if details.Owner != header.Owner || details.Start != row.PeriodStart || details.Revision != inv.Revision || len(details.Cells) != len(inv.CategoryRows)+len(inv.ModelRows) {
		return nil, errors.New("invoice details do not match the overview")
	}
	inv.Discounts = details.Discounts
	for i, quotas := range details.Cells {
		if len(quotas) != len(inv.Accounts) {
			return nil, errors.New("incomplete invoice cells")
		}
		amounts := make([]OrganizationInvoiceAccountAmount, len(quotas))
		for j, q := range quotas {
			amounts[j] = OrganizationInvoiceAccountAmount{UserId: inv.Accounts[j].UserId, GrossQuota: q}
		}
		if i < len(inv.CategoryRows) {
			inv.CategoryRows[i].AccountAmounts = amounts
		} else {
			inv.ModelRows[i-len(inv.CategoryRows)].AccountAmounts = amounts
		}
	}
	return inv, nil
}

// MigrateOrganizationInvoiceDays converts existing publications without
// contacting billing sources, changing revisions or touching build timestamps.
// A concurrent replacement always wins. Each row is its own transaction.
func MigrateOrganizationInvoiceDays(ctx context.Context) (int, error) {
	var after int64
	converted := 0
	for {
		var rows []OrganizationInvoicePeriodSummary
		err := DB.WithContext(ctx).Select("id,organization_id,period_start,period_end,status,revision,wallet_build_version,payload").
			Where("id > ? AND calculation_version = ? AND period_end = period_start + ? AND wallet_build_version < ? AND payload IS NOT NULL", after, OrganizationInvoiceSummaryCalculationVersion, billingDaySeconds-1, OrganizationInvoiceWalletBuildVersion).
			Where("status IN ?", []OrganizationInvoiceSummaryStatus{OrganizationInvoiceSummaryStatusReady, OrganizationInvoiceSummaryStatusBuilding, OrganizationInvoiceSummaryStatusFailed}).
			Order("id").Limit(8).Find(&rows).Error
		if err != nil || len(rows) == 0 {
			return converted, err
		}
		for _, row := range rows {
			after = row.Id
			status := row.Status
			row.Status = OrganizationInvoiceSummaryStatusReady
			inv, err := DecodeOrganizationInvoiceSummary(row)
			if err != nil {
				return converted, fmt.Errorf("migrate invoice %d: %w", row.Id, err)
			}
			row.Status = status
			row.WalletPayload, row.Payload, err = splitOrganizationInvoiceDay(row, inv)
			if err != nil {
				return converted, fmt.Errorf("split invoice %d: %w", row.Id, err)
			}
			if _, err = decodeOrganizationInvoiceDay(row, false); err != nil {
				return converted, fmt.Errorf("verify invoice %d: %w", row.Id, err)
			}
			result := DB.WithContext(ctx).Model(&OrganizationInvoicePeriodSummary{}).
				Where("id = ? AND revision = ? AND status = ? AND wallet_build_version = ? AND payload IS NOT NULL", row.Id, row.Revision, status, row.WalletBuildVersion).
				UpdateColumns(map[string]any{"wallet_payload": row.WalletPayload, "payload": row.Payload, "wallet_build_version": OrganizationInvoiceWalletBuildVersion})
			if result.Error != nil {
				return converted, result.Error
			}
			converted += int(result.RowsAffected)
		}
	}
}
