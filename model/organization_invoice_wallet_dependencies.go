package model

import (
	"context"
	"errors"
	"github.com/QuantumNous/new-api/common"
	"gorm.io/gorm"
)

func prioritizeOrganizationInvoiceBuild(summary OrganizationInvoicePeriodSummary, priority int) error {
	if summary.Status != OrganizationInvoiceSummaryStatusBuilding || summary.Priority >= priority {
		return nil
	}
	return DB.Model(&OrganizationInvoicePeriodSummary{}).Where("id = ? AND revision = ? AND status = ? AND (priority IS NULL OR priority < ?)", summary.Id, summary.Revision, OrganizationInvoiceSummaryStatusBuilding, priority).Update("priority", priority).Error
}

// A changed flow invalidates later balances, never their consumption.
func markOrganizationInvoiceWalletDependents(tx *gorm.DB, org int, dayStart int64) error {
	return tx.Model(&OrganizationInvoicePeriodSummary{}).
		Where("organization_id = ? AND calculation_version = ? AND period_start > ? AND period_end = period_start + ?", org, OrganizationInvoiceSummaryCalculationVersion, dayStart, billingDaySeconds-1).
		Where("status IN ? AND wallet_dependency_pending = ?", []OrganizationInvoiceSummaryStatus{OrganizationInvoiceSummaryStatusReady, OrganizationInvoiceSummaryStatusBuilding}, false).
		UpdateColumn("wallet_dependency_pending", true).Error
}

func refreshOrganizationInvoiceWalletDependents(tx *gorm.DB, summary OrganizationInvoicePeriodSummary) error {
	if summary.WalletDependencyPending {
		return nil
	}
	return tx.Model(&OrganizationInvoicePeriodSummary{}).
		Where("organization_id = ? AND calculation_version = ? AND period_start = ? AND period_end = ? AND status = ? AND wallet_dependency_pending = ?", summary.OrganizationId, summary.CalculationVersion, summary.PeriodEnd+1, summary.PeriodEnd+billingDaySeconds, OrganizationInvoiceSummaryStatusReady, true).
		Scopes(excludeOpenDailyInvoicePreview).
		Updates(map[string]any{"status": OrganizationInvoiceSummaryStatusBuilding, "revision": gorm.Expr("revision + 1"), "stage": OrganizationInvoiceStageCarry, "updated_at": common.GetTimestamp()}).Error
}

// Carry only a published next day's recorded net flow. No log, wallet,
// settlement or membership read belongs to a change of opening balance.
const OrganizationInvoiceStageCarry = "carry"
const organizationInvoiceOpeningPending = "organization invoice wallet opening evidence is pending"

func (f *OrganizationInvoiceAccountFinancials) carryOpening(opening int64, known bool) error {
	f.OpeningBalanceAmountUSD, f.ClosingBalanceAmountUSD = "", ""
	f.ReconciliationDifferenceAmountUSD = nil
	f.walletBalances = &organizationInvoiceWalletBalances{}
	f.ReconciliationStatus = "incomplete"
	if !known {
		return nil
	}
	f.walletBalances.Opening = opening
	f.OpeningBalanceAmountUSD = organizationInvoiceAmountString(opening)
	if !f.SourceFactsComplete {
		return nil
	}
	closing, err := addOrganizationInvoiceSignedQuota(opening, f.NetDeltaQuota)
	if err != nil {
		return err
	}
	f.walletBalances.Closing = closing
	f.ClosingBalanceAmountUSD = organizationInvoiceAmountString(closing)
	f.ReconciliationStatus = "derived"
	return nil
}

func carryOrganizationInvoiceBalances(ctx context.Context, summary OrganizationInvoicePeriodSummary, period OrganizationInvoicePeriod) error {
	var publication OrganizationInvoicePeriodSummary
	if err := DB.WithContext(ctx).Select("id,organization_id,period_start,period_end,revision,status,wallet_build_version,payload,wallet_payload").Where("id = ? AND revision = ? AND status = ?", summary.Id, summary.Revision, OrganizationInvoiceSummaryStatusBuilding).Limit(1).Find(&publication).Error; err != nil {
		return err
	}
	if len(publication.Payload) == 0 {
		return NewOrganizationInvoiceDataError(errors.New("wallet carry requires a published invoice"))
	}
	invoice, err := decodeOrganizationInvoiceDay(publication, false)
	if err != nil {
		return NewOrganizationInvoiceDataError(err)
	}
	if invoice.Period.StartTimestamp != period.StartTimestamp || invoice.Period.EndTimestamp != period.EndTimestamp {
		return NewOrganizationInvoiceDataError(errors.New("wrong invoice day for wallet carry"))
	}
	scopes := make([]organizationInvoiceAccountScope, len(invoice.Accounts))
	for i, account := range invoice.Accounts {
		scopes[i].userId = account.UserId
	}
	openings, known, err := organizationInvoiceDailyOpening(ctx, summary.OrganizationId, scopes, period)
	if err != nil {
		return err
	}
	summary.WalletDependencyPending = openings == nil
	for i := range invoice.Accounts {
		account := &invoice.Accounts[i]
		f := &account.Financials
		if f.walletBalances == nil || f.Flow == nil {
			continue
		}
		if err := f.carryOpening(openings[account.UserId], known[account.UserId]); err != nil {
			return NewOrganizationInvoiceDataError(err)
		}
	}
	if invoice.WalletWarning == organizationInvoiceOpeningPending && !summary.WalletDependencyPending {
		invoice.WalletWarning = ""
	}
	invoice.Revision = summary.Revision
	return publishOrganizationInvoiceSnapshot(ctx, summary, invoice, "")
}
