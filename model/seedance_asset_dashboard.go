package model

import (
	"context"
	"errors"
	"math"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"gorm.io/gorm"
)

var ErrSeedanceAssetSchemaPending = errors.New("Seedance asset schema is not initialized")

func SharedSeedanceAccount(ctx context.Context, userID int) (bool, error) {
	var count int64
	err := DB.WithContext(ctx).Model(&VantageAccountBinding{}).
		Where("user_id = ? AND account_type = ?", userID, VantageAccountTypeEnterprise).Count(&count).Error
	return count != 0, err
}

type SeedanceDashboardKey struct {
	ID      int    `json:"id"`
	Name    string `json:"name"`
	Enabled bool   `json:"enabled"`
}

func SeedanceTokenEnabled(token *Token) bool {
	return token.Status == common.TokenStatusEnabled && !token.DeletedAt.Valid &&
		(token.ExpiredTime == -1 || token.ExpiredTime >= common.GetTimestamp()) &&
		(token.UnlimitedQuota || token.RemainQuota > 0)
}

// Only ever project non-secret key metadata. A missing key is distinct from
// an asset with no recorded creator before the ownership migration.
func SeedanceDashboardKeys(ctx context.Context, userID int, ids []int) ([]SeedanceDashboardKey, error) {
	db := DB.WithContext(ctx).Where("user_id = ?", userID)
	if ids != nil {
		db = db.Where("id IN ?", ids)
	}
	var tokens []Token
	err := db.Select("id", "name", "status", "expired_time", "remain_quota", "unlimited_quota").
		Order("id DESC").Find(&tokens).Error
	if err != nil {
		return nil, err
	}
	keys := make([]SeedanceDashboardKey, 0, len(tokens))
	for i := range tokens {
		token := &tokens[i]
		keys = append(keys, SeedanceDashboardKey{ID: token.Id, Name: token.Name, Enabled: SeedanceTokenEnabled(token)})
	}
	return keys, nil
}

type SeedanceDashboardFilter struct {
	Page       int    `form:"p,default=1"`
	PageSize   int    `form:"page_size,default=20"`
	Keyword    string `form:"keyword"`
	AssetType  string `form:"asset_type"`
	Status     string `form:"status"`
	Start      int64  `form:"start_timestamp"`
	End        int64  `form:"end_timestamp"`
	TokenID    int    `form:"-"`
	Unbound    bool   `form:"-"`
	DeletedKey bool   `form:"-"`
}

func (f SeedanceDashboardFilter) Valid() bool {
	return f.Page > 0 && f.PageSize > 0 && f.PageSize <= 100 && f.Page <= math.MaxInt/f.PageSize &&
		len(f.Keyword) <= 256 && f.Start >= 0 && f.End >= 0 && (f.End == 0 || f.Start <= f.End) &&
		(f.Status == "" || ValidSeedanceAssetStatus(f.Status)) && (f.AssetType == "" || ValidSeedanceAssetType(f.AssetType))
}

func ListDashboardSeedanceAssets(ctx context.Context, userID int, f SeedanceDashboardFilter) ([]SeedanceAsset, int64, error) {
	if userID <= 0 || !f.Valid() {
		return nil, 0, gorm.ErrInvalidData
	}
	query := DB.WithContext(ctx).Model(&SeedanceAsset{}).
		Where("user_id = ? AND operation IN ?", userID, []string{"", "update"})
	switch {
	case f.Unbound:
		query = query.Where("token_id IS NULL")
	case f.DeletedKey:
		live := DB.WithContext(ctx).Model(&Token{}).Select("id").Where("user_id = ?", userID)
		query = query.Where("token_id IS NOT NULL AND token_id NOT IN (?)", live)
	case f.TokenID > 0:
		query = query.Where("token_id = ?", f.TokenID)
	}
	if f.AssetType != "" {
		query = query.Where("asset_type = ?", f.AssetType)
	}
	if f.Status != "" {
		query = query.Where("status = ?", f.Status)
	}
	if f.Start > 0 {
		query = query.Where("created_at >= ?", f.Start)
	}
	if f.End > 0 {
		query = query.Where("created_at <= ?", f.End)
	}
	if keyword := strings.TrimSpace(f.Keyword); keyword != "" {
		pattern := "%" + strings.NewReplacer("!", "!!", "%", "!%", "_", "!_").Replace(keyword) + "%"
		query = query.Where("(name LIKE ? ESCAPE '!' OR public_id LIKE ? ESCAPE '!')", pattern, pattern)
	}
	var total int64
	if err := query.Count(&total).Error; err != nil {
		// An existing site can have working tokens before its primary has
		// initialized assets. Check only on failure, never cache this state.
		m := DB.WithContext(ctx).Migrator()
		if !m.HasTable(&SeedanceAsset{}) && m.HasTable(&Token{}) {
			return nil, 0, ErrSeedanceAssetSchemaPending
		}
		return nil, 0, err
	}
	var assets []SeedanceAsset
	err := query.Order("id DESC").Limit(f.PageSize).Offset((f.Page - 1) * f.PageSize).Find(&assets).Error
	return assets, total, err
}
