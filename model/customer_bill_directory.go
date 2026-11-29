package model

import (
	"context"
	"math"
	"strconv"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"gorm.io/gorm"
)

const customerBillDirectoryPageSize = 12

type CustomerBillCustomer struct {
	ID          int                           `json:"id"`
	Username    string                        `json:"username"`
	DisplayName string                        `json:"display_name"`
	Disabled    bool                          `json:"disabled"`
	Deleted     bool                          `json:"deleted"`
	Kind        string                        `json:"kind"`
	Amounts     *CustomerBillDirectoryAmounts `json:"amounts,omitempty"`
}

type CustomerBillDirectory struct {
	Items        []CustomerBillCustomer `json:"items"`
	Total        int64                  `json:"total"`
	NextBeforeID int                    `json:"next_before_id,omitempty"`
	NextRank     *int                   `json:"next_rank,omitempty"`
}

func customerBillCustomers(db *gorm.DB) *gorm.DB {
	// Preserve historical accounts and exclude agent identities even when a
	// legacy user row has no reseller kind.
	agents := db.Model(&ResellerIdentity{}).Select("user_id").Where("kind = ?", "agent")
	return db.Unscoped().Model(&User{}).Where("role = ?", common.RoleCommonUser).
		Where("(reseller_kind IS NULL OR reseller_kind IN ?)", []string{"", "agent_customer"}).
		Where("id NOT IN (?)", agents)
}

var customerBillSearchEscape = strings.NewReplacer("!", "!!", "%", "!%", "_", "!_")

const customerBillDirectoryRank = "CASE WHEN bill_identity.kind = 'agent' THEN 1 WHEN users.reseller_kind = 'agent_customer' OR bill_identity.kind = 'agent_customer' THEN 2 ELSE 0 END"

func ReadCustomerBillDirectory(ctx context.Context, keyword string, beforeID int, beforeRank *int) (*CustomerBillDirectory, error) {
	return readCustomerBillDirectory(ctx, keyword, beforeID, beforeRank, 0, customerBillDirectoryPageSize, true)
}

func ReadCustomerBillDirectoryPage(ctx context.Context, keyword string, page, pageSize int) (*CustomerBillDirectory, error) {
	if page < 1 || pageSize < 1 || pageSize > 100 || page-1 > math.MaxInt/pageSize {
		return nil, ErrResellerInvalid
	}
	return readCustomerBillDirectory(ctx, keyword, 0, nil, (page-1)*pageSize, pageSize, false)
}

func readCustomerBillDirectory(ctx context.Context, keyword string, beforeID int, beforeRank *int, offset, pageSize int, cursor bool) (*CustomerBillDirectory, error) {
	keyword = strings.TrimSpace(keyword)
	if beforeID < 0 || len(keyword) > 256 || (beforeRank != nil && (beforeID == 0 || *beforeRank < 0 || *beforeRank > 2)) {
		return nil, ErrResellerInvalid
	}
	page := &CustomerBillDirectory{Items: []CustomerBillCustomer{}}
	err := WithBillingStatementMainRead(ctx, func(db *gorm.DB) error {
		base := db.Unscoped().Model(&User{}).
			Joins("LEFT JOIN reseller_identities AS bill_identity ON bill_identity.user_id = users.id").
			Where("users.role = ?", common.RoleCommonUser).
			Where("(bill_identity.kind = ? OR users.reseller_kind IS NULL OR users.reseller_kind IN ?)", "agent", []string{"", "agent_customer"})
		query := base.Session(&gorm.Session{})
		if keyword != "" {
			pattern := "%" + customerBillSearchEscape.Replace(keyword) + "%"
			const nameMatch = "LOWER(username) LIKE LOWER(?) ESCAPE '!' OR LOWER(display_name) LIKE LOWER(?) ESCAPE '!'"
			number, hasPrefix := strings.CutPrefix(keyword, "#")
			id, err := strconv.Atoi(number)
			switch {
			case err == nil && id > 0 && hasPrefix:
				query = query.Where("users.id = ?", id)
			case err == nil && id > 0:
				query = query.Where("(users.id = ? OR "+nameMatch+")", id, pattern, pattern)
			default:
				query = query.Where("("+nameMatch+")", pattern, pattern)
			}
		}
		if err := query.Count(&page.Total).Error; err != nil {
			return err
		}
		if int64(offset) >= page.Total {
			return nil
		}
		if beforeID > 0 {
			rank := 0
			if beforeRank != nil {
				rank = *beforeRank
			} else if err := base.Session(&gorm.Session{}).Where("users.id = ?", beforeID).
				Select(customerBillDirectoryRank).Scan(&rank).Error; err != nil {
				return err
			}
			query = query.Where("("+customerBillDirectoryRank+" > ? OR ("+customerBillDirectoryRank+" = ? AND users.id < ?))", rank, rank, beforeID)
		}
		var users []struct {
			User
			BillRank int
		}
		limit := pageSize
		if cursor {
			limit++
		}
		if err := query.Select("users.id, users.username, users.display_name, users.status, users.deleted_at, " + customerBillDirectoryRank + " AS bill_rank").
			Order("bill_rank ASC, users.id DESC").Offset(offset).Limit(limit).Find(&users).Error; err != nil {
			return err
		}
		if len(users) > pageSize {
			users = users[:pageSize]
			page.NextBeforeID = users[len(users)-1].Id
			page.NextRank = &users[len(users)-1].BillRank
		}
		for _, user := range users {
			page.Items = append(page.Items, CustomerBillCustomer{
				ID: user.Id, Username: user.Username, DisplayName: user.DisplayName,
				Disabled: user.Status == common.UserStatusDisabled, Deleted: user.DeletedAt.Valid,
				Kind: [3]string{"direct", "agent", "agent_customer"}[user.BillRank],
			})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return page, nil
}
