package model

import (
	"context"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// SeedanceAssetRoute pairs a published ability with its channel's routing
// metadata. The downstream selector never needs the upstream credential.
type SeedanceAssetRoute struct {
	Channel     Channel `gorm:"embedded"`
	PublicModel string  `gorm:"column:public_model"`
}

func SeedanceAssetRoutes(ctx context.Context, groups []string, publicModel string, channelID int) ([]SeedanceAssetRoute, error) {
	var routes []SeedanceAssetRoute
	if len(groups) == 0 {
		return routes, nil
	}
	abilities := DB.WithContext(ctx).Model(&Ability{}).Select("channel_id", "model").Distinct().
		Where(map[string]any{"group": groups, "enabled": true})
	if publicModel != "" {
		abilities = abilities.Where("model = ?", publicModel)
	}
	if channelID != 0 {
		abilities = abilities.Where("channel_id = ?", channelID)
	}
	err := DB.WithContext(ctx).Table("? AS c", clause.Table{Name: DB.NamingStrategy.TableName("Channel")}).
		Select("c.id, c.type, c.status, c.base_url, c.setting, c.models, c.model_mapping, c.channel_info, a.model AS public_model").
		Joins("JOIN (?) AS a ON a.channel_id = c.id", abilities).
		Where("c.status = ? AND c.type IN ?", common.ChannelStatusEnabled,
			[]int{constant.ChannelTypeTaskPlugin, constant.ChannelTypeDoubaoVideo, constant.ChannelTypeVolcEngine}).
		Scan(&routes).Error
	return routes, err
}

// An owner may use a new Processing asset to place a second upload. Keep
// pending deletes visible only to this check so they get a conflict.
func SeedanceAssetRoutingAnchor(ctx context.Context, owner SeedanceAssetOwner, id string) (*SeedanceAsset, error) {
	query, err := owner.assetQuery(ctx, id)
	if err != nil {
		return nil, err
	}
	var asset SeedanceAsset
	if err := query.First(&asset).Error; err != nil {
		return nil, err
	}
	if asset.Operation == "deleted" {
		return nil, gorm.ErrRecordNotFound
	}
	if (asset.Operation != "" && asset.Operation != "update") || asset.Status == "Failed" {
		return nil, ErrSeedanceAssetConflict
	}
	return &asset, nil
}
