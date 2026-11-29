package model

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const billingDailyPilotRevision = 5
const billingDailyPilotPageSize = 50
const billingDailyPilotMaxDays = 31
const billingDaySeconds = 86400

var BillingDailyPilotZone = time.FixedZone(OrganizationInvoiceTimezone, 8*3600)
var ErrBillingDailyPilotInvalid = errors.New("invalid billing daily pilot range")
var ErrBillingDailyPilotMismatch = errors.New("daily billing pilot does not match direct aggregation")

type BillingDailyPilotDay struct {
	DayStart    int64 `gorm:"primaryKey;autoIncrement:false"`
	Revision    int
	BuiltAt     int64
	RequestedAt int64 `gorm:"not null;default:0"`
	RetryAfter  int64 `gorm:"not null;default:0"`
	Records     int64
	LastID      int64
	Cells       int
	Totals      []byte
	Data        []byte `gorm:"not null"`
}

type billingDailyDimensions struct {
	CustomerID int    `json:"customer_id"`
	AgentID    int    `json:"agent_id"`
	Model      string `json:"model"`
	ChannelID  int    `json:"channel_id"`
}

type BillingDailyPilotCell struct {
	billingDailyDimensions
	DayStart        int64 `json:"day_start" gorm:"-"`
	Records         int64 `json:"records"`
	Confirmed       int64 `json:"confirmed"`
	Refund          int64 `json:"refund"`
	Base            int64 `json:"base_quota" gorm:"-"`
	Discount        int64 `json:"discount_quota" gorm:"-"`
	Markup          int64 `json:"markup_quota" gorm:"-"`
	VerifiedPricing int64 `json:"verified_pricing_records" gorm:"-"`
	EligiblePricing int64 `json:"eligible_pricing_records" gorm:"-"`
}

type BillingDailyPilotCoverage struct {
	Date    string `json:"date"`
	Status  string `json:"status"`
	BuiltAt int64  `json:"built_at,omitempty"`
	Preview bool   `json:"preview,omitempty"`
}

type BillingDailyPilotReport struct {
	Days    []BillingDailyPilotCoverage `json:"days"`
	Items   []BillingDailyPilotCell     `json:"items"`
	Total   BillingDailyPilotCell       `json:"total"`
	AsOf    int64                       `json:"as_of"`
	Next    bool                        `json:"next"`
	Version string                      `json:"version,omitempty"`
}

func BillingDailyPilotEnabled() bool {
	common.OptionMapRWMutex.RLock()
	defer common.OptionMapRWMutex.RUnlock()
	return common.OptionMap[operation_setting.BillingDailyPilotOptionKey] == "true"
}

func ParseBillingDailyPilotRange(first, last string) (int64, int64, error) {
	start, errStart := time.ParseInLocation(time.DateOnly, first, BillingDailyPilotZone)
	end, errEnd := time.ParseInLocation(time.DateOnly, last, BillingDailyPilotZone)
	now := time.Now()
	if errStart != nil || errEnd != nil || start.Unix() < 0 || end.Before(start) || end.After(now) ||
		end.Unix()-start.Unix() >= billingDailyPilotMaxDays*billingDaySeconds {
		return 0, 0, ErrBillingDailyPilotInvalid
	}
	return start.Unix(), end.Unix() + billingDaySeconds, nil
}

func billingDailyPilotEvents(tx *gorm.DB, start, end int64) *gorm.DB {
	return tx.Model(&ResellerEvent{}).Where("occurred_at >= ? AND occurred_at < ? AND agent_user_id > 0 AND customer_user_id > 0", start, end).
		Where("kind = ? OR (kind = ? AND original_operation_id <> '')", "settle", "refund")
}

func BuildBillingDailyPilotDay(ctx context.Context, dayStart int64) error {
	return BuildScheduledBillingDailyPilotDay(ctx, dayStart, time.Now(), nil)
}

// A build reads bounded autocommit batches. Only the derived snapshot write
// and lease check share a transaction.
func BuildScheduledBillingDailyPilotDay(ctx context.Context, dayStart int64, now time.Time, admit func() bool) error {
	if admit != nil && !admit() {
		return ErrOrganizationStatsYield
	}
	snapshot, err := buildBillingDailyPilotDay(ctx, dayStart, now, admit)
	if err != nil {
		return err
	}
	if admit != nil && !admit() {
		return ErrOrganizationStatsYield
	}
	return DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := validateHeavyStatsPermitTx(tx, ctx); err != nil {
			return err
		}
		if err := tx.Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "day_start"}},
			DoUpdates: clause.AssignmentColumns([]string{"revision", "built_at", "records", "last_id", "cells", "totals", "data", "retry_after"}),
		}).Create(snapshot).Error; err != nil {
			return err
		}
		return tx.Model(&BillingDailyPilotDay{}).Where("day_start = ? AND requested_at > 0 AND requested_at <= ?", dayStart, now.UnixNano()).Update("requested_at", 0).Error
	})
}

