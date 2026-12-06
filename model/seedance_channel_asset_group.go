package model

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// A nil PhysicalKey is an unclaimed group. All supported databases permit
// multiple NULLs in its unique index. Credentials are never persisted here.
type SeedanceChannelAssetGroup struct {
	ChannelID          int     `gorm:"primaryKey;autoIncrement:false" json:"channel_id"`
	Project            string  `gorm:"size:191;not null" json:"-"`
	GroupID            string  `gorm:"size:255;not null" json:"-"`
	ResourceDomain     string  `gorm:"size:191;not null" json:"-"`
	PhysicalKey        *string `gorm:"size:64;uniqueIndex" json:"-"`
	State              string  `gorm:"size:24;not null" json:"state"`
	VerifiedVersion    string  `gorm:"size:64;not null" json:"-"`
	LastAttemptVersion string  `gorm:"size:64;not null" json:"-"`
	LeaseOwner         string  `gorm:"size:32;not null" json:"-"`
	LeaseUntil         int64   `gorm:"not null" json:"-"`
	UploadUntil        int64   `gorm:"not null" json:"-"`
	LastRequestID      string  `gorm:"size:128;not null" json:"last_request_id,omitempty"`
}

func seedanceIdentityDigest(parts ...string) string {
	hash := sha256.New()
	for _, p := range parts {
		fmt.Fprintf(hash, "%d:", len(p))
		hash.Write([]byte(p))
	}
	return hex.EncodeToString(hash.Sum(nil))
}

// The version is just a revalidation fence. Resource identity comes from the
// provider's namespace and group, never from the key or the URL spelling.
func SeedanceAssetChannelVersion(ch *Channel) string {
	setting := ""
	if ch.Setting != nil {
		setting = *ch.Setting
	}
	return seedanceIdentityDigest(strconv.Itoa(ch.Type), strconv.Itoa(ch.Status), ch.GetBaseURL(), ch.Key, strconv.FormatBool(ch.ChannelInfo.IsMultiKey), setting)
}

func GetSeedanceChannelAssetGroup(ctx context.Context, channelID int) (*SeedanceChannelAssetGroup, error) {
	var group SeedanceChannelAssetGroup
	err := DB.WithContext(ctx).First(&group, "channel_id = ?", channelID).Error
	return &group, err
}

func verifySeedanceChannelVersion(tx *gorm.DB, id int, version string) error {
	var ch Channel
	if err := lockForUpdate(tx).First(&ch, id).Error; err != nil {
		return err
	}
	if ch.Status != common.ChannelStatusEnabled || SeedanceAssetChannelVersion(&ch) != version {
		return ErrSeedanceAssetConflict
	}
	return nil
}

// Older SQLite DSNs can still start a deferred transaction. Retrying the
// short database transition releases its obsolete read snapshot after BUSY;
// this helper never wraps a provider call.
func seedanceGroupTransaction(db *gorm.DB, apply func(*gorm.DB) error) error {
	for attempt := 0; ; attempt++ {
		err := db.Transaction(apply)
		var sqliteErr interface{ Code() int }
		if err == nil || attempt == 3 || db.Dialector.Name() != "sqlite" || !errors.As(err, &sqliteErr) || sqliteErr.Code()&255 != 5 {
			return err
		}
		select {
		case <-db.Statement.Context.Done():
			return db.Statement.Context.Err()
		case <-time.After(time.Duration(attempt+1) * 25 * time.Millisecond):
		}
	}
}

