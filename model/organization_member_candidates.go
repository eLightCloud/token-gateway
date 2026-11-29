package model

import (
	"strconv"
	"strings"

	"github.com/QuantumNous/new-api/common"
)

type OrganizationMemberCandidate struct {
	ID          int    `json:"id"`
	Username    string `json:"username"`
	DisplayName string `json:"display_name"`
}

// SearchOrganizationMemberCandidates lets an organization manager look up an
// account they already know without listing the platform's user directory.
func SearchOrganizationMemberCandidates(keyword string) ([]OrganizationMemberCandidate, error) {
	candidates := make([]OrganizationMemberCandidate, 0)
	keyword = strings.TrimSpace(keyword)
	if keyword == "" || len(keyword) > 80 {
		return candidates, nil
	}
	query := DB.Model(&User{}).Select("id", "username", "display_name").
		Where("status = ? AND role = ?", common.UserStatusEnabled, common.RoleCommonUser).
		Where("(reseller_kind IS NULL OR reseller_kind = ?)", "").
		Where("NOT EXISTS (?)", DB.Model(&OrganizationMember{}).Select("1").
			Where("organization_members.user_id = users.id AND left_at = 0"))
	if id, err := strconv.Atoi(keyword); err == nil && id > 0 {
		query = query.Where("(username = ? OR id = ?)", keyword, id)
	} else {
		query = query.Where("username = ?", keyword)
	}
	err := query.Order("id").Find(&candidates).Error
	return candidates, err
}
