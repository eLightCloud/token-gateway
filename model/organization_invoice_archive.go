package model

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"gorm.io/gorm"
)

const OrganizationInvoiceArchiveMaxCSVBytes = 24 << 20

var (
	ErrOrganizationInvoiceIssueBlocked   = errors.New("The invoice is not eligible for official issuance.")
	ErrOrganizationInvoiceArchiveChanged = errors.New("The latest issued invoice has changed. Refresh the results before exporting.")
)

// OrganizationInvoiceArchive is an append-only delivery record. Invoice
// publications can be rebuilt without changing the bytes already issued.
type OrganizationInvoiceArchive struct {
	Number         string `json:"number" gorm:"size:32;primaryKey"`
	OrganizationId int    `json:"-" gorm:"not null;uniqueIndex:idx_org_invoice_archive_version,priority:1"`
	PeriodStart    int64  `json:"-" gorm:"not null;uniqueIndex:idx_org_invoice_archive_version,priority:2"`
	PeriodEnd      int64  `json:"-" gorm:"not null;uniqueIndex:idx_org_invoice_archive_version,priority:3"`
	Version        string `json:"version" gorm:"size:64;not null;uniqueIndex:idx_org_invoice_archive_version,priority:4"`
	Supersedes     string `json:"supersedes,omitempty" gorm:"size:32;not null"`
	Format         string `json:"format" gorm:"size:32;not null"`
	IssuedAt       int64  `json:"issued_at" gorm:"not null"`
	IssuedBy       int    `json:"-" gorm:"not null"`
	Sequence       int    `json:"-" gorm:"not null"`
	Digest         string `json:"-" gorm:"size:64;not null"`
	Payload        []byte `json:"-" gorm:"not null"`
}

func OrganizationInvoiceIssuanceEnabled() bool {
	common.OptionMapRWMutex.RLock()
	defer common.OptionMapRWMutex.RUnlock()
	return common.OptionMap[operation_setting.OrganizationInvoiceIssuanceOptionKey] == "true"
}

func (invoice *OrganizationInvoice) EligibleForOfficialIssue(now int64) bool {
	if invoice.Export == nil || invoice.GenerationStatus != OrganizationInvoiceGenerationStatusReady ||
		invoice.Partial() || invoice.PendingSettlementCount > 0 || invoice.PreviousPublication || invoice.Period.EndTimestamp >= now || invoice.SourceAsOf < invoice.Period.EndTimestamp ||
		invoice.CoveragePeriod.StartTimestamp != invoice.Period.StartTimestamp ||
		invoice.CoveragePeriod.EndTimestamp != invoice.Period.EndTimestamp ||
		invoice.ExpenseCoverage.Status != "complete" || invoice.WalletWarning != "" {
		return false
	}
	for _, account := range invoice.Accounts {
		f := account.Financials
		if !f.SourceFactsComplete || (f.ReconciliationStatus != "derived" && f.ReconciliationStatus != "reconciled") ||
			f.OpeningBalanceAmountUSD == "" || f.ClosingBalanceAmountUSD == "" {
			return false
		}
	}
	return true
}

func ListOrganizationInvoiceArchives(ctx context.Context, org int, period OrganizationInvoicePeriod) ([]OrganizationInvoiceArchive, error) {
	result := []OrganizationInvoiceArchive{}
	err := DB.WithContext(ctx).Model(&OrganizationInvoiceArchive{}).
		Select("number, version, supersedes, format, issued_at").
		Where("organization_id = ? AND period_start = ? AND period_end = ?", org, period.StartTimestamp, period.EndTimestamp).
		Order("sequence DESC").Limit(50).Find(&result).Error
	return result, err
}

func FindOrganizationInvoiceArchiveVersion(ctx context.Context, org int, period OrganizationInvoicePeriod, version string) (*OrganizationInvoiceArchive, error) {
	var archive OrganizationInvoiceArchive
	err := DB.WithContext(ctx).Select("number, version, supersedes, format, issued_at").
		Where("organization_id = ? AND period_start = ? AND period_end = ? AND version = ?", org, period.StartTimestamp, period.EndTimestamp, version).
		Take(&archive).Error
	return &archive, err
}

