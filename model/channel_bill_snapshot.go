package model

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

var ErrChannelBillVersionChanged = errors.New("channel bill version changed")

// ChannelBillDay points to a complete generation. The worker's staging
// generation is invisible until the final, conditional publication.
type ChannelBillDay struct {
	Day                      int64  `gorm:"column:day_start;primaryKey;autoIncrement:false"`
	Generation               string `gorm:"size:36;not null"`
	Digest                   string `gorm:"size:64;not null"`
	Until                    int64  `gorm:"column:covered_until"`
	QuotaPerUSD              string `gorm:"size:64"`
	ConsumptionGeneration    string `gorm:"size:36"`
	ConsumptionDigest        string `gorm:"size:64"`
	StagingConsumptionDigest string `gorm:"size:64"`
	ConsumptionDirtyAt       int64
	CheckedAt                int64
	Limited                  bool
	Staging                  string `gorm:"size:36;not null"`
	StagingDigest            string `gorm:"size:64;not null"`
	StagingUntil             int64
	StagingNext              int64
	RetryAt                  int64
	DirtyAt                  int64
	StagingStarted           int64
	StagingVerify            bool
}

type ChannelBillRetiredSnapshot struct {
	Generation string `gorm:"size:36;primaryKey"`
}

type ChannelBillSnapshotEntry struct {
	ID           int64  `gorm:"primaryKey;index:idx_channel_bill_entry_order,priority:3"`
	Generation   string `gorm:"size:36;not null;index:idx_channel_bill_entry_order,priority:1"`
	At           int64  `gorm:"column:occurred_at;index:idx_channel_bill_entry_time;index:idx_channel_bill_entry_order,priority:2"`
	ChannelID    int
	Model        string `gorm:"size:512"`
	Request      string `gorm:"size:64;index:idx_channel_bill_request"`
	Upstream     string `gorm:"size:128;index:idx_channel_bill_upstream"`
	Quota        int64
	Prompt       int64
	Completion   int64
	Test         bool
	Dispatch     bool
	AttemptID    string `gorm:"size:36"`
	Outcome      string `gorm:"size:32"`
	ActorID      int
	Trigger      string `gorm:"column:trigger_kind;size:24"`
	TaskID       string `gorm:"size:64"`
	CostEvidence string `gorm:"type:text"`
}

type ChannelBillSnapshotGroup struct {
	ID             int64  `gorm:"primaryKey"`
	Generation     string `gorm:"size:36;not null;index:idx_channel_bill_group_generation"`
	ChannelID      int
	Model          string `gorm:"size:512"`
	Quota          int64
	Records        int64
	Prompt         int64
	Completion     int64
	Test           bool
	Dispatch       bool
	CostUSD        string `gorm:"size:96"`
	CostKnown      int64
	CostEvidence   int64
	CostReconciled string `gorm:"size:96"`
	CostReported   string `gorm:"size:96"`
	CostEstimated  string `gorm:"size:96"`
}

type ChannelBillCatalogEntry struct {
	ChannelID int `gorm:"primaryKey;autoIncrement:false"`
	FirstAt   int64
	Name      string
}

type channelBillSnapshotKey struct {
	channel int
	model   string
}

func channelBillSnapshotDays(tx *gorm.DB, from, until int64) ([]ChannelBillDay, error) {
	var days []ChannelBillDay
	start := BillingCalendarDay(time.Unix(from, 0)).Unix()
	err := tx.Where("day_start >= ? AND day_start < ? AND generation <> ''", start, until).Order("day_start").Find(&days).Error
	return days, err
}

