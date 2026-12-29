package model

import (
	"context"
	"fmt"
	"math"
	"slices"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

const organizationInvoiceExportDetailLimit = 20000

type OrganizationInvoiceRefundRow struct {
	UserID        int    `json:"user_id"`
	Date          int64  `json:"date"`
	RequestID     string `json:"request_id,omitempty"`
	Kind          string `json:"kind"`
	Quota         int64  `json:"quota"`
	HistoricalCNY string `json:"historical_cny,omitempty"`
}

type organizationInvoiceRefundEvidenceLog struct {
	Id        int
	UserId    int
	CreatedAt int64
	Quota     int64
	ModelName string
	Other     string
	RequestID string `gorm:"column:request_id"`
}

func (row organizationInvoiceRefundEvidenceLog) keysetCreatedAt() int64 { return row.CreatedAt }
func (row organizationInvoiceRefundEvidenceLog) keysetId() int64        { return int64(row.Id) }

func buildOrganizationInvoiceRefundEvidence(ctx context.Context, period OrganizationInvoicePeriod,
	scopes []organizationInvoiceAccountScope, ids []int, cutoff int64, projection *OrganizationInvoiceDiscounts) error {
	scopeMap := organizationInvoiceAccountScopeMap(scopes)
	err := forEachOrganizationInvoiceKeysetBatch[organizationInvoiceRefundEvidenceLog](ctx,
		[]string{"id", "user_id", "created_at", "quota", "model_name", "other", "request_id"},
		func(q *gorm.DB) *gorm.DB {
			return q.Where("user_id IN ? AND created_at >= ? AND created_at <= ? AND id <= ? AND type = ?",
				ids, period.StartTimestamp, period.EndTimestamp, cutoff, LogTypeRefund)
		}, func(logs []organizationInvoiceRefundEvidenceLog) error {
			keys := make([]string, 0, len(logs))
			for _, log := range logs {
				if log.RequestID != "" && organizationInvoiceFinancialFactInScope(scopeMap[log.UserId], period, log.CreatedAt) {
					keys = append(keys, log.RequestID)
				}
			}
			slices.Sort(keys)
			keys = slices.Compact(keys)
			type key struct {
				userID    int
				requestID string
			}
			type linkedCharge struct {
				count     int
				verified  bool
				at, quota int64
			}
			charges := make(map[key]linkedCharge)
			// Bound bind parameters on SQLite and the database result for anomalous IDs.
			for start := 0; start < len(keys); start += 200 {
				var originals []organizationInvoiceRefundEvidenceLog
				err := withOrganizationInvoiceHeavyLogQuery(ctx, func(tx *gorm.DB) error {
					return tx.Model(&Log{}).Select("user_id, created_at, quota, model_name, other, request_id").
						Where("request_id IN ? AND user_id IN ? AND type = ? AND id <= ? AND created_at <= ?",
							keys[start:min(start+200, len(keys))], ids, LogTypeConsume, cutoff, period.EndTimestamp).
						Limit(organizationInvoiceExportDetailLimit + 1).Scan(&originals).Error
				})
				if err != nil {
					return err
				}
				if len(originals) > organizationInvoiceExportDetailLimit {
					return errOrganizationInvoiceDiscountCapacity
				}
				for _, orig := range originals {
					k := key{orig.UserId, orig.RequestID}
					linked := charges[k]
					linked.count++
					_, linked.verified = organizationInvoiceDiscountEvidence(organizationInvoiceExpenseLog{
						UserId: orig.UserId, CreatedAt: orig.CreatedAt, Quota: orig.Quota, ModelName: orig.ModelName, Other: orig.Other,
					})
					linked.at, linked.quota = orig.CreatedAt, orig.Quota
					charges[k] = linked
				}
			}
			for _, log := range logs {
				if log.Quota == 0 || !organizationInvoiceFinancialFactInScope(scopeMap[log.UserId], period, log.CreatedAt) {
					continue
				}
				refundQuota, err := organizationInvoiceRefundQuota(log.UserId, log.Quota)
				if err != nil {
					return err
				}
				kind := "unknown"
				linked := charges[key{log.UserId, log.RequestID}]
				if linked.count == 1 && linked.verified && linked.at <= log.CreatedAt && linked.quota >= refundQuota {
					kind = "settled"
				}
				row := OrganizationInvoiceRefundRow{
					UserID: log.UserId, Date: log.CreatedAt, RequestID: log.RequestID, Kind: kind, Quota: -refundQuota,
				}
				if money := LogMoneySnapshot(log.Other); money != nil {
					value, _ := decimal.NewFromString(money.Amount)
					row.HistoricalCNY = money.Amount
					if value.IsPositive() {
						row.HistoricalCNY = "-" + money.Amount
					}
				}
				if len(projection.Refunds) >= organizationInvoiceExportDetailLimit {
					return errOrganizationInvoiceDiscountCapacity
				}
				projection.Refunds = append(projection.Refunds, row)
			}
			return nil
		})
	if err != nil {
		projection.Refunds = nil
		return err
	}
	projection.RefundsAvailable = true
	return nil
}

func organizationInvoiceRefundQuota(userID int, quota int64) (int64, error) {
	if quota == math.MinInt64 {
		return 0, NewOrganizationInvoiceDataError(fmt.Errorf("organization invoice refund quota overflow for user %d", userID))
	}
	return max(quota, -quota), nil
}

func buildOrganizationInvoiceFundingBridge(ctx context.Context, period OrganizationInvoicePeriod, scopes []organizationInvoiceAccountScope,
	members map[int][]OrganizationMember, projection *OrganizationInvoiceDiscounts) error {
	missingDays := make(map[int]map[int64]bool)
	var affected []int
	for _, scope := range scopes {
		for day := organizationInvoiceEvidenceDay(period.StartTimestamp); day <= period.EndTimestamp; day += 86400 {
			hasDayAccount := false
			for _, member := range members[scope.userId] {
				if _, _, ok := organizationInvoiceMembershipSliceBounds(member, organizationInvoiceTimeSlice{start: day, endExclusive: day + 86400}); ok {
					hasDayAccount = true
					break
				}
			}
			if hasDayAccount {
				continue
			}
			if missingDays[scope.userId] == nil {
				missingDays[scope.userId] = make(map[int64]bool)
				affected = append(affected, scope.userId)
			}
			missingDays[scope.userId][day] = true
		}
	}
	if len(affected) == 0 {
		projection.FundingBridgeAvailable = true
		return nil
	}
	facts, err := loadOrganizationInvoiceFunding(ctx, affected, period, false)
	if err != nil {
		return err
	}
	scopeMap := organizationInvoiceAccountScopeMap(scopes)
	add := func(uid int, at, quota int64, kind, reference string) {
		if quota == 0 || !organizationInvoiceFinancialFactInScope(scopeMap[uid], period, at) {
			return
		}
		day := organizationInvoiceEvidenceDay(at)
		if !missingDays[uid][day] {
			return
		}
		projection.FundingBridge = append(projection.FundingBridge, OrganizationInvoiceFundingBridgeRow{
			UserID: uid, Date: time.Unix(day, 0).In(organizationInvoiceLocation).Format("2006-01-02"), Reference: reference, Quota: quota, Kind: kind,
		})
	}
	for _, row := range facts.topUps {
		if quota, structured, valid := organizationInvoiceTopUpCreditedQuota(row); structured && valid {
			add(row.UserId, row.CompleteTime, quota, "topup", row.TradeNo)
		}
	}
	for _, row := range facts.adjustments {
		add(row.UserId, row.CreatedAt, row.DeltaQuota, "adjustment", fmt.Sprint(row.Id))
	}
	for _, row := range facts.legacyAdjustments {
		add(row.UserId, row.CreatedAt, row.DeltaQuota, "adjustment", fmt.Sprint(row.Id))
	}
	for _, row := range facts.checkins {
		add(row.UserId, row.CreatedAt, int64(row.QuotaAwarded), "checkin", "")
	}
	for _, row := range facts.redemptions {
		add(row.UsedUserId, row.RedeemedTime, row.Quota, "redemption", "")
	}
	for _, row := range facts.balanceSubscriptionOrders {
		if row.ChargedQuota > 0 && row.ChargedQuota <= common.MaxWalletQuota {
			add(row.UserId, row.CompleteTime, -row.ChargedQuota, "subscription", "")
		}
	}
	if len(projection.FundingBridge) > organizationInvoiceExportDetailLimit {
		projection.FundingBridge = nil
		return nil
	}
	projection.FundingBridgeAvailable = true
	return nil
}
