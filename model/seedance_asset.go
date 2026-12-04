package model

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"math"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var (
	ErrSeedanceAssetConflict          = errors.New("Seedance asset or library operation conflicts with its current state")
	ErrSeedanceAssetDeleteUnconfirmed = errors.New("Seedance asset deletion is unconfirmed")
)

// A fixed primary key binds the whole installation to one account and project.
// Channel keys can rotate independently; no credentials are stored here.
type SeedanceAssetLibrary struct {
	ID        uint   `gorm:"primaryKey;autoIncrement:false" json:"-"`
	ChannelID int    `gorm:"not null" json:"channel_id"`
	Project   string `gorm:"size:191;not null" json:"project"`
	GroupID   string `gorm:"size:255;not null" json:"-"`
}

func GetSeedanceAssetLibrary(ctx context.Context) (*SeedanceAssetLibrary, error) {
	var library SeedanceAssetLibrary
	err := DB.WithContext(ctx).First(&library, 1).Error
	return &library, err
}

func ConfigureSeedanceAssetLibrary(ctx context.Context, channelID int, project string) (*SeedanceAssetLibrary, error) {
	project = strings.TrimSpace(project)
	if channelID <= 0 || project == "" || len(project) > 191 {
		return nil, errors.New("invalid Seedance asset library account or project")
	}
	library := SeedanceAssetLibrary{ID: 1, ChannelID: channelID, Project: project}
	if err := DB.WithContext(ctx).Clauses(clause.OnConflict{DoNothing: true}).Create(&library).Error; err != nil {
		return nil, err
	}
	current, err := GetSeedanceAssetLibrary(ctx)
	if err != nil {
		return nil, err
	}
	if current.ChannelID != channelID || current.Project != project {
		return nil, ErrSeedanceAssetConflict
	}
	return current, nil
}

// BindSeedanceAssetGroup publishes the provider's idempotently created group.
// Concurrent initializers must agree on its ID before any assets can be used.
func BindSeedanceAssetGroup(ctx context.Context, channelID int, project, groupID string) (*SeedanceAssetLibrary, error) {
	groupID = strings.TrimSpace(groupID)
	if groupID == "" || len(groupID) > 255 {
		return nil, errors.New("invalid Seedance asset group ID")
	}
	current, err := GetSeedanceAssetLibrary(ctx)
	if err != nil {
		return nil, err
	}
	if current.ChannelID != channelID || current.Project != project {
		return nil, ErrSeedanceAssetConflict
	}
	if current.GroupID == "" {
		err = DB.WithContext(ctx).Model(&SeedanceAssetLibrary{}).Where("id = ? AND group_id = ?", 1, "").Update("group_id", groupID).Error
		if err != nil {
			return nil, err
		}
		current, err = GetSeedanceAssetLibrary(ctx)
		if err != nil {
			return nil, err
		}
	}
	if current.GroupID != groupID {
		return nil, ErrSeedanceAssetConflict
	}
	return current, nil
}

type SeedanceAsset struct {
	ID         int64  `gorm:"primaryKey" json:"-"`
	PublicID   string `gorm:"size:36;uniqueIndex;not null" json:"id"`
	UserID     int    `gorm:"index;not null" json:"-"`
	UpstreamID string `gorm:"size:255;not null" json:"-"`
	// Use provider ID bytes for identity across database collations and keep
	// the unique index within the key length supported by older MySQL setups.
	UpstreamHash   string `gorm:"size:64;uniqueIndex;not null" json:"-"`
	Name           string `gorm:"type:text;not null" json:"name"`
	AssetType      string `gorm:"size:16;not null" json:"asset_type"`
	Status         string `gorm:"size:16;not null" json:"status"`
	Operation      string `gorm:"size:8;not null" json:"-"`
	OperationOwner string `gorm:"size:32;not null" json:"-"`
	OperationUntil int64  `gorm:"not null" json:"-"`
	CreatedAt      int64  `json:"created_at"`
	UpdatedAt      int64  `json:"updated_at"`
}