// ReadPublishedChannelBill pins the same daily generations for every view and
// file. Snapshot misses and expired versions never switch to a live log scan.
func ReadPublishedChannelBill(ctx context.Context, scope ChannelBillScope, expected string, read ChannelBillRead) (*ChannelBill, error) {
	bill := &ChannelBill{From: scope.From, Until: scope.Until, Groups: []ChannelBillRow{}, Entries: []ChannelBillEntry{}}
	err := WithBillingStatementMainRead(ctx, func(tx *gorm.DB) error {
		days, err := channelBillSnapshotDays(tx, scope.From, scope.Until)
		if err != nil {
			return err
		}
		now := common.GetTimestamp()
		if read.Calls {
			if err := tx.Model(&ChannelBillAttempt{}).Select("COALESCE(MIN(occurred_at),0)").Scan(&bill.DispatchSince).Error; err != nil {
				return err
			}
		}
		cleared, err := channelBillCoverage(tx, now, true)
		if err != nil {
			return err
		}
		units := make(map[string]decimal.Decimal, len(days))
		generations := make([]string, 0, len(days))
		next := BillingCalendarDay(time.Unix(scope.From, 0)).Unix()
		today := BillingCalendarDay(time.Unix(now, 0)).Unix()
		bill.Limited = !common.LogConsumeEnabled || scope.From < cleared
		retainedFrom := scope.From
		if !read.Tests && !read.Calls {
			retainedFrom = max(scope.From, cleared)
		}
		if retainedFrom >= scope.Until {
			bill.AsOf = scope.Until - 1
			if expected != "" {
				return ErrChannelBillVersionChanged
			}
			return nil
		}
		scope.From = retainedFrom
		next = BillingCalendarDay(time.Unix(scope.From, 0)).Unix()
		bill.AsOf = 0
		edges := make([]string, 0, 2)
		full := make([]string, 0, len(days))
		for _, day := range days {
			if day.Day+billingDaySeconds <= scope.From {
				continue
			}
			generation, dirtyAt := day.Generation, day.DirtyAt
			if !read.Tests && !read.Calls {
				generation, dirtyAt = day.ConsumptionGeneration, day.ConsumptionDirtyAt
				unit, err := decimal.NewFromString(day.QuotaPerUSD)
				if generation == "" || err != nil || !unit.IsPositive() {
					bill.Pending = true
					continue
				}
				units[generation] = unit
			}
			if dirtyAt > 0 || day.Day != next || (day.Day < today && day.Until < min(scope.Until, day.Day+billingDaySeconds)) {
				bill.Pending = true
			}
			bill.Limited = bill.Limited || day.Limited
			next = day.Day + billingDaySeconds
			if day.Day >= scope.From && day.Until <= scope.Until {
				full = append(full, generation)
			} else {
				edges = append(edges, generation)
			}
			generations = append(generations, generation)
			bill.AsOf = max(bill.AsOf, min(day.Until, scope.Until)-1)
		}
		bill.Pending = bill.Pending || next < scope.Until
		if expected != "" && bill.Pending {
			return ErrChannelBillVersionChanged
		}
		if len(generations) == 0 {
			if expected != "" {
				return ErrChannelBillVersionChanged
			}
			return nil
		}
		// Current-month requests use the same cutoff on each read, even when
		// the requested range extends beyond the latest published preview.
		if !bill.Pending {
			bill.Until = bill.AsOf + 1
		}
		channels, err := readPublishedChannelBillNames(tx)
		if err != nil {
			return err
		}
		payload, err := common.Marshal([]any{bill.From, scope.From, bill.Until, scope.ChannelID, read.Tests, read.Calls, units, bill.Limited, generations, channels})
		if err != nil {
			return err
		}
		if !bill.Pending {
			bill.Version = fmt.Sprintf("channel-v4-%x", sha256.Sum256(payload))
		}
		if expected != "" && expected != bill.Version {
			return ErrChannelBillVersionChanged
		}
		if err := bill.readSnapshotTotals(tx, scope, full, edges, channels, units, read); err != nil {
			return err
		}
		if read.View == "entries" {
			if read.Begin != nil {
				if err := read.Begin(bill); err != nil {
					return err
				}
			}
			return bill.readSnapshotEntries(tx, scope, generations, channels, units, read)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return bill, nil
}

func readPublishedChannelBillNames(tx *gorm.DB) (map[int]string, error) {
	channels, err := readChannelBillChannels(tx)
	if err != nil {
		return nil, err
	}
	var prior []ChannelBillCatalogEntry
	if err := tx.Find(&prior).Error; err != nil {
		return nil, err
	}
	for _, channel := range prior {
		if _, exists := channels.names[channel.ChannelID]; !exists {
			channels.names[channel.ChannelID] = channel.Name
		}
	}
	return channels.names, nil
}

func (bill *ChannelBill) readSnapshotTotals(tx *gorm.DB, scope ChannelBillScope, full, edges []string, names map[int]string, units map[string]decimal.Decimal, read ChannelBillRead) error {
	var rows []ChannelBillSnapshotGroup
	if len(full) > 0 {
		query := tx.Where("generation IN ?", full)
		if scope.ChannelID != nil {
			query = query.Where("channel_id = ?", *scope.ChannelID)
		}
		if err := query.Find(&rows).Error; err != nil {
			return err
		}
	}
	if len(edges) > 0 {
		// Only non-calendar legacy links read the bounded edge slices.
		query := tx.Model(&ChannelBillSnapshotEntry{}).Where("generation IN ? AND occurred_at >= ? AND occurred_at < ?", edges, scope.From, scope.Until)
		if scope.ChannelID != nil {
			query = query.Where("channel_id = ?", *scope.ChannelID)
		}
		var entries []ChannelBillSnapshotEntry
		if err := query.Find(&entries).Error; err != nil {
			return err
		}
		edgeRows, err := groupChannelBillSnapshotEntries(entries)
		if err != nil {
			return err
		}
		rows = append(rows, edgeRows...)
	}
	groups := make(map[channelBillSnapshotKey]*ChannelBillRow)
	groupAmounts := make(map[channelBillSnapshotKey]decimal.Decimal)
	totalAmount := decimal.Zero
	for _, row := range rows {
		if !read.includes(row.Test, row.Dispatch) {
			continue
		}
		value := ChannelBillTotals{Quota: row.Quota, Records: row.Records, Prompt: row.Prompt, Completion: row.Completion, CostUSD: row.CostUSD, CostKnown: row.CostKnown, CostEvidence: row.CostEvidence, CostReconciled: row.CostReconciled, CostReported: row.CostReported, CostEstimated: row.CostEstimated}
		if err := bill.Totals.add(value); err != nil {
			return err
		}
		amount := decimal.Zero
		if !read.Tests && !read.Calls {
			amount = decimal.NewFromInt(row.Quota).DivRound(units[row.Generation], 18)
			totalAmount = totalAmount.Add(amount)
		}
		if read.View != "groups" {
			continue
		}
		key := channelBillSnapshotKey{channel: row.ChannelID}
		if scope.ChannelID != nil {
			key.model = row.Model
		}
		group := groups[key]
		if group == nil {
			group = &ChannelBillRow{ChannelID: key.channel, Channel: names[key.channel], Model: key.model}
			groups[key] = group
		}
		groupAmounts[key] = groupAmounts[key].Add(amount)
		if err := group.ChannelBillTotals.add(value); err != nil {
			return err
		}
	}
	if !read.Tests && !read.Calls {
		bill.Totals.Amount = totalAmount.Round(8).String()
	} else {
		bill.Totals.Amount = bill.Totals.CostUSD
	}
	for key, group := range groups {
		group.Amount = group.CostUSD
		if !read.Tests && !read.Calls {
			group.Amount = groupAmounts[key].Round(8).String()
		}
		bill.Groups = append(bill.Groups, *group)
	}
	slices.SortFunc(bill.Groups, compareChannelBillGroups)
	if read.View == "groups" && read.Page > 0 {
		from := int(min(int64(read.Page-1)*ChannelBillPageSize, int64(len(bill.Groups))))
		to := min(from+ChannelBillPageSize, len(bill.Groups))
		bill.More = to < len(bill.Groups)
		bill.Groups = bill.Groups[from:to]
	}
	return nil
}

func (bill *ChannelBill) readSnapshotEntries(tx *gorm.DB, scope ChannelBillScope, generations []string, names map[int]string, units map[string]decimal.Decimal, read ChannelBillRead) error {
	query := tx.Model(&ChannelBillSnapshotEntry{}).Where("generation IN ? AND occurred_at >= ? AND occurred_at < ? ", generations, scope.From, scope.Until)
	if read.Calls {
		query = query.Where("dispatch = ?", true)
	} else if read.Tests {
		query = query.Where("test = ?", true)
	} else {
		query = query.Where("test = ? AND dispatch = ?", false, false)
	}
	if scope.ChannelID != nil {
		query = query.Where("channel_id = ?", *scope.ChannelID)
	}
	if read.Model != nil {
		if common.UsingMainDatabase(common.DatabaseTypeMySQL) {
			query = query.Where("BINARY model = ?", *read.Model)
		} else {
			query = query.Where("model = ?", *read.Model)
		}
	}
	if read.Request != "" {
		query = query.Where("(request = ? OR upstream = ?)", read.Request, read.Request)
		if common.UsingMainDatabase(common.DatabaseTypeMySQL) {
			query = query.Where("(BINARY request = ? OR BINARY upstream = ?)", read.Request, read.Request)
		}
	}
	if read.AfterID > 0 {
		query = query.Where("(occurred_at < ? OR (occurred_at = ? AND id < ?))", read.AfterAt, read.AfterAt, read.AfterID)
	}
	if read.BatchLimit > 0 {
		query = query.Limit(read.BatchLimit)
	}
	query = query.Select("id, generation, occurred_at, channel_id, model, request, upstream, quota, prompt, completion, attempt_id, outcome, COALESCE(cost_evidence, ''), COALESCE(actor_id, 0), COALESCE(trigger_kind, ''), COALESCE(task_id, '')").Order("occurred_at DESC, id DESC")
	if read.Emit == nil {
		query = query.Offset((max(1, read.Page) - 1) * ChannelBillPageSize).Limit(ChannelBillPageSize + 1)
	}
	rows, err := query.Rows()
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		if read.Emit == nil && len(bill.Entries) == ChannelBillPageSize {
			bill.More = true
			break
		}
		var row ChannelBillSnapshotEntry
		if err := rows.Scan(&row.ID, &row.Generation, &row.At, &row.ChannelID, &row.Model, &row.Request, &row.Upstream, &row.Quota, &row.Prompt, &row.Completion, &row.AttemptID, &row.Outcome, &row.CostEvidence, &row.ActorID, &row.Trigger, &row.TaskID); err != nil {
			return err
		}
		entry := ChannelBillEntry{Key: row.ID, At: row.At, Request: row.Request, Upstream: row.Upstream, AttemptID: row.AttemptID, Outcome: row.Outcome, ActorID: row.ActorID, Trigger: row.Trigger, TaskID: row.TaskID,
			ChannelBillRow: ChannelBillRow{ChannelID: row.ChannelID, Channel: names[row.ChannelID], Model: row.Model,
				ChannelBillTotals: ChannelBillTotals{Quota: row.Quota, Records: 1, Prompt: row.Prompt, Completion: row.Completion}}}
		if !read.Tests && !read.Calls {
			entry.Amount = channelBillAmount(row.Quota, units[row.Generation])
		}
		if read.Tests || read.Calls {
			entry.Amount = ""
			if row.CostEvidence != "" {
				var cost ChannelBillCost
				if err := common.UnmarshalJsonStr(row.CostEvidence, &cost); err != nil {
					return err
				}
				entry.Cost = &cost
				entry.Amount = cost.USD
			}
		}
		if read.Emit != nil {
			if err := read.Emit(entry); err != nil {
				return err
			}
		} else {
			bill.Entries = append(bill.Entries, entry)
		}
	}
	return rows.Err()
}

func (read ChannelBillRead) includes(test, dispatch bool) bool {
	if read.Calls {
		return dispatch
	}
	if read.Tests {
		return test
	}
	return !test && !dispatch
}
