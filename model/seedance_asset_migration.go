package model

import (
	"encoding/json"
	"errors"
	"fmt"

	"github.com/QuantumNous/new-api/common"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type SeedanceAssetSchemaVersion struct {
	Version int `gorm:"primaryKey;autoIncrement:false"`
}

func checkSeedanceAssetSchema(db *gorm.DB) error {
	// An empty follower can start before the master creates its first tables.
	// Asset operations require those tables and therefore fail closed.
	if !db.Migrator().HasTable(&SeedanceAssetSchemaVersion{}) && !db.Migrator().HasTable(&SeedanceAsset{}) && !db.Migrator().HasTable(&SeedanceAssetLibrary{}) {
		return nil
	}
	for _, version := range []int{1, 2} {
		var marker SeedanceAssetSchemaVersion
		if err := db.First(&marker, version).Error; err != nil {
			return fmt.Errorf("Seedance asset migration %d is incomplete: %w", version, err)
		}
	}
	return nil
}

// Run while legacy asset writers are drained. MySQL DDL commits independently;
// the schema marker is only published after backfill and both index changes.
func migrateSeedanceAssetChannelsV1(db *gorm.DB) error {
	if err := db.AutoMigrate(&SeedanceAssetSchemaVersion{}, &SeedanceChannelAssetGroup{}); err != nil {
		return err
	}
	var marker SeedanceAssetSchemaVersion
	if err := db.First(&marker, 1).Error; err == nil {
		return db.AutoMigrate(&SeedanceAsset{})
	} else if !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}
	stmt := &gorm.Statement{DB: db}
	if err := stmt.Parse(&SeedanceAsset{}); err != nil {
		return err
	}
	m := db.Migrator()
	hasAssets := m.HasTable(&SeedanceAsset{})
	if hasAssets && !m.HasColumn(&SeedanceAsset{}, "ChannelID") {
		// Add a nullable column first so data can be assigned to the actual
		// legacy channel before GORM enforces NOT NULL.
		var staged struct{ ChannelID *int }
		if err := db.Table(stmt.Schema.Table).Migrator().AddColumn(&staged, "ChannelID"); err != nil {
			return err
		}
	}
	var legacy SeedanceAssetLibrary
	if m.HasTable(&legacy) {
		if err := db.First(&legacy, 1).Error; err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
	}
	err := db.Transaction(func(tx *gorm.DB) error {
		if legacy.ID != 0 {
			if legacy.ChannelID < 1 || legacy.Project != "default" {
				return errors.New("invalid legacy Seedance asset library; verify the original channel and project")
			}
			var ch Channel
			if err := lockForUpdate(tx).Select("id", "setting").First(&ch, legacy.ChannelID).Error; err != nil {
				return fmt.Errorf("cannot identify legacy Seedance asset channel %d: %w", legacy.ChannelID, err)
			}
			// The old library only supported the Kopix action protocol,
			// including when the operator configured a custom gateway URL.
			settings := make(map[string]json.RawMessage)
			if ch.Setting != nil && *ch.Setting != "" {
				if err := common.UnmarshalJsonStr(*ch.Setting, &settings); err != nil {
					return err
				}
			}
			if settings == nil {
				settings = make(map[string]json.RawMessage)
			}
			var protocol string
			if raw, ok := settings["seedance_asset_protocol"]; ok {
				if err := common.Unmarshal(raw, &protocol); err != nil {
					return err
				}
			}
			if protocol == "" {
				settings["seedance_asset_protocol"] = json.RawMessage(`"kopix"`)
				raw, err := common.Marshal(settings)
				if err != nil {
					return err
				}
				if err := tx.Model(&ch).UpdateColumn("setting", string(raw)).Error; err != nil {
					return err
				}
			} else if protocol != "kopix" {
				return errors.New("legacy Seedance library has a conflicting provider protocol")
			}
			group := SeedanceChannelAssetGroup{ChannelID: ch.Id, ResourceDomain: "kopix", Project: legacy.Project, GroupID: legacy.GroupID, State: "pending"}
			if group.GroupID != "" {
				key := seedanceIdentityDigest(group.ResourceDomain, group.Project, group.GroupID)
				group.PhysicalKey = &key
			}
			if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&group).Error; err != nil {
				return err
			}
			var current SeedanceChannelAssetGroup
			if err := tx.First(&current, "channel_id = ?", ch.Id).Error; err != nil {
				return err
			}
			if current.GroupID != group.GroupID || current.ResourceDomain != group.ResourceDomain || current.Project != group.Project {
				return ErrSeedanceAssetConflict
			}
		}
		if !hasAssets {
			return nil
		}
		var count int64
		unassigned := tx.Model(&SeedanceAsset{}).Where("channel_id IS NULL OR channel_id = 0")
		if err := unassigned.Session(&gorm.Session{}).Count(&count).Error; err != nil || count == 0 {
			return err
		}
		if legacy.ID == 0 || legacy.GroupID == "" {
			return fmt.Errorf("%d Seedance assets have no attributable legacy group; reconcile before starting", count)
		}
		return unassigned.UpdateColumn("channel_id", legacy.ChannelID).Error
	})
	if err != nil {
		return err
	}
	if hasAssets {
		index := db.NamingStrategy.IndexName(stmt.Schema.Table, "channel_upstream")
		if !m.HasIndex(&SeedanceAsset{}, index) {
			if err := m.CreateIndex(&SeedanceAsset{}, index); err != nil {
				return err
			}
		}
		legacyIndex := db.NamingStrategy.IndexName(stmt.Schema.Table, "UpstreamHash")
		if m.HasIndex(&SeedanceAsset{}, legacyIndex) {
			if err := m.DropIndex(&SeedanceAsset{}, legacyIndex); err != nil {
				return err
			}
		}
	}
	if err := db.AutoMigrate(&SeedanceAsset{}); err != nil {
		return err
	}
	return db.Clauses(clause.OnConflict{DoNothing: true}).Create(&SeedanceAssetSchemaVersion{Version: 1}).Error
}
