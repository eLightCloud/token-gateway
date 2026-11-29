package model

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"math/bits"
	"slices"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

// The raw-log readers below provide a test comparison for the published path.
func withChannelBillRead(ctx context.Context, read func(main, logs *gorm.DB) error) error {
	return WithBillingStatementMainRead(ctx, func(main *gorm.DB) error {
		if DB == LOG_DB {
			return read(main, main)
		}
		if common.UsingLogDatabase(common.DatabaseTypeClickHouse) {
			return read(main, LOG_DB.WithContext(ctx))
		}
		return withBillingStatementRead(ctx, LOG_DB, common.LogDatabaseType(), func(logs *gorm.DB) error {
			return read(main, logs)
		})
	})
}

func ReadChannelBill(ctx context.Context, scope ChannelBillScope, asOf int64, read ChannelBillRead) (*ChannelBill, error) {
	unit, err := channelBillUnit()
	if err != nil {
		return nil, err
	}
	bill := &ChannelBill{From: scope.From, Until: scope.Until, AsOf: asOf, Groups: []ChannelBillRow{}, Entries: []ChannelBillEntry{}}
	err = withChannelBillRead(ctx, func(main, logs *gorm.DB) error {
		cleared, err := channelBillCoverage(main, common.GetTimestamp(), false)
		if err != nil {
			return err
		}
		bill.Limited = !common.LogConsumeEnabled || scope.From < cleared
		channels, err := readChannelBillChannels(main)
		if err != nil {
			return err
		}
		return bill.scan(channelBillLogs(logs, scope), scope, read, channels.names, unit)
	})
	if err != nil {
		return nil, err
	}
	return bill, nil
}

