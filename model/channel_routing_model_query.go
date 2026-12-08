package model

import "gorm.io/gorm"

// channelRoutingModelQuery loads the routing configuration needed by
// GetRoutingModels and the channel identity used in management lists.
func channelRoutingModelQuery(tx *gorm.DB) *gorm.DB {
	return tx.Model(&Channel{}).Select("id", "type", "name", "status", "models", "model_mapping", "setting")
}
