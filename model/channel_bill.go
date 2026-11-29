package model

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

const ChannelBillPageSize = 20

type ChannelBillScope struct {
	From      int64
	Until     int64
	ChannelID *int
}

type ChannelBillTotals struct {
	Quota          int64  `json:"-"`
	Amount         string `json:"amount"`
	Records        int64  `json:"records"`
	Prompt         int64  `json:"prompt_tokens"`
	Completion     int64  `json:"completion_tokens"`
	CostUSD        string `json:"-"`
	CostKnown      int64  `json:"cost_known,omitempty"`
	CostEvidence   int64  `json:"cost_evidence,omitempty"`
	CostReconciled string `json:"cost_reconciled_usd,omitempty"`
	CostReported   string `json:"cost_reported_usd,omitempty"`
	CostEstimated  string `json:"cost_estimated_usd,omitempty"`
}

type ChannelBillRow struct {
	ChannelBillTotals
	ChannelID int    `json:"channel_id"`
	Channel   string `json:"channel"`
	Model     string `json:"model"`
}

type ChannelBillEntry struct {
	Key int64 `json:"key"`
	At  int64 `json:"at"`
	ChannelBillRow
	Request   string           `json:"request_id"`
	Upstream  string           `json:"upstream_request_id"`
	AttemptID string           `json:"attempt_id,omitempty"`
	Outcome   string           `json:"outcome,omitempty"`
	ActorID   int              `json:"actor_id,omitempty"`
	Trigger   string           `json:"trigger,omitempty"`
	TaskID    string           `json:"task_id,omitempty"`
	Cost      *ChannelBillCost `json:"cost,omitempty"`
}

type ChannelBill struct {
	From          int64              `json:"from"`
	Until         int64              `json:"until"`
	AsOf          int64              `json:"as_of"`
	Limited       bool               `json:"limited"`
	Pending       bool               `json:"pending"`
	DispatchSince int64              `json:"dispatch_since,omitempty"`
	Version       string             `json:"version"`
	Totals        ChannelBillTotals  `json:"totals"`
	Groups        []ChannelBillRow   `json:"groups"`
	Entries       []ChannelBillEntry `json:"entries"`
	More          bool               `json:"more"`
}

type ChannelBillRead struct {
	AfterAt    int64
	AfterID    int64
	BatchLimit int
	Tests      bool
	Calls      bool
	View       string
	Page       int
	Model      *string
	Request    string
	Begin      func(*ChannelBill) error
	Emit       func(ChannelBillEntry) error
}

func channelBillLogs(logs *gorm.DB, scope ChannelBillScope) *gorm.DB {
	filters := TokenBillFilters{Perspective: TokenBillPerspectiveUpstream, StartTimestamp: scope.From, EndTimestamp: scope.Until}
	if scope.ChannelID != nil {
		if *scope.ChannelID == 0 {
			return applyTokenBillFilters(logs.Model(&Log{}), filters).Where("(channel_id = 0 OR channel_id IS NULL)")
		}
		filters.ChannelId, filters.ChannelIdSet = *scope.ChannelID, true
	}
	return applyTokenBillFilters(logs.Model(&Log{}), filters)
}

func channelBillUnit() (decimal.Decimal, error) {
	unit := common.QuotaPerUnit
	if unit <= 0 || math.IsNaN(unit) || math.IsInf(unit, 0) {
		return decimal.Zero, fmt.Errorf("invalid USD quota conversion")
	}
	return decimal.NewFromFloat(unit), nil
}

func channelBillAmount(quota int64, unit decimal.Decimal) string {
	return decimal.NewFromInt(quota).DivRound(unit, 8).String()
}

type channelBillChannels struct {
	names   map[int]string
	created map[int]int64
	status  map[int]int
}

func readChannelBillChannels(main *gorm.DB) (channelBillChannels, error) {
	var channels []Channel
	if err := main.Select("id", "name", "created_time", "status").Find(&channels).Error; err != nil {
		return channelBillChannels{}, err
	}
	result := channelBillChannels{names: make(map[int]string, len(channels)), created: make(map[int]int64, len(channels)), status: make(map[int]int, len(channels))}
	for _, channel := range channels {
		result.names[channel.Id] = channel.Name
		result.created[channel.Id] = channel.CreatedTime
		result.status[channel.Id] = channel.Status
	}
	return result, nil
}

func channelBillCoverage(main *gorm.DB, now int64, wholeDays bool) (int64, error) {
	var retention OrganizationInvoiceLogRetention
	if err := main.Where("id = ?", 1).Limit(1).Find(&retention).Error; err != nil {
		return 0, err
	}
	if common.UsingLogDatabase(common.DatabaseTypeClickHouse) {
		if days := clickHouseLogTTLDays(); days > 0 {
			boundary := time.Unix(now, 0).UTC().AddDate(0, 0, -days)
			if wholeDays {
				// The reader advertises only complete Beijing days and keeps
				// the published version stable throughout the same day.
				boundary = BillingCalendarDay(boundary).AddDate(0, 0, 1)
			}
			retention.ClearedBefore = max(retention.ClearedBefore, boundary.Unix())
		}
	}
	return retention.ClearedBefore, nil
}

func (total *ChannelBillTotals) add(entry ChannelBillTotals) error {
	var err error
	total.Quota, err = addOrganizationInvoiceSignedQuota(total.Quota, entry.Quota)
	if err != nil {
		return err
	}
	total.Prompt, err = addOrganizationInvoiceSignedQuota(total.Prompt, entry.Prompt)
	if err != nil {
		return err
	}
	total.Completion, err = addOrganizationInvoiceSignedQuota(total.Completion, entry.Completion)
	total.Records += entry.Records
	if err != nil || entry.CostEvidence == 0 {
		return err
	}
	return total.addCost(entry)
}

func compareChannelBillGroups(a, b ChannelBillRow) int {
	if a.Quota > b.Quota {
		return -1
	}
	if a.Quota < b.Quota {
		return 1
	}
	if a.ChannelID < b.ChannelID {
		return -1
	}
	if a.ChannelID > b.ChannelID {
		return 1
	}
	return strings.Compare(a.Model, b.Model)
}
