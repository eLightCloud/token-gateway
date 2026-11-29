package model

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"slices"
	"time"

	"github.com/QuantumNous/new-api/common"
	"gorm.io/gorm"
)

const organizationInvoiceFundingCheckInterval = 10 * time.Minute

type organizationInvoiceFundingEvidence struct {
	Start, Until int64
	Users        []int
	Hash         string
}

func encodeOrganizationInvoiceFundingEvidence(ctx context.Context) ([]byte, error) {
	proofs, ok := ctx.Value(organizationInvoiceFundingProofKey{}).(organizationInvoiceFundingProofs)
	if !ok {
		return nil, nil
	}
	evidence := make([]organizationInvoiceFundingEvidence, 0, len(proofs))
	for part, proof := range proofs {
		evidence = append(evidence, organizationInvoiceFundingEvidence{part.start, part.endExclusive, proof.ids, proof.hash})
	}
	slices.SortFunc(evidence, func(a, b organizationInvoiceFundingEvidence) int {
		if a.Start != b.Start {
			return cmp.Compare(a.Start, b.Start)
		}
		return cmp.Compare(a.Until, b.Until)
	})
	return common.Marshal(evidence)
}

// Returns the earliest changed range so later opening balances can be rebuilt.
func verifyOrganizationInvoiceFundingEvidence(tx *gorm.DB, evidence []byte) (int64, error) {
	if tx.Error != nil {
		return 0, tx.Error
	}
	if len(evidence) == 0 {
		return 0, ErrOrganizationInvoiceBuildSuperseded
	}
	var proofs []organizationInvoiceFundingEvidence
	if err := common.Unmarshal(evidence, &proofs); err != nil {
		return 0, err
	}
	for _, p := range proofs {
		if err := verifyOrganizationInvoiceFundingProof(tx, p.Users, organizationInvoiceTimeSlice{start: p.Start, endExclusive: p.Until}, p.Hash); err != nil {
			return p.Start, err
		}
	}
	return 0, nil
}

func verifyOrganizationInvoiceIssueFunding(tx *gorm.DB, org int, period OrganizationInvoicePeriod, rows []OrganizationInvoicePeriodSummary) error {
	prior, _, err := organizationInvoicePriorMonths(tx, org, period)
	if err != nil {
		return err
	}
	if len(prior) > 0 {
		var carry []OrganizationInvoicePeriodSummary
		if err := organizationInvoiceRecalculationRows(tx, org, prior).
			Select("id", "status", "period_start", "period_end", "finalized", "wallet_dependency_pending", "funding_evidence").
			Find(&carry).Error; err != nil {
			return err
		}
		if len(carry) != len(prior) {
			return ErrOrganizationInvoiceIssueBlocked
		}
		rows = append(rows, carry...)
	}
	for _, row := range rows {
		if !row.Finalized || row.WalletDependencyPending || row.Status != OrganizationInvoiceSummaryStatusReady {
			return ErrOrganizationInvoiceIssueBlocked
		}
		if _, err := verifyOrganizationInvoiceFundingEvidence(tx, row.FundingEvidence); err != nil {
			if errors.Is(err, ErrOrganizationInvoiceBuildSuperseded) {
				return ErrOrganizationInvoiceArchiveChanged
			}
			return err
		}
	}
	return nil
}

// Recheck one older closed publication per calendar pass, including custom
// periods. A persisted check time rotates through history across restarts.
func RecheckHistoricalOrganizationInvoiceFunding(ctx context.Context, org int, now time.Time) (bool, error) {
	before := BillingCalendarDay(now).AddDate(0, 0, -1).Unix()
	var summary OrganizationInvoicePeriodSummary
	if err := DB.WithContext(ctx).Select("id, organization_id, revision, period_start, period_end, funding_evidence").
		Where("organization_id = ? AND calculation_version = ? AND status = ? AND finalized = ? AND period_end < ? AND funding_checked_at <= ?",
			org, OrganizationInvoiceSummaryCalculationVersion, OrganizationInvoiceSummaryStatusReady, true, before, now.Add(-organizationInvoiceFundingCheckInterval).Unix()).
		Order("funding_checked_at, period_end DESC, id").Limit(1).Find(&summary).Error; err != nil || summary.Id == 0 {
		return false, err
	}
	return recheckOrganizationInvoiceFunding(ctx, summary, now)
}

func recheckOrganizationInvoiceFunding(ctx context.Context, summary OrganizationInvoicePeriodSummary, now time.Time) (bool, error) {
	var changedAt int64
	options := &sql.TxOptions{ReadOnly: true}
	if !common.UsingMainDatabase(common.DatabaseTypeSQLite) {
		options.Isolation = sql.LevelRepeatableRead
	}
	err := DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var err error
		changedAt, err = verifyOrganizationInvoiceFundingEvidence(tx, summary.FundingEvidence)
		return err
	}, options)
	if err != nil && !errors.Is(err, ErrOrganizationInvoiceBuildSuperseded) {
		return false, err
	}

	db := DB.WithContext(ctx)
	current := func(tx *gorm.DB) *gorm.DB {
		return tx.Model(&OrganizationInvoicePeriodSummary{}).
			Where("id = ? AND revision = ? AND status = ?", summary.Id, summary.Revision, OrganizationInvoiceSummaryStatusReady)
	}
	if err == nil {
		return false, current(db).UpdateColumn("funding_checked_at", now.Unix()).Error
	}
	var queued bool
	err = db.Transaction(func(tx *gorm.DB) error {
		if err := lockForUpdate(tx).Select("id").First(&Organization{}, summary.OrganizationId).Error; err != nil {
			return err
		}
		updates := map[string]any{"status": OrganizationInvoiceSummaryStatusInvalidated, "error": "wallet funding evidence changed", "updated_at": now.Unix()}
		result := current(tx).Updates(updates)
		if result.Error != nil || result.RowsAffected == 0 {
			return result.Error
		}
		queued = true
		// Legacy publications have no comparison basis and are rebuilt one
		// at a time. A proven change also invalidates dependent wallet carry.
		if changedAt == 0 {
			return nil
		}
		return tx.Model(&OrganizationInvoicePeriodSummary{}).
			Where("organization_id = ? AND calculation_version = ? AND period_end >= ? AND status IN ?",
				summary.OrganizationId, OrganizationInvoiceSummaryCalculationVersion, changedAt, []OrganizationInvoiceSummaryStatus{OrganizationInvoiceSummaryStatusReady, OrganizationInvoiceSummaryStatusBuilding}).
			Scopes(excludeOpenDailyInvoicePreview).Updates(updates).Error
	})
	return queued, err
}