func (bill *ChannelBill) scan(query *gorm.DB, scope ChannelBillScope, read ChannelBillRead, names map[int]string, unit decimal.Decimal) error {
	query = query.Select("created_at, COALESCE(channel_id,0), COALESCE(model_name,''), COALESCE(request_id,''), COALESCE(upstream_request_id,''), COALESCE(quota,0), COALESCE(prompt_tokens,0), COALESCE(completion_tokens,0)")
	if read.View == "entries" {
		// ClickHouse may store repeated zero IDs. All visible fields break
		// remaining ties so navigation has a stable order.
		query = query.Order(tokenBillOrder() + ", channel_id DESC, model_name DESC, upstream_request_id DESC, quota DESC, prompt_tokens DESC, completion_tokens DESC")
	}
	rows, err := query.Rows()
	if err != nil {
		return err
	}
	defer rows.Close()

	type groupKey struct {
		id    int
		model string
	}
	groups := make(map[groupKey]*ChannelBillRow)
	var fingerprint [4]uint64
	var matches int64
	start := int64(max(read.Page-1, 0)) * ChannelBillPageSize
	for rows.Next() {
		entry := ChannelBillEntry{}
		if err := rows.Scan(&entry.At, &entry.ChannelID, &entry.Model, &entry.Request, &entry.Upstream, &entry.Quota, &entry.Prompt, &entry.Completion); err != nil {
			return err
		}
		entry.Records = 1
		entry.Channel = names[entry.ChannelID]
		payload, err := common.Marshal([]any{entry, entry.Quota})
		if err != nil {
			return err
		}
		digest := sha256.Sum256(payload)
		var carry uint64
		for i := range fingerprint {
			fingerprint[i], carry = bits.Add64(fingerprint[i], binary.LittleEndian.Uint64(digest[i*8:]), carry)
		}
		if err := bill.Totals.add(entry.ChannelBillTotals); err != nil {
			return err
		}
		switch read.View {
		case "groups":
			key := groupKey{id: entry.ChannelID}
			if scope.ChannelID != nil {
				key.model = entry.Model
			}
			group := groups[key]
			if group == nil {
				group = &ChannelBillRow{ChannelID: key.id, Channel: entry.Channel, Model: key.model}
				groups[key] = group
			}
			if err := group.ChannelBillTotals.add(entry.ChannelBillTotals); err != nil {
				return err
			}
		case "entries":
			if read.Model != nil && entry.Model != *read.Model || read.Request != "" && entry.Request != read.Request && entry.Upstream != read.Request {
				continue
			}
			entry.Key = matches + 1
			if read.Emit != nil || matches >= start && matches < start+ChannelBillPageSize {
				entry.Amount = channelBillAmount(entry.Quota, unit)
				if read.Emit != nil {
					if err := read.Emit(entry); err != nil {
						return err
					}
				} else {
					bill.Entries = append(bill.Entries, entry)
				}
			}
			matches++
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	bill.Totals.Amount = channelBillAmount(bill.Totals.Quota, unit)
	if read.View == "groups" {
		for _, group := range groups {
			group.Amount = channelBillAmount(group.Quota, unit)
			bill.Groups = append(bill.Groups, *group)
		}
		slices.SortFunc(bill.Groups, compareChannelBillGroups)
		if read.Page > 0 {
			from := min(start, int64(len(bill.Groups)))
			until := min(from+ChannelBillPageSize, int64(len(bill.Groups)))
			bill.More = until < int64(len(bill.Groups))
			bill.Groups = bill.Groups[from:until]
		}
	}
	if read.View == "entries" {
		bill.More = matches > start+ChannelBillPageSize
	}
	manifest, err := common.Marshal([]any{scope, bill.AsOf, unit.String(), bill.Limited, bill.Totals.Records, fingerprint})
	if err != nil {
		return err
	}
	bill.Version = fmt.Sprintf("channel-v1-%x", sha256.Sum256(manifest))
	return nil
}

func ReadChannelBillCatalog(ctx context.Context) ([]ChannelBillOption, error) {
	result := []ChannelBillOption{}
	err := withChannelBillRead(ctx, func(main, logs *gorm.DB) error {
		channels, err := readChannelBillChannels(main)
		if err != nil {
			return err
		}
		var recorded []int
		if err := logs.Model(&Log{}).Where("type = ?", LogTypeConsume).Distinct("COALESCE(channel_id,0)").Pluck("COALESCE(channel_id,0)", &recorded).Error; err != nil {
			return err
		}
		for id, name := range channels.names {
			result = append(result, ChannelBillOption{ID: id, Name: name, Disabled: channels.status[id] != common.ChannelStatusEnabled})
		}
		for _, id := range recorded {
			if _, exists := channels.names[id]; !exists {
				result = append(result, ChannelBillOption{ID: id, Deleted: id > 0})
			}
		}
		slices.SortFunc(result, func(a, b ChannelBillOption) int {
			switch {
			case a.ID < b.ID:
				return 1
			case a.ID > b.ID:
				return -1
			default:
				return 0
			}
		})
		return nil
	})
	return result, err
}

func ReadChannelBillHistory(ctx context.Context, channelID *int, page int) (*ChannelBillHistory, error) {
	unit, err := channelBillUnit()
	if err != nil {
		return nil, err
	}
	history := &ChannelBillHistory{Items: []ChannelBillMonth{}}
	err = withChannelBillRead(ctx, func(main, logs *gorm.DB) error {
		now := common.GetTimestamp()
		cleared, err := channelBillCoverage(main, now, false)
		if err != nil {
			return err
		}
		channels, err := readChannelBillChannels(main)
		if err != nil {
			return err
		}
		instant := time.Unix(now, 0).In(organizationInvoiceLocation)
		current := time.Date(instant.Year(), instant.Month(), 1, 0, 0, 0, 0, instant.Location())
		scope := ChannelBillScope{From: 1, Until: current.Unix(), ChannelID: channelID}
		var recorded int64
		if err := channelBillLogs(logs, scope).Select("COALESCE(MIN(created_at),0)").Scan(&recorded).Error; err != nil {
			return err
		}
		earliest := current.Unix()
		if recorded > 0 {
			earliest = min(earliest, recorded)
		}
		for id, created := range channels.created {
			if (channelID == nil || id == *channelID) && created > 0 {
				earliest = min(earliest, created)
			}
		}
		until := current.AddDate(0, -(page-1)*channelBillHistoryPageSize, 0)
		for range channelBillHistoryPageSize {
			from := until.AddDate(0, -1, 0)
			if until.Unix() <= earliest {
				break
			}
			scope.From, scope.Until = from.Unix(), until.Unix()
			month := ChannelBillMonth{From: scope.From, Until: scope.Until, Limited: !common.LogConsumeEnabled || scope.From < cleared}
			if err := channelBillLogs(logs, scope).Select("COUNT(*) AS records, COALESCE(SUM(quota),0) AS quota, COALESCE(SUM(prompt_tokens),0) AS prompt, COALESCE(SUM(completion_tokens),0) AS completion").Scan(&month.Totals).Error; err != nil {
				return err
			}
			month.Totals.Amount = channelBillAmount(month.Totals.Quota, unit)
			history.Items = append(history.Items, month)
			until = from
		}
		history.More = until.Unix() > earliest
		return nil
	})
	if err != nil {
		return nil, err
	}
	return history, nil
}
