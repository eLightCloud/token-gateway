package model

import (
	"crypto/sha256"
	"fmt"
	"slices"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/pkg/seedanceenhance"
	"github.com/QuantumNous/new-api/types"
	"gorm.io/gorm"
)

type resellerEnhancementRoutes struct {
	modelName string
	baseModel string
	// Key presence means the channel still publishes the model. A true value
	// identifies a locally derived offer that also needs the base grant.
	requiresBase map[int]bool
}

// A reseller customer needs a source price on the selected channel as well
// as an enhancement grant. Only locally derived offers have this dependency.
func loadResellerEnhancementRoutes(tx *gorm.DB, userID int, name string) (resellerEnhancementRoutes, error) {
	var routes resellerEnhancementRoutes
	base, enhanced := seedanceenhance.SplitEnhanced(name)
	if !enhanced {
		return routes, nil
	}
	key := fmt.Sprintf("%x", sha256.Sum256([]byte(name)))
	grants := tx.Model(&ResellerModelConfig{}).Select("channel_id").
		Where("user_id = ? AND model_key = ? AND authorized = ?", userID, key, true)
	var channels []Channel
	if err := channelRoutingModelQuery(tx).Where("id IN (?) AND status = ?", grants, common.ChannelStatusEnabled).Find(&channels).Error; err != nil {
		return routes, err
	}
	routes.modelName = name
	routes.requiresBase = make(map[int]bool, len(channels))
	for _, channel := range channels {
		dependencies := make(map[string]string)
		if slices.Contains(channel.routingModels(dependencies), name) {
			derived := dependencies[name] == base
			routes.requiresBase[channel.Id] = derived
			if derived {
				routes.baseModel = base
			}
		}
	}
	return routes, nil
}

func (routes resellerEnhancementRoutes) restrictAdmission(snapshots map[string]*types.PersonalPricingSnapshot) {
	if routes.modelName == "" {
		return
	}
	grants := snapshots[routes.modelName].Channels
	for channelID := range grants {
		requiresBase, published := routes.requiresBase[channelID]
		if requiresBase {
			_, published = snapshots[routes.baseModel].Channels[channelID]
		}
		if !published {
			delete(grants, channelID)
		}
	}
}