func SaveOrganizationInvoiceArchive(ctx context.Context, archive *OrganizationInvoiceArchive, invoice *OrganizationInvoice, csv []byte, checkMember bool) (*OrganizationInvoiceArchive, error) {
	if !OrganizationInvoiceIssuanceEnabled() || !invoice.EligibleForOfficialIssue(archive.IssuedAt) ||
		archive.OrganizationId <= 0 || archive.IssuedBy <= 0 || archive.PeriodStart != invoice.Period.StartTimestamp ||
		archive.PeriodEnd != invoice.Period.EndTimestamp || archive.Version != invoice.Export.Version {
		return nil, ErrOrganizationInvoiceIssueBlocked
	}
	if len(csv) == 0 || len(csv) > OrganizationInvoiceArchiveMaxCSVBytes {
		return nil, ErrBillingReadLimit
	}
	var compressed bytes.Buffer
	writer, err := gzip.NewWriterLevel(&compressed, gzip.BestSpeed)
	if err != nil {
		return nil, err
	}
	if _, err := writer.Write(csv); err != nil {
		return nil, err
	}
	if err := writer.Close(); err != nil {
		return nil, err
	}
	// Stay below the default MySQL packet size, including prepared arguments.
	if compressed.Len() > 2<<20 {
		return nil, ErrBillingReadLimit
	}
	archive.Digest = fmt.Sprintf("%x", sha256.Sum256(csv))
	archive.Payload = compressed.Bytes()
	periods, err := OrganizationInvoiceDays(invoice.Period)
	if err != nil {
		return nil, err
	}
	result := archive
	err = DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var org Organization
		var rows []OrganizationInvoicePeriodSummary
		if err := lockForUpdate(organizationInvoiceRecalculationRows(tx, archive.OrganizationId, periods)).
			Select("id", "period_start", "period_end", "revision", "status", "finalized", "wallet_dependency_pending").Find(&rows).Error; err != nil {
			return err
		}
		if len(rows) != len(periods) || organizationInvoiceRecalculationToken(archive.OrganizationId, periods, rows) != invoice.RecalculationToken {
			return ErrOrganizationInvoiceArchiveChanged
		}
		if pending, err := hasOrganizationInvoiceTaskChanges(tx, archive.OrganizationId, archive.PeriodEnd); err != nil {
			return err
		} else if pending {
			return ErrOrganizationInvoiceArchiveChanged
		}
		for _, row := range rows {
			if row.Status != OrganizationInvoiceSummaryStatusReady || !row.Finalized || row.WalletDependencyPending {
				return ErrOrganizationInvoiceArchiveChanged
			}
		}
		if err := tx.Select("id").First(&org, archive.OrganizationId).Error; err != nil {
			return err
		}
		if checkMember {
			var member OrganizationMember
			if err := tx.Select("id").
				Where("organization_id = ? AND user_id = ? AND role = ? AND left_at = 0", org.Id, archive.IssuedBy, OrganizationRoleAdmin).
				First(&member).Error; err != nil {
				return err
			}
		}
		archives := tx.Model(&OrganizationInvoiceArchive{}).
			Where("organization_id = ? AND period_start = ? AND period_end = ?", org.Id, archive.PeriodStart, archive.PeriodEnd)
		var existing OrganizationInvoiceArchive
		found := archives.Session(&gorm.Session{}).Select("number, version, supersedes, format, issued_at, sequence").
			Where("version = ?", archive.Version).Take(&existing)
		if found.Error == nil {
			result = &existing
			return nil
		}
		if !errors.Is(found.Error, gorm.ErrRecordNotFound) {
			return found.Error
		}
		var latest OrganizationInvoiceArchive
		found = archives.Select("number, sequence").Order("sequence DESC").Take(&latest)
		if found.Error != nil && !errors.Is(found.Error, gorm.ErrRecordNotFound) {
			return found.Error
		}
		if latest.Number != archive.Supersedes {
			return ErrOrganizationInvoiceArchiveChanged
		}
		archive.Sequence = latest.Sequence + 1
		return tx.Create(archive).Error
	})
	return result, err
}

func ReadOrganizationInvoiceOriginal(ctx context.Context, org int, number string) ([]byte, error) {
	var archive OrganizationInvoiceArchive
	if err := DB.WithContext(ctx).Select("digest", "payload").
		Where("organization_id = ? AND number = ?", org, number).Take(&archive).Error; err != nil {
		return nil, err
	}
	reader, err := gzip.NewReader(bytes.NewReader(archive.Payload))
	if err != nil {
		return nil, err
	}
	defer reader.Close()
	file, err := io.ReadAll(io.LimitReader(reader, OrganizationInvoiceArchiveMaxCSVBytes+1))
	if err != nil {
		return nil, err
	}
	if len(file) > OrganizationInvoiceArchiveMaxCSVBytes || archive.Digest != fmt.Sprintf("%x", sha256.Sum256(file)) {
		return nil, errors.New("organization invoice archive integrity check failed")
	}
	return file, nil
}
