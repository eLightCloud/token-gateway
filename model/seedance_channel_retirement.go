package model

import (
	"strconv"
	"time"

	"github.com/QuantumNous/new-api/constant"
	"github.com/samber/lo"
	"gorm.io/gorm"
)

// Lock the channel rows before inspecting dependencies. Initial provisioning,
// publishing a group and starting an upload take the same channel lock.
func retireSeedanceChannelGroups(tx *gorm.DB, channelIDs []int) error {
	if len(channelIDs) == 0 {
		return nil
	}
	// A deployment without asset storage cannot have related resources.
	if !tx.Migrator().HasTable(&SeedanceChannelAssetGroup{}) && !tx.Migrator().HasTable(&SeedanceAsset{}) && !tx.Migrator().HasTable(&SeedanceAssetLibrary{}) {
		return nil
	}
	var groups []SeedanceChannelAssetGroup
	if err := lockForUpdate(tx).Where("channel_id IN ?", channelIDs).Find(&groups).Error; err != nil {
		return err
	}
	ids := make([]int, 0, len(groups))
	now := time.Now().Unix()
	for _, group := range groups {
		if group.LeaseUntil > now || group.UploadUntil > now {
			return ErrSeedanceAssetConflict
		}
		ids = append(ids, group.ChannelID)
	}
	var count int64
	platforms := []string{"doubao", strconv.Itoa(constant.ChannelTypeDoubaoVideo), strconv.Itoa(constant.ChannelTypeVolcEngine)}
	if err := tx.Model(&Task{}).Where("channel_id IN ?", channelIDs).
		Where("platform IN ? OR channel_id IN ?", platforms, ids).
		Where("status NOT IN ? OR usage_pending = ?", []TaskStatus{TaskStatusSuccess, TaskStatusFailure}, true).Count(&count).Error; err != nil {
		return err
	}
	if count != 0 {
		return ErrSeedanceAssetConflict
	}
	if len(ids) == 0 {
		return nil
	}
	if err := tx.Model(&SeedanceAsset{}).Where("channel_id IN ? AND operation <> ?", ids, "deleted").Count(&count).Error; err != nil {
		return err
	}
	if count != 0 {
		return ErrSeedanceAssetConflict
	}
	// The historical claim remains reserved. Channel retirement never deletes
	// or transfers an upstream account's material group.
	return tx.Model(&SeedanceChannelAssetGroup{}).Where("channel_id IN ?", ids).UpdateColumn("state", "retired").Error
}

func deleteChannelsByStatuses(statuses []int) (int64, error) {
	var count int64
	err := DB.Transaction(func(tx *gorm.DB) error {
		var ids []int
		if err := lockForUpdate(tx).Model(&Channel{}).Where("status IN ?", statuses).Order("id").Pluck("id", &ids).Error; err != nil || len(ids) == 0 {
			return err
		}
		for _, batch := range lo.Chunk(ids, 200) {
			if err := retireSeedanceChannelGroups(tx, batch); err != nil {
				return err
			}
			result := tx.Where("id IN ?", batch).Delete(&Channel{})
			if result.Error != nil {
				return result.Error
			}
			count += result.RowsAffected
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	BumpSyncTopic(SyncTopicChannels)
	return count, nil
}