func ValidSeedanceAssetStatus(status string) bool {
	return status == "Processing" || status == "Active" || status == "Failed"
}

func ValidSeedanceAssetType(assetType string) bool {
	return assetType == "Image" || assetType == "Video" || assetType == "Audio"
}

func CreateSeedanceAsset(ctx context.Context, userID int, upstreamID, name, assetType, status string) (*SeedanceAsset, error) {
	if userID <= 0 || strings.TrimSpace(upstreamID) == "" || len(upstreamID) > 255 || !ValidSeedanceAssetType(assetType) || !ValidSeedanceAssetStatus(status) {
		return nil, errors.New("invalid Seedance asset")
	}
	library, err := GetSeedanceAssetLibrary(ctx)
	if err != nil {
		return nil, err
	}
	if library.GroupID == "" {
		return nil, ErrSeedanceAssetConflict
	}
	digest := sha256.Sum256([]byte(upstreamID))
	asset := SeedanceAsset{PublicID: "ast_" + common.GetUUID(), UserID: userID, UpstreamID: upstreamID, UpstreamHash: hex.EncodeToString(digest[:]), Name: name, AssetType: assetType, Status: status}
	db := DB.WithContext(ctx)
	if err = db.Clauses(clause.OnConflict{DoNothing: true}).Create(&asset).Error; err != nil {
		return nil, err
	}
	// A retry can observe an insert previously committed for the same owner.
	// Compare the stored identity even on MySQL DSNs using clientFoundRows.
	var existing SeedanceAsset
	if err = db.Where("upstream_hash = ?", asset.UpstreamHash).First(&existing).Error; err != nil {
		return nil, err
	}
	if existing.UserID != userID || existing.UpstreamID != upstreamID || (existing.Operation != "" && existing.Operation != "update") {
		return nil, ErrSeedanceAssetConflict
	}
	return &existing, nil
}

func seedanceAssetOwner(ctx context.Context, userID int, publicID string) (*gorm.DB, error) {
	suffix, ok := strings.CutPrefix(publicID, "ast_")
	if userID <= 0 || !ok || len(suffix) != 32 || strings.Trim(suffix, "0123456789abcdef") != "" {
		return nil, gorm.ErrRecordNotFound
	}
	return DB.WithContext(ctx).Model(&SeedanceAsset{}).Where("user_id = ? AND public_id = ?", userID, publicID), nil
}

func GetSeedanceAsset(ctx context.Context, userID int, publicID string) (*SeedanceAsset, error) {
	query, err := seedanceAssetOwner(ctx, userID, publicID)
	if err != nil {
		return nil, err
	}
	var asset SeedanceAsset
	if err = query.Where("operation IN ?", []string{"", "update"}).First(&asset).Error; err != nil {
		return nil, err
	}
	return &asset, nil
}

func ListSeedanceAssets(ctx context.Context, userID, pageNum, pageSize int, status string) ([]SeedanceAsset, int64, error) {
	if userID <= 0 || pageNum < 1 || pageSize < 1 || pageSize > 20 || pageNum-1 > math.MaxInt/pageSize || (status != "" && !ValidSeedanceAssetStatus(status)) {
		return nil, 0, errors.New("invalid Seedance asset list parameters")
	}
	query := DB.WithContext(ctx).Model(&SeedanceAsset{}).Where("user_id = ? AND operation IN ?", userID, []string{"", "update"})
	if status != "" {
		query = query.Where("status = ?", status)
	}
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var assets []SeedanceAsset
	err := query.Order("id DESC").Offset((pageNum - 1) * pageSize).Limit(pageSize).Find(&assets).Error
	return assets, total, err
}

