package model

import (
	"bytes"
	"cmp"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"slices"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var ErrCustomerBillIssueChanged = errors.New("customer bill issuance changed")

// CustomerBillIssue stores the exact CSV delivered to the caller. Reconciliation
// has no write path to issued files or their charge assignments.
type CustomerBillIssue struct {
	Version     string `gorm:"primaryKey;size:76"`
	CustomerID  int    `gorm:"index:idx_customer_bill_issue_period,priority:1"`
	PeriodStart int64  `gorm:"index:idx_customer_bill_issue_period,priority:2"`
	PeriodEnd   int64  `gorm:"index:idx_customer_bill_issue_period,priority:3"`
	AsOf        int64
	IssuedAt    int64 `gorm:"index:idx_customer_bill_issue_period,priority:4"`
	IssuedBy    int
	CSV         []byte
}

// CustomerBillIssuedCharge fixes the original settlement's assignment once a
// report including it is issued, even if a matching receipt arrives later.
type CustomerBillIssuedCharge struct {
	CustomerID int    `gorm:"primaryKey;autoIncrement:false"`
	RequestKey string `gorm:"primaryKey;size:64"`
	At         int64
	Quota      int64
	Historical bool
}

type CustomerBillIssueVersion struct {
	Version string `json:"version"`
	AsOf    int64  `json:"as_of"`
	Until   int64  `gorm:"column:period_end" json:"until"`
}

func LatestCustomerBillIssue(ctx context.Context, f BillingStatementFilter) (*CustomerBillIssueVersion, error) {
	var issue CustomerBillIssueVersion
	// A live month advances its cutoff on every read. Its latest known
	// original may cover an earlier prefix starting on the same date.
	err := DB.WithContext(ctx).Model(&CustomerBillIssue{}).Select("version", "as_of", "period_end").
		Where("customer_id = ? AND period_start = ? AND period_end <= ? AND as_of <= ?", f.Customer, f.From, f.Until, f.AsOf).
		Where("(period_end = ? OR period_end = as_of + 1)", f.Until).
		Order("period_end DESC, issued_at DESC, version DESC").Limit(1).Find(&issue).Error
	if issue.Version == "" {
		return nil, err
	}
	return &issue, err
}

func ReadCustomerBillIssue(ctx context.Context, f BillingStatementFilter, version string) ([]byte, error) {
	var issue CustomerBillIssue
	err := DB.WithContext(ctx).Select("csv").Where(&CustomerBillIssue{
		Version: version, CustomerID: f.Customer, PeriodStart: f.From, PeriodEnd: f.Until, AsOf: f.AsOf,
	}).Take(&issue).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	reader, err := gzip.NewReader(bytes.NewReader(issue.CSV))
	if err != nil {
		return nil, err
	}
	defer reader.Close()
	return io.ReadAll(reader)
}

func SaveCustomerBillIssue(ctx context.Context, bill *CustomerBill, csv []byte, issuedBy ...int) error {
	if bill.UnderReview || bill.Version == "" {
		return ErrCustomerBillIssueChanged
	}
	if len(csv) > OrganizationInvoiceArchiveMaxCSVBytes {
		return ErrBillingReadLimit
	}
	var compressed bytes.Buffer
	writer, err := gzip.NewWriterLevel(&compressed, gzip.BestSpeed)
	if err != nil {
		return err
	}
	if _, err := writer.Write(csv); err != nil {
		return err
	}
	if err := writer.Close(); err != nil {
		return err
	}
	issue := CustomerBillIssue{Version: bill.Version, CustomerID: bill.Customer, PeriodStart: bill.From, PeriodEnd: bill.Until,
		AsOf: bill.AsOf, IssuedAt: time.Now().UnixNano(), CSV: compressed.Bytes()}
	if len(issuedBy) != 0 {
		issue.IssuedBy = issuedBy[0]
	}
	claims := slices.Clone(bill.issueCharges)
	for _, proof := range bill.historicalProofs {
		for _, debit := range proof.Debits {
			claims = append(claims, customerBillCharge(bill.Customer, debit.Request, debit.At, -debit.Delta, true))
		}
	}
	slices.SortFunc(claims, func(a, b CustomerBillIssuedCharge) int {
		return cmp.Compare(a.RequestKey, b.RequestKey)
	})
	return DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		insert := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&issue)
		if insert.Error != nil || insert.RowsAffected == 0 {
			return insert.Error
		}
		for batch := range slices.Chunk(claims, 200) {
			if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&batch).Error; err != nil {
				return err
			}
			keys := make([]string, 0, len(batch))
			for _, claim := range batch {
				keys = append(keys, claim.RequestKey)
			}
			var assigned []CustomerBillIssuedCharge
			if err := tx.Where("customer_id = ? AND request_key IN ?", bill.Customer, keys).Find(&assigned).Error; err != nil {
				return err
			}
			byKey := make(map[string]CustomerBillIssuedCharge, len(assigned))
			for _, claim := range assigned {
				byKey[claim.RequestKey] = claim
			}
			for _, claim := range batch {
				saved := byKey[claim.RequestKey]
				if saved.Quota != claim.Quota || saved.At != claim.At {
					return ErrCustomerBillIssueChanged
				}
			}
		}
		return nil
	})
}

func customerBillCharge(customer int, request string, at, quota int64, historical bool) CustomerBillIssuedCharge {
	key := fmt.Sprintf("%x", sha256.Sum256([]byte(request)))
	return CustomerBillIssuedCharge{CustomerID: customer, RequestKey: key, At: at, Quota: quota, Historical: historical}
}

func readCustomerBillIssuedCharges(tx *gorm.DB, customer int, requests []string) (map[string]CustomerBillIssuedCharge, error) {
	byKey := make(map[string]string, len(requests))
	keys := make([]string, 0, len(requests))
	for _, request := range requests {
		key := customerBillCharge(customer, request, 0, 0, false).RequestKey
		if _, exists := byKey[key]; !exists {
			keys = append(keys, key)
		}
		byKey[key] = request
	}
	result := make(map[string]CustomerBillIssuedCharge)
	for batch := range slices.Chunk(keys, 400) {
		var rows []CustomerBillIssuedCharge
		if err := tx.Where("customer_id = ? AND request_key IN ?", customer, batch).Find(&rows).Error; err != nil {
			return nil, err
		}
		for _, row := range rows {
			result[byKey[row.RequestKey]] = row
		}
	}
	return result, nil
}
