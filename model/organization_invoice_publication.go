package model

import (
	"context"
	"errors"
	"time"

	"github.com/QuantumNous/new-api/common"
	"gorm.io/gorm"
)

func publishOrganizationInvoiceSnapshot(ctx context.Context, summary OrganizationInvoicePeriodSummary, invoice *OrganizationInvoice, metrics string) error {
	if invoice == nil {
		return errors.New("organization invoice summary payload is nil")
	}
	var walletPayload, payload []byte
	var err error
	if summary.PeriodEnd-summary.PeriodStart == billingDaySeconds-1 {
		walletPayload, payload, err = splitOrganizationInvoiceDay(summary, invoice)
		if err != nil {
			return err
		}
	} else {
		names := make(map[int]string, len(invoice.Accounts))
		walletQuotas := make(map[int]organizationInvoiceSnapshotWallet)
		wallet := make(map[int]OrganizationInvoiceAccountFinancials, len(invoice.Accounts))
		for _, account := range invoice.Accounts {
			names[account.UserId] = account.exportName
			financials := account.Financials
			wallet[account.UserId] = financials
			if financials.Flow != nil && financials.walletBalances != nil {
				walletQuotas[account.UserId] = organizationInvoiceSnapshotWallet{Flow: *financials.Flow, Balances: *financials.walletBalances}
			}
		}
		payload, err = common.Marshal(struct {
			*OrganizationInvoice
			ExportNames  map[int]string                            `json:"invoice_export_names"`
			WalletQuotas map[int]organizationInvoiceSnapshotWallet `json:"wallet_quota_evidence,omitempty"`
		}{invoice, names, walletQuotas})
		if err != nil {
			return err
		}
		walletPayload, err = common.Marshal(wallet)
		if err != nil {
			return err
		}
	}
	updates := map[string]any{"wallet_dependency_pending": summary.WalletDependencyPending, "status": OrganizationInvoiceSummaryStatusReady, "stage": OrganizationInvoiceStagePublish, "payload": payload, "wallet_payload": walletPayload, "wallet_build_version": OrganizationInvoiceWalletBuildVersion, "error": "", "updated_at": common.GetTimestamp()}
	if summary.Finalized && summary.Stage != OrganizationInvoiceStageCarry {
		evidence, err := encodeOrganizationInvoiceFundingEvidence(ctx)
		if err != nil {
			return err
		}
		updates["funding_evidence"] = evidence
		updates["funding_checked_at"] = 0
	}
	if metrics != "" {
		updates["metrics"] = metrics
	}
	return DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := validateHeavyStatsPermitTx(tx, ctx); err != nil {
			return err
		}
		today := BillingCalendarDay(time.Now()).Unix()
		if summary.PeriodStart != today || summary.PeriodEnd != today+billingDaySeconds-1 {
			if pending, err := hasOrganizationInvoiceTaskChanges(tx, summary.OrganizationId, summary.SourceAsOf); err != nil {
				return err
			} else if pending {
				return ErrOrganizationInvoiceBuildSuperseded
			}
		}
		result := tx.Model(&OrganizationInvoicePeriodSummary{}).Where("id = ? AND revision = ? AND status = ?", summary.Id, summary.Revision, OrganizationInvoiceSummaryStatusBuilding).Updates(updates)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return ErrOrganizationInvoiceBuildSuperseded
		}
		if !summary.Finalized {
			return nil
		}
		return refreshOrganizationInvoiceWalletDependents(tx, summary)
	})
}
