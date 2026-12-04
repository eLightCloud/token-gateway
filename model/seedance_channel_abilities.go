package model

import (
	"errors"
	"strings"

	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/pkg/seedanceenhance"
	"gorm.io/gorm"
)

// RefreshSeedanceChannelAbilities makes already configured channels publish the
// same derived models as a newly saved channel. Leave matching rows untouched.
func RefreshSeedanceChannelAbilities(db *gorm.DB) error {
	var ids []int
	types := []int{constant.ChannelTypeDoubaoVideo, constant.ChannelTypeVolcEngine, constant.ChannelTypeTaskPlugin, constant.ChannelTypeNewAPI}
	withSuffix := db.Model(&Ability{}).Select("channel_id").Where("LOWER(model) LIKE ?", "%"+seedanceenhance.Suffix)
	if err := db.Model(&Channel{}).Where("type IN ? AND (LOWER(models) LIKE ? OR LOWER(model_mapping) LIKE ? OR id IN (?))", types, "%seedance%", "%seedance%", withSuffix).Pluck("id", &ids).Error; err != nil {
		return err
	}
	for _, id := range ids {
		err := db.Transaction(func(tx *gorm.DB) error {
			var ch Channel
			err := lockForUpdate(tx).Omit("key").First(&ch, id).Error
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return nil
			}
			if err != nil {
				return err
			}
			type binding struct{ Group, Model string }
			expected := make(map[binding]bool)
			for _, name := range ch.GetRoutingModels() {
				if strings.HasSuffix(strings.ToLower(name), seedanceenhance.Suffix) {
					for group := range strings.SplitSeq(ch.Group, ",") {
						expected[binding{group, name}] = true
					}
				}
			}
			var rows []binding
			if err := tx.Model(&Ability{}).Select("group", "model").Where("channel_id = ? AND LOWER(model) LIKE ?", id, "%"+seedanceenhance.Suffix).Find(&rows).Error; err != nil {
				return err
			}
			for _, row := range rows {
				if !expected[row] {
					return ch.UpdateAbilities(tx)
				}
				delete(expected, row)
			}
			if len(expected) != 0 {
				return ch.UpdateAbilities(tx)
			}
			return nil
		})
		if err != nil {
			return err
		}
	}
	return nil
}