// MutateSeedanceAsset serializes provider updates across gateway processes
// without holding a database transaction during HTTP. The provider call gets
// a shorter deadline than the lease. An abandoned delete can only be retried
// as a delete; new video references cannot see it. In-flight video tasks keep
// their independent upstream lifecycle and billing.
func MutateSeedanceAsset(ctx context.Context, userID int, publicID string, apply func(context.Context, *SeedanceAsset) error, remove bool) (*SeedanceAsset, error) {
	query, err := seedanceAssetOwner(ctx, userID, publicID)
	if err != nil {
		return nil, err
	}
	if apply == nil {
		return nil, errors.New("missing Seedance asset operation")
	}
	owner := common.GetUUID()
	claim := query.Session(&gorm.Session{}).Where("operation_until <= ?", time.Now().Unix())
	lease := map[string]any{"operation_owner": owner, "operation_until": time.Now().Add(2 * time.Minute).Unix(), "operation": "update"}
	if remove {
		claim = claim.Where("operation <> ?", "deleted")
		// A process may have died after DeleteAsset succeeded. A later failed
		// retry cannot restore visibility until the outcome has been confirmed.
		lease["operation"] = gorm.Expr("CASE WHEN operation IN (?, ?) THEN ? ELSE ? END", "delete", "verify", "verify", "delete")
	} else {
		claim = claim.Where("operation IN ?", []string{"", "update"})
	}
	result := claim.UpdateColumns(lease)
	if result.Error != nil {
		return nil, result.Error
	}
	if result.RowsAffected == 0 {
		var existing SeedanceAsset
		if err := query.First(&existing).Error; err != nil {
			return nil, err
		}
		if existing.Operation == "deleted" || ((existing.Operation == "delete" || existing.Operation == "verify") && !remove) {
			return nil, gorm.ErrRecordNotFound
		}
		return nil, ErrSeedanceAssetConflict
	}
	var asset SeedanceAsset
	if err := query.Session(&gorm.Session{}).Where("operation_owner = ?", owner).First(&asset).Error; err != nil {
		return nil, err
	}
	callCtx, cancel := context.WithTimeout(ctx, time.Minute)
	retryingDelete := asset.Operation == "verify"
	callErr := apply(callCtx, &asset)
	cancel()
	// Persist the confirmed provider result even when the client disconnects.
	saveCtx, saveCancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer saveCancel()
	owned := DB.WithContext(saveCtx).Model(&SeedanceAsset{}).Where("public_id = ? AND user_id = ? AND operation_owner = ?", publicID, userID, owner)
	updates := map[string]any{"operation": "", "operation_owner": "", "operation_until": 0}
	if remove && callErr == nil {
		// Keep the owner/ID reservation: a late CreateAsset response must
		// never resurrect a deleted resource or transfer it to another user.
		updates["operation"] = "deleted"
		updates["updated_at"] = time.Now().Unix()
	} else {
		if remove && (retryingDelete || errors.Is(callErr, ErrSeedanceAssetDeleteUnconfirmed) || errors.Is(callErr, context.Canceled) || errors.Is(callErr, context.DeadlineExceeded)) {
			updates["operation"] = "verify"
		}
		if callErr == nil && (!ValidSeedanceAssetStatus(asset.Status) || !ValidSeedanceAssetType(asset.AssetType)) {
			callErr = errors.New("invalid Seedance asset status or type")
		}
		if callErr == nil {
			asset.UpdatedAt = time.Now().Unix()
			updates["name"], updates["status"], updates["asset_type"], updates["updated_at"] = asset.Name, asset.Status, asset.AssetType, asset.UpdatedAt
		}
	}
	result = owned.UpdateColumns(updates)
	if result.Error != nil {
		return nil, errors.Join(callErr, result.Error)
	}
	if result.RowsAffected != 1 {
		return nil, errors.Join(callErr, ErrSeedanceAssetConflict)
	}
	if callErr != nil {
		return nil, callErr
	}
	asset.Operation, asset.OperationOwner, asset.OperationUntil = "", "", 0
	return &asset, nil
}