func buildBillingDailyPilotDay(ctx context.Context, dayStart int64, now time.Time, admit func() bool) (*BillingDailyPilotDay, error) {
	until := min(dayStart+billingDaySeconds, now.Unix()+1)
	snapshot := &BillingDailyPilotDay{DayStart: dayStart, Revision: billingDailyPilotRevision, BuiltAt: now.Unix()}
	cells := make(map[billingDailyDimensions]*BillingDailyPilotCell)
	var head struct{ ID int64 }
	headCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	err := billingDailyPilotEvents(DB.WithContext(headCtx), dayStart, until).Select("id").Order("id DESC").Limit(1).Find(&head).Error
	cancel()
	if err != nil {
		return nil, err
	}
	const batchSize = 500
	for snapshot.LastID < head.ID {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if admit != nil && !admit() {
			return nil, ErrOrganizationStatsYield
		}
		var rows []ResellerEvent
		read, cancel := context.WithTimeout(ctx, 3*time.Second)
		err := billingDailyPilotEvents(DB.WithContext(read), dayStart, until).Select(
			"id,kind,occurred_at,agent_user_id,customer_user_id,model,channel_id,customer_delta,request_id,original_operation_id,operation_id,snapshot").
			Where("id > ? AND id <= ?", snapshot.LastID, head.ID).Order("id").Limit(batchSize).Find(&rows).Error
		cancel()
		if err != nil {
			return nil, err
		}
		if len(rows) == 0 {
			break
		}
		for _, e := range rows {
			snapshot.Records++
			if snapshot.Records > billingStatementLimit {
				return nil, ErrBillingReadLimit
			}
			snapshot.LastID = e.ID
			key := billingDailyDimensions{CustomerID: e.CustomerUserID, AgentID: e.AgentUserID, Model: e.Model, ChannelID: e.ChannelID}
			cell := cells[key]
			if cell == nil {
				cell = &BillingDailyPilotCell{billingDailyDimensions: key, DayStart: dayStart}
				cells[key] = cell
			}
			cell.Records++
			if e.Kind == "refund" {
				cell.Refund -= e.CustomerDelta
				continue
			}
			cell.Confirmed += e.CustomerDelta
			if e.OriginalOperationID != "" && e.OriginalOperationID != e.OperationID {
				continue
			}
			cell.EligiblePricing++
			if price := resellerStatementEventPricing(e); price != nil {
				cell.VerifiedPricing++
				cell.Base += price.Base
				cell.Discount += price.Discount
				cell.Markup += price.Markup
			}
		}
	}
	if dayStart+billingDaySeconds <= now.Unix() {
		if admit != nil && !admit() {
			return nil, ErrOrganizationStatsYield
		}
		if err := verifyBillingDailyPilotDay(ctx, dayStart, until, cells); err != nil {
			return nil, err
		}
	}
	items := make([]BillingDailyPilotCell, 0, len(cells))
	var totals BillingDailyPilotCell
	for _, cell := range cells {
		items = append(items, *cell)
		totals.add(*cell)
	}
	slices.SortFunc(items, compareBillingDailyPilotCells)
	data, err := common.Marshal(items)
	if err != nil {
		return nil, err
	}
	snapshot.Cells, snapshot.Data = len(items), data
	snapshot.Totals, err = common.Marshal(totals)
	return snapshot, err
}

func verifyBillingDailyPilotDay(ctx context.Context, dayStart, until int64, cells map[billingDailyDimensions]*BillingDailyPilotCell) error {
	read, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	// Compare against independent SQL before publishing a closed day.
	var direct []struct {
		CustomerID      int
		AgentID         int
		Model           string
		ChannelID       int
		Records         int64
		Confirmed       int64
		Refund          int64
		EligiblePricing int64
	}
	modelKey := "model"
	if common.UsingMainDatabase(common.DatabaseTypeMySQL) {
		// The Go projection groups exact model names regardless of database collation.
		modelKey = "CAST(model AS BINARY)"
	}
	err := billingDailyPilotEvents(DB.WithContext(read), dayStart, until).
		Select(`customer_user_id AS customer_id, agent_user_id AS agent_id, ` + modelKey + ` AS model, channel_id, count(*) AS records,
			COALESCE(sum(CASE WHEN kind = 'settle' THEN customer_delta ELSE 0 END), 0) AS confirmed,
			COALESCE(sum(CASE WHEN kind = 'refund' THEN -customer_delta ELSE 0 END), 0) AS refund,
			COALESCE(sum(CASE WHEN kind = 'settle' AND (original_operation_id = '' OR original_operation_id = operation_id) THEN 1 ELSE 0 END), 0) AS eligible_pricing`).
		Group("customer_user_id,agent_user_id," + modelKey + ",channel_id").Limit(billingStatementLimit + 1).Scan(&direct).Error
	if err != nil {
		return err
	}
	if len(direct) != len(cells) {
		return ErrBillingDailyPilotMismatch
	}
	for _, d := range direct {
		cell := cells[billingDailyDimensions{CustomerID: d.CustomerID, AgentID: d.AgentID, Model: d.Model, ChannelID: d.ChannelID}]
		if cell == nil || cell.Records != d.Records || cell.Confirmed != d.Confirmed || cell.Refund != d.Refund || cell.EligiblePricing != d.EligiblePricing {
			return ErrBillingDailyPilotMismatch
		}
	}
	return nil
}

