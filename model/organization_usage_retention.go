package model

import (
	"github.com/QuantumNous/new-api/common"
	"gorm.io/gorm"
)

func organizationUsageRetentionBoundary(tx *gorm.DB, now int64) (int64, error) {
	var state OrganizationInvoiceLogRetention
	if tx.Migrator().HasTable(&state) {
		if err := tx.Where("id = ?", 1).Limit(1).Find(&state).Error; err != nil {
			return 0, err
		}
	}
	if common.UsingLogDatabase(common.DatabaseTypeClickHouse) {
		if days := int64(clickHouseLogTTLDays()); days > 0 && days <= now/86400 {
			state.ClearedBefore = max(state.ClearedBefore, now-days*86400)
		}
	}
	return state.ClearedBefore, nil
}

// Once the source has been removed, keep one published payload per authorized
// scope and period. A newer published calculation replaces an older fallback.
func organizationUsageUnrecoverablePublishedIDs(tx *gorm.DB, orgID int, now int64) ([]int64, error) {
	cleared, err := organizationUsageRetentionBoundary(tx, now)
	if err != nil || cleared == 0 {
		return nil, err
	}
	var published []OrganizationUsageSnapshot
	if err := tx.Select("id", "range_start", "range_end", "scope_hash").
		Where("organization_id = ? AND range_start < ? AND payload_generation > 0", orgID, cleared).
		Order("version DESC, id DESC").Find(&published).Error; err != nil {
		return nil, err
	}
	type identity struct {
		from, until int64
		scope       string
	}
	seen := make(map[identity]struct{})
	ids := make([]int64, 0, len(published))
	for _, row := range published {
		key := identity{row.RangeStart, row.RangeEnd, row.ScopeHash}
		if _, exists := seen[key]; !exists {
			seen[key] = struct{}{}
			ids = append(ids, row.Id)
		}
	}
	return ids, nil
}
