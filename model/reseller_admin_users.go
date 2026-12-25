package model

import (
	"strconv"

	"github.com/QuantumNous/new-api/common"
	"gorm.io/gorm"
)

type ResellerAdminUserFilter struct {
	Kind           string
	AgentID        int
	OrganizationID *int // nil includes everyone, zero selects users without a current organization.
	Keyword        string
	Group          string
	Role           string
	Status         string
}

// QueryResellerAdministrativeUsers combines account and membership filters
// before counting and paginating the administrative user list.
func QueryResellerAdministrativeUsers(filter ResellerAdminUserFilter, page *common.PageInfo, order UserSortOptions) ([]*User, int64, error) {
	if filter.Kind != "" && filter.Kind != "ordinary" && filter.Kind != "agent" && filter.Kind != "agent_customer" || filter.AgentID < 0 {
		return nil, 0, ErrResellerInvalid
	}
	var users []*User
	var total int64
	err := DB.Transaction(func(tx *gorm.DB) error {
		query := tx.Unscoped().Model(&User{})
		if filter.Kind == "ordinary" {
			query = query.Where("(reseller_kind IS NULL OR reseller_kind = ?)", "")
		} else if filter.Kind != "" {
			query = query.Where("reseller_kind = ?", filter.Kind)
		}
		if filter.AgentID > 0 {
			query = query.Where("id IN (?)", tx.Model(&ResellerIdentity{}).Select("user_id").Where("agent_user_id = ? AND kind = ?", filter.AgentID, "agent_customer"))
		}
		if filter.OrganizationID != nil {
			query = filterUsersByOrganization(tx, query, *filter.OrganizationID)
		}
		if filter.Keyword != "" {
			pattern := "%" + filter.Keyword + "%"
			if id, err := strconv.Atoi(filter.Keyword); err == nil {
				query = query.Where("id = ? OR username LIKE ? OR email LIKE ? OR display_name LIKE ?", id, pattern, pattern, pattern)
			} else {
				query = query.Where("username LIKE ? OR email LIKE ? OR display_name LIKE ?", pattern, pattern, pattern)
			}
		}
		if filter.Group != "" {
			query = query.Where(map[string]any{"group": filter.Group})
		}
		if filter.Role != "" {
			role, err := strconv.Atoi(filter.Role)
			if err != nil {
				return ErrResellerInvalid
			}
			query = query.Where("role = ?", role)
		}
		if filter.Status != "" {
			status, err := strconv.Atoi(filter.Status)
			if err != nil {
				return ErrResellerInvalid
			}
			if status == -1 {
				query = query.Where("deleted_at IS NOT NULL")
			} else {
				query = query.Where("deleted_at IS NULL AND status = ?", status)
			}
		}
		if err := query.Count(&total).Error; err != nil {
			return err
		}
		return order.Apply(query).Omit("password", "access_token").Offset(page.GetStartIdx()).Limit(page.GetPageSize()).Find(&users).Error
	})
	return users, total, err
}