func compareBillingDailyPilotCells(a, b BillingDailyPilotCell) int {
	if a.CustomerID != b.CustomerID {
		return a.CustomerID - b.CustomerID
	}
	if a.AgentID != b.AgentID {
		return a.AgentID - b.AgentID
	}
	if a.Model < b.Model {
		return -1
	}
	if a.Model > b.Model {
		return 1
	}
	return a.ChannelID - b.ChannelID
}

func (total *BillingDailyPilotCell) add(item BillingDailyPilotCell) {
	total.Records += item.Records
	total.Confirmed += item.Confirmed
	total.Refund += item.Refund
	total.Base += item.Base
	total.Discount += item.Discount
	total.Markup += item.Markup
	total.VerifiedPricing += item.VerifiedPricing
	total.EligiblePricing += item.EligiblePricing
}

// A zero page delivers all verified rows for CSV. The console only opens
// detail blobs for the days intersecting its requested page.
func ReadBillingDailyPilot(ctx context.Context, from, until int64, page int) (*BillingDailyPilotReport, error) {
	report := &BillingDailyPilotReport{Days: []BillingDailyPilotCoverage{}, Items: []BillingDailyPilotCell{}, AsOf: 0}
	err := WithBillingStatementMainRead(ctx, func(tx *gorm.DB) error {
		var snapshots []BillingDailyPilotDay
		query := tx.Where("day_start >= ? AND day_start < ? AND (revision = ? OR requested_at > 0)", from, until, billingDailyPilotRevision)
		if page > 0 {
			query = query.Omit("data")
		}
		if err := query.Find(&snapshots).Error; err != nil {
			return err
		}
		days := make(map[int64]BillingDailyPilotDay, len(snapshots))
		for _, snapshot := range snapshots {
			days[snapshot.DayStart] = snapshot
		}

		version := sha256.New()
		fmt.Fprintf(version, "%d:%d:%d;", billingDailyPilotRevision, from, until)
		complete := true
		seenCells := 0
		pageFirst, pageLast := (page-1)*billingDailyPilotPageSize, page*billingDailyPilotPageSize
		today := BillingCalendarDay(time.Now()).Unix()
		for day := from; day < until; day += billingDaySeconds {
			entry := BillingDailyPilotCoverage{Date: time.Unix(day, 0).In(BillingDailyPilotZone).Format(time.DateOnly), Status: "missing", Preview: day == today}
			snapshot := days[day]
			if snapshot.Revision != billingDailyPilotRevision && snapshot.RequestedAt > 0 {
				entry.Status = "queued"
			}
			if snapshot.Revision == billingDailyPilotRevision {
				entry.Status, entry.BuiltAt = "ready", snapshot.BuiltAt
				// While today is being rebuilt, keep the last published preview usable.
				if !entry.Preview && (snapshot.RequestedAt > 0 || snapshot.BuiltAt < day+billingDaySeconds) {
					entry.Status = "stale"
				}
				report.AsOf = max(report.AsOf, min(snapshot.BuiltAt, day+billingDaySeconds-1))

				if entry.Status == "ready" {
					var totals BillingDailyPilotCell
					if err := common.Unmarshal(snapshot.Totals, &totals); err != nil {
						return err
					}
					report.Total.add(totals)
					start, end := 0, snapshot.Cells
					if page > 0 {
						start, end = max(start, pageFirst-seenCells), min(end, pageLast-seenCells)
					}
					seenCells += snapshot.Cells
					if seenCells > billingStatementLimit {
						return ErrBillingReadLimit
					}
					if start < end {
						if page > 0 {
							if err := tx.Select("data").First(&snapshot, "day_start = ?", day).Error; err != nil {
								return err
							}
						}
						var items []BillingDailyPilotCell
						if err := common.Unmarshal(snapshot.Data, &items); err != nil {
							return err
						}
						if len(items) != snapshot.Cells {
							return ErrBillingDailyPilotMismatch
						}
						report.Items = append(report.Items, items[start:end]...)
					}
					fmt.Fprintf(version, "%d:%d:%d:%d;", day, snapshot.BuiltAt, snapshot.Records, snapshot.LastID)
				}
			}
			complete = complete && entry.Status == "ready"
			report.Days = append(report.Days, entry)
		}
		report.Next = page > 0 && seenCells > pageLast
		if complete {
			report.Version = fmt.Sprintf("%x", version.Sum(nil))
		}
		return nil
	})
	return report, err
}
