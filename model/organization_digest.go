package model

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

type OrganizationDigestAmounts struct {
	TodayTokens                       int64
	TodayQuota, WeekQuota, MonthQuota decimal.Decimal // consume-log quota units
	Balance                           decimal.Decimal // wallet quota units, including negative balances
}

func (a *OrganizationDigestAmounts) add(b OrganizationDigestAmounts) {
	a.TodayTokens += b.TodayTokens
	a.TodayQuota = a.TodayQuota.Add(b.TodayQuota)
	a.WeekQuota = a.WeekQuota.Add(b.WeekQuota)
	a.MonthQuota = a.MonthQuota.Add(b.MonthQuota)
	a.Balance = a.Balance.Add(b.Balance)
}

type OrganizationDigestMember struct {
	Name    string
	Current bool
	OrganizationDigestAmounts
}

type OrganizationDigestGroup struct {
	Name    string
	Members []OrganizationDigestMember
	OrganizationDigestAmounts
}

type OrganizationDigest struct {
	At      time.Time
	Groups  []OrganizationDigestGroup
	Partial bool
	OrganizationDigestAmounts
}

// ReadOrganizationDigest attributes consumption to billing membership windows.
// Wallets belong to users, so only current memberships contribute a balance.
func ReadOrganizationDigest(ctx context.Context, at time.Time) (*OrganizationDigest, error) {
	if err := validateOrganizationInvoiceQuotaUnit(); err != nil {
		return nil, err
	}
	at = at.In(common.BeijingBillingLocation)
	day := time.Date(at.Year(), at.Month(), at.Day(), 0, 0, 0, 0, at.Location())
	week := day.AddDate(0, 0, -(int(day.Weekday())+6)%7).Unix()
	month := day.AddDate(0, 0, 1-day.Day()).Unix()
	tile := organizationUsageTile{start: min(week, month), end: at.Unix() + 1}
	report := &OrganizationDigest{At: at}
	err := withBillingStatementSources(ctx, BillingStatementFilter{}, func(main, logs *gorm.DB) error {
		cleared, err := organizationUsageRetentionBoundary(main, at.Unix())
		if err != nil {
			return err
		}
		report.Partial = !common.LogConsumeEnabled || cleared > tile.start
		var orgs []Organization
		if err := main.Select("id", "name").Order("id").Find(&orgs).Error; err != nil {
			return err
		}
		for _, org := range orgs {
			group, err := readOrganizationDigestGroup(main, logs, org, tile, day.Unix(), week, month)
			if err != nil {
				return err
			}
			report.Groups = append(report.Groups, group)
			report.OrganizationDigestAmounts.add(group.OrganizationDigestAmounts)
		}
		return nil
	})
	return report, err
}

func readOrganizationDigestGroup(main, logs *gorm.DB, org Organization, tile organizationUsageTile, day, week, month int64) (OrganizationDigestGroup, error) {
	group := OrganizationDigestGroup{Name: org.Name}
	var records []struct {
		OrganizationMember
		AccountName string
		Wallet      int64
		AccountID   int
	}
	err := main.Model(&OrganizationMember{}).
		Select("organization_members.*, users.username AS account_name, users.quota AS wallet, users.id AS account_id").
		Joins("LEFT JOIN users ON users.id = organization_members.user_id AND users.deleted_at IS NULL").
		Where("organization_id = ? AND (left_at = 0 OR left_at > ?)", org.Id, tile.start).
		Order("user_id, joined_at").Find(&records).Error
	if err != nil {
		return group, err
	}
	windows := make([]OrganizationMember, 0, len(records))
	byUser := make(map[int]int)
	for _, r := range records {
		start, end := organizationUsageMemberWindow(r.OrganizationMember, tile)
		current := r.JoinedAt < tile.end && (r.LeftAt == 0 || r.LeftAt >= tile.end)
		if start >= end && !current {
			continue
		}
		idx, exists := byUser[r.UserId]
		if !exists {
			idx = len(group.Members)
			byUser[r.UserId] = idx
			group.Members = append(group.Members, OrganizationDigestMember{Name: cmp.Or(r.AccountName, fmt.Sprintf("#%d", r.UserId))})
		}
		if current && r.AccountID != 0 {
			group.Members[idx].Current = true
			group.Members[idx].Balance = decimal.NewFromInt(r.Wallet)
		}
		if start < end {
			windows = append(windows, r.OrganizationMember)
		}
	}
	for batch := range slices.Chunk(windows, organizationUsageMemberBatchSize) {
		var rows []struct {
			UserID                            int
			Inputs, Outputs                   int64
			TodayQuota, WeekQuota, MonthQuota decimal.Decimal
		}
		query := excludeLegacyBillingDiagnostics(logs.Model(&Log{})).Where("type = ?", LogTypeConsume)
		err := applyOrganizationUsageMemberWindows(query, batch, tile).
			Select(`user_id,
				COALESCE(SUM(CASE WHEN created_at >= ? THEN prompt_tokens END), 0) AS inputs,
				COALESCE(SUM(CASE WHEN created_at >= ? THEN completion_tokens END), 0) AS outputs,
				COALESCE(SUM(CASE WHEN created_at >= ? THEN quota END), 0) AS today_quota,
				COALESCE(SUM(CASE WHEN created_at >= ? THEN quota END), 0) AS week_quota,
				COALESCE(SUM(CASE WHEN created_at >= ? THEN quota END), 0) AS month_quota`, day, day, day, week, month).
			Group("user_id").Scan(&rows).Error
		if err != nil {
			return group, err
		}
		for _, row := range rows {
			member := &group.Members[byUser[row.UserID]]
			member.add(OrganizationDigestAmounts{
				TodayTokens: row.Inputs + row.Outputs,
				TodayQuota:  row.TodayQuota, WeekQuota: row.WeekQuota, MonthQuota: row.MonthQuota,
			})
		}
	}
	for _, member := range group.Members {
		group.OrganizationDigestAmounts.add(member.OrganizationDigestAmounts)
	}
	return group, nil
}