// EnsureSeedanceChannelAssetGroup serializes first-use provisioning across
// processes without holding a database transaction during a provider request.
func EnsureSeedanceChannelAssetGroup(ctx context.Context, channelID int, project, domain, version string, force bool, provision func(context.Context, *SeedanceChannelAssetGroup) (string, error)) (*SeedanceChannelAssetGroup, error) {
	if channelID <= 0 || project == "" || domain == "" || len(project) > 191 || len(domain) > 191 || len(version) != 64 || provision == nil {
		return nil, ErrSeedanceAssetConflict
	}
	db := DB.WithContext(ctx)
	owner := common.GetUUID()
	if force {
		if err := db.Model(&SeedanceChannelAssetGroup{}).Where("channel_id = ? AND last_attempt_version = ? AND state IN ?", channelID, version, []string{"ready", "conflict"}).UpdateColumn("state", "pending").Error; err != nil {
			return nil, err
		}
	}
	for {
		group, err := GetSeedanceChannelAssetGroup(ctx, channelID)
		if errors.Is(err, gorm.ErrRecordNotFound) {
			err = seedanceGroupTransaction(db, func(tx *gorm.DB) error {
				if err := verifySeedanceChannelVersion(tx, channelID, version); err != nil {
					return err
				}
				seed := SeedanceChannelAssetGroup{ChannelID: channelID, Project: project, ResourceDomain: domain, State: "pending"}
				return tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&seed).Error
			})
			if err == nil {
				continue
			}
		}
		if err != nil {
			return nil, err
		}
		if group.Project != project || group.ResourceDomain != domain {
			return nil, ErrSeedanceAssetConflict
		}
		if group.State == "ready" && group.VerifiedVersion == version {
			return group, nil
		}
		if group.State == "conflict" && group.LastAttemptVersion == version || group.State == "retired" {
			return nil, ErrSeedanceAssetConflict
		}
		now := time.Now()
		acquired := db.Model(&SeedanceChannelAssetGroup{}).
			Where("channel_id = ? AND lease_until <= ? AND state = ? AND last_attempt_version = ?", channelID, now.Unix(), group.State, group.LastAttemptVersion).
			UpdateColumns(map[string]any{"lease_owner": owner, "lease_until": now.Add(90 * time.Second).Unix(), "state": "initializing", "last_attempt_version": version})
		if acquired.Error != nil {
			return nil, acquired.Error
		}
		if acquired.RowsAffected == 0 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(150 * time.Millisecond):
				continue
			}
		}
		break
	}

	group, err := GetSeedanceChannelAssetGroup(ctx, channelID)
	if err != nil {
		return nil, err
	}
	if group.LeaseOwner != owner {
		return nil, ErrSeedanceAssetConflict
	}
	err = db.Transaction(func(tx *gorm.DB) error { return verifySeedanceChannelVersion(tx, channelID, version) })
	var gid string
	if err == nil {
		callCtx, cancel := context.WithTimeout(ctx, time.Minute)
		gid, err = provision(callCtx, group)
		cancel()
		if err == nil && (gid == "" || strings.TrimSpace(gid) != gid || len(gid) > 255 || (group.GroupID != "" && gid != group.GroupID)) {
			err = ErrSeedanceAssetConflict
		}
	}
	saveCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	saveDB := DB.WithContext(saveCtx)
	key := seedanceIdentityDigest(domain, project, gid)
	if err == nil {
		err = seedanceGroupTransaction(saveDB, func(tx *gorm.DB) error {
			if err := verifySeedanceChannelVersion(tx, channelID, version); err != nil {
				return err
			}
			updated := tx.Model(&SeedanceChannelAssetGroup{}).Where("channel_id = ? AND lease_owner = ?", channelID, owner).
				UpdateColumns(map[string]any{"group_id": gid, "physical_key": key, "verified_version": version, "state": "ready", "lease_owner": "", "lease_until": 0, "last_request_id": ""})
			if updated.Error != nil {
				return updated.Error
			}
			if updated.RowsAffected != 1 {
				return ErrSeedanceAssetConflict
			}
			return nil
		})
		if err == nil {
			return GetSeedanceChannelAssetGroup(saveCtx, channelID)
		}
		// Check the failed unique claim outside the rolled-back transaction.
		var claims int64
		if e := saveDB.Model(&SeedanceChannelAssetGroup{}).Where("channel_id <> ? AND physical_key = ?", channelID, key).Count(&claims).Error; e == nil && claims > 0 {
			err = ErrSeedanceAssetConflict
		}
	}
	state := "error"
	if errors.Is(err, ErrSeedanceAssetConflict) {
		state = "conflict"
	}
	update := map[string]any{"state": state, "lease_owner": "", "lease_until": 0}
	var providerErr interface{ SeedanceRequestID() string }
	if errors.As(err, &providerErr) {
		id := providerErr.SeedanceRequestID()
		update["last_request_id"] = id[:min(len(id), 128)]
	}
	releaseErr := saveDB.Model(&SeedanceChannelAssetGroup{}).Where("channel_id = ? AND lease_owner = ?", channelID, owner).UpdateColumns(update).Error
	return nil, errors.Join(err, releaseErr)
}

func RecordSeedanceAssetFailure(ctx context.Context, channelID int, requestID string) error {
	if requestID == "" {
		return nil
	}
	return DB.WithContext(ctx).Model(&SeedanceChannelAssetGroup{}).Where("channel_id = ?", channelID).
		UpdateColumn("last_request_id", requestID[:min(len(requestID), 128)]).Error
}

// Prevent retirement between sending CreateAsset and persisting its owner.
// Provider calls time out after 45s and ownership writes after another 10s.
func BeginSeedanceAssetUpload(ctx context.Context, channelID int, version string) error {
	return seedanceGroupTransaction(DB.WithContext(ctx), func(tx *gorm.DB) error {
		if err := verifySeedanceChannelVersion(tx, channelID, version); err != nil {
			return err
		}
		var group SeedanceChannelAssetGroup
		if err := lockForUpdate(tx).First(&group, "channel_id = ?", channelID).Error; err != nil {
			return err
		}
		if group.State != "ready" || group.VerifiedVersion != version || group.GroupID == "" {
			return ErrSeedanceAssetConflict
		}
		return tx.Model(&group).UpdateColumn("upload_until", time.Now().Add(2*time.Minute).Unix()).Error
	})
}
