package model

import (
	"context"
	"errors"

	"github.com/QuantumNous/new-api/common"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Both the old single-group migration and the existing version 1 path
// AutoMigrate the asset model. Leave old token IDs NULL until explicitly
// assigned and publish version 2 only after its column and index exist.
func migrateSeedanceAssetChannels(db *gorm.DB) error {
	if err := migrateSeedanceAssetChannelsV1(db); err != nil {
		return err
	}
	m := db.Migrator()
	table := db.NamingStrategy.TableName("SeedanceAsset")
	if !m.HasColumn(&SeedanceAsset{}, "TokenID") || !m.HasIndex(&SeedanceAsset{}, db.NamingStrategy.IndexName(table, "asset_owner")) {
		return errors.New("Seedance asset ownership migration is incomplete")
	}
	return db.Clauses(clause.OnConflict{DoNothing: true}).Create(&SeedanceAssetSchemaVersion{Version: 2}).Error
}

// SeedanceAssetOwner is the authenticated downstream identity. A missing
// token never grants account-wide access, including to pre-migration rows.
type SeedanceAssetOwner struct {
	UserID  int
	TokenID int
}

func (owner SeedanceAssetOwner) Valid() bool {
	return owner.UserID > 0 && owner.TokenID > 0
}

func (owner SeedanceAssetOwner) assetQuery(ctx context.Context, publicID string) (*gorm.DB, error) {
	if !owner.Valid() {
		return nil, gorm.ErrRecordNotFound
	}
	return seedanceUserAsset(DB.WithContext(ctx).Where("token_id = ?", owner.TokenID), owner.UserID, publicID)
}

// GetDashboardSeedanceAsset is reserved for the user's management session.
func GetDashboardSeedanceAsset(ctx context.Context, userID int, publicID string) (*SeedanceAsset, error) {
	query, err := seedanceUserAsset(DB.WithContext(ctx), userID, publicID)
	if err != nil {
		return nil, err
	}
	return readSeedanceAsset(query)
}

// MutateDashboardSeedanceAsset shares the API's lease and deletion protocol.
func MutateDashboardSeedanceAsset(ctx context.Context, userID int, publicID string, apply func(context.Context, *SeedanceAsset) error, remove bool) (*SeedanceAsset, error) {
	query, err := seedanceUserAsset(DB.WithContext(ctx), userID, publicID)
	if err != nil {
		return nil, err
	}
	return mutateSeedanceAsset(ctx, query, apply, remove)
}

// BindLegacySeedanceAsset assigns an unbound asset once. Lock the destination
// token until the conditional write commits so it cannot be revoked mid-bind.
func BindLegacySeedanceAsset(ctx context.Context, userID int, publicID string, tokenID int) error {
	if userID <= 0 || tokenID <= 0 {
		return gorm.ErrRecordNotFound
	}
	return seedanceGroupTransaction(DB.WithContext(ctx), func(tx *gorm.DB) error {
		query, err := seedanceUserAsset(tx, userID, publicID)
		if err != nil {
			return err
		}
		var token Token
		err = lockForUpdate(tx).Select("id", "expired_time").
			Where("id = ? AND user_id = ? AND status = ?", tokenID, userID, common.TokenStatusEnabled).
			Where("unlimited_quota = ? OR remain_quota > 0", true).First(&token).Error
		if err != nil {
			return err
		}
		if token.ExpiredTime != -1 && token.ExpiredTime < common.GetTimestamp() {
			return gorm.ErrRecordNotFound
		}
		result := query.Session(&gorm.Session{}).
			Where("token_id IS NULL AND operation = ? AND operation_owner = ? AND operation_until = 0", "", "").
			UpdateColumn("token_id", tokenID)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 1 {
			return nil
		}
		if err := query.Select("id").Where("operation <> ?", "deleted").First(&SeedanceAsset{}).Error; err != nil {
			return err
		}
		return ErrSeedanceAssetConflict
	})
}
