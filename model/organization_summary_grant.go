package model

import (
	"errors"
	"fmt"
	"slices"

	"github.com/QuantumNous/new-api/common"
	"gorm.io/gorm"
)

const OrganizationSummaryScope = "organization_billing_summary:read"

var ErrOrganizationSummaryGrant = errors.New("organization summary authorization is unavailable")

// The stored scope includes the membership identity. A new membership in the
// same organization must never reactivate a grant from an earlier membership.
type OrganizationSummaryGrant struct {
	OrganizationID int
	scope          string
}

func OrganizationSummaryBinding(db *gorm.DB, userID int) (OrganizationSummaryGrant, error) {
	if db == nil {
		return OrganizationSummaryGrant{}, ErrOrganizationSummaryGrant
	}
	var members []OrganizationMember
	err := db.Session(&gorm.Session{}).Select("id", "role", "organization_id").Where("user_id = ? AND left_at = 0", userID).Limit(2).Find(&members).Error
	if err != nil {
		return OrganizationSummaryGrant{}, err
	}
	if len(members) != 1 || members[0].Role != OrganizationRoleAdmin {
		return OrganizationSummaryGrant{}, gorm.ErrRecordNotFound
	}
	member := members[0]
	var org Organization
	if err := db.Session(&gorm.Session{}).Select("id").Where("status = ?", OrganizationStatusEnabled).First(&org, member.OrganizationId).Error; err != nil {
		return OrganizationSummaryGrant{}, err
	}
	return OrganizationSummaryGrant{OrganizationID: org.Id, scope: fmt.Sprintf("%s@%d/%d", OrganizationSummaryScope, org.Id, member.Id)}, nil
}

func (token *UserAccessToken) HasOrganizationSummaryBinding(binding OrganizationSummaryGrant) bool {
	var stored []string
	return binding.scope != "" && common.UnmarshalJsonStr(token.Scopes, &stored) == nil && slices.Contains(stored, binding.scope)
}

func (token *UserAccessToken) bindOrganizationSummary(tx *gorm.DB) error {
	scopes := token.GetScopes()
	index := slices.Index(scopes, OrganizationSummaryScope)
	if index < 0 {
		return nil
	}
	binding, err := OrganizationSummaryBinding(lockForUpdate(tx), token.UserId)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return ErrOrganizationSummaryGrant
	}
	if err != nil {
		return err
	}
	scopes[index] = binding.scope
	return token.SetScopes(scopes)
}

func (token *UserAccessToken) updateOrganizationSummary(userID, id int, name string) error {
	return DB.Transaction(func(tx *gorm.DB) error {
		token.UserId = userID
		binding, err := OrganizationSummaryBinding(lockForUpdate(tx), userID)
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrOrganizationSummaryGrant
		}
		if err != nil {
			return err
		}
		var previous UserAccessToken
		if err := lockForUpdate(tx).Where("user_id = ?", userID).First(&previous, id).Error; err != nil {
			return err
		}
		if slices.Contains(previous.GetScopes(), OrganizationSummaryScope) && !previous.HasOrganizationSummaryBinding(binding) {
			return ErrOrganizationSummaryGrant
		}
		scopes := token.GetScopes()
		scopes[slices.Index(scopes, OrganizationSummaryScope)] = binding.scope
		if err := token.SetScopes(scopes); err != nil {
			return err
		}
		return tx.Model(&previous).Updates(map[string]any{"name": name, "scopes": token.Scopes}).Error
	})
}

func revokeOrganizationSummary(tx *gorm.DB, userID int) error {
	var tokens []UserAccessToken
	if err := lockForUpdate(tx).Where("user_id = ?", userID).Find(&tokens).Error; err != nil {
		return err
	}
	for _, token := range tokens {
		scopes := token.GetScopes()
		if !slices.Contains(scopes, OrganizationSummaryScope) {
			continue
		}
		if err := token.SetScopes(slices.DeleteFunc(scopes, func(s string) bool { return s == OrganizationSummaryScope })); err != nil {
			return err
		}
		if err := tx.Model(&token).Update("scopes", token.Scopes).Error; err != nil {
			return err
		}
	}
	return nil
}
