package model

import (
	"cmp"
	"context"
	"slices"
	"time"

	"github.com/QuantumNous/new-api/common"
	"gorm.io/gorm"
)

const channelBillHistoryPageSize = 6

type ChannelBillOption struct {
	ID       int    `json:"id"`
	Name     string `json:"name"`
	Disabled bool   `json:"disabled"`
	Deleted  bool   `json:"deleted"`
}

type ChannelBillMonth struct {
	From    int64             `json:"from"`
	Until   int64             `json:"until"`
	Limited bool              `json:"limited"`
	Pending bool              `json:"pending"`
	Totals  ChannelBillTotals `json:"totals"`
}

type ChannelBillHistory struct {
	Items []ChannelBillMonth `json:"items"`
	More  bool               `json:"more"`
}

func ReadPublishedChannelBillCatalog(ctx context.Context) ([]ChannelBillOption, error) {
	var result []ChannelBillOption
	err := WithBillingStatementMainRead(ctx, func(tx *gorm.DB) error {
		channels, err := readChannelBillChannels(tx)
		if err != nil {
			return err
		}
		var history []ChannelBillCatalogEntry
		if err := tx.Find(&history).Error; err != nil {
			return err
		}
		result = make([]ChannelBillOption, 0, len(channels.names)+len(history))
		for id, name := range channels.names {
			result = append(result, ChannelBillOption{ID: id, Name: name, Disabled: channels.status[id] != common.ChannelStatusEnabled})
		}
		for _, channel := range history {
			if _, found := channels.names[channel.ChannelID]; !found {
				result = append(result, ChannelBillOption{ID: channel.ChannelID, Name: channel.Name, Deleted: channel.ChannelID > 0})
			}
		}
		slices.SortFunc(result, func(a, b ChannelBillOption) int { return cmp.Compare(b.ID, a.ID) })
		return nil
	})
	return result, err
}

func ReadPublishedChannelBillHistory(ctx context.Context, channelID *int, page int, source string) (*ChannelBillHistory, error) {
	now := time.Now().In(BillingDailyPilotZone)
	current := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location())
	earliest := current.Unix()
	if err := WithBillingStatementMainRead(ctx, func(tx *gorm.DB) error {
		query := tx.Model(&ChannelBillCatalogEntry{})
		if channelID != nil {
			query = query.Where("channel_id = ?", *channelID)
		}
		var first int64
		if err := query.Select("COALESCE(MIN(first_at),0)").Scan(&first).Error; err != nil {
			return err
		}
		if first > 0 {
			earliest = min(earliest, first)
		}
		channels, err := readChannelBillChannels(tx)
		if err != nil {
			return err
		}
		for id, created := range channels.created {
			if (channelID == nil || *channelID == id) && created > 0 {
				earliest = min(earliest, created)
			}
		}
		return nil
	}); err != nil {
		return nil, err
	}
	history := &ChannelBillHistory{Items: []ChannelBillMonth{}}
	until := current.AddDate(0, -(page-1)*channelBillHistoryPageSize, 0)
	for range channelBillHistoryPageSize {
		if until.Unix() <= earliest {
			break
		}
		from := until.AddDate(0, -1, 0)
		bill, err := ReadPublishedChannelBill(ctx, ChannelBillScope{From: from.Unix(), Until: until.Unix(), ChannelID: channelID}, "", ChannelBillRead{Tests: source == "tests", Calls: source == "calls"})
		if err != nil {
			return nil, err
		}
		history.Items = append(history.Items, ChannelBillMonth{From: from.Unix(), Until: until.Unix(), Limited: bill.Limited, Pending: bill.Pending, Totals: bill.Totals})
		until = from
	}
	history.More = until.Unix() > earliest
	return history, nil
}
