package model

import (
	"context"

	"github.com/QuantumNous/new-api/common"
	"gorm.io/gorm"
)

func currentOrganizationMemberships(db *gorm.DB) *gorm.DB {
	return db.Model(&OrganizationMember{}).
		Joins("JOIN organizations ON organizations.id = organization_members.organization_id").
		Where("organization_members.left_at = 0")
}

func filterUsersByOrganization(tx, users *gorm.DB, organizationID int) *gorm.DB {
	membership := currentOrganizationMemberships(tx).Select("1").
		Where("organization_members.user_id = users.id")
	if organizationID == 0 {
		return users.Where("NOT EXISTS (?)", membership)
	}
	return users.Where("EXISTS (?)", membership.Where("organization_members.organization_id = ?", organizationID))
}

// CurrentOrganizationNames returns memberships for one page of users. Disabling
// an organization does not end its memberships.
func CurrentOrganizationNames(ctx context.Context, users []*User) (map[int]string, error) {
	if len(users) == 0 {
		return nil, nil
	}
	ids := make([]int, len(users))
	for i, user := range users {
		ids[i] = user.Id
	}
	var rows []struct {
		UserID int
		Name   string
	}
	err := currentOrganizationMemberships(DB.WithContext(ctx)).
		Select("organization_members.user_id, organizations.name").
		Where("organization_members.user_id IN ?", ids).
		Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	names := make(map[int]string, len(rows))
	for _, row := range rows {
		if _, exists := names[row.UserID]; exists {
			return nil, common.NewMessage("A user belongs to multiple organizations. Check the current memberships.")
		}
		names[row.UserID] = row.Name
	}
	return names, nil
}
