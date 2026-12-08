package model

// GetConfiguredRoutingModelChannels includes locally derived models and
// disabled channels so administrators can manage their metadata and prices.
func GetConfiguredRoutingModelChannels() (map[string][]int, error) {
	var channels []Channel
	if err := channelRoutingModelQuery(DB).Find(&channels).Error; err != nil {
		return nil, err
	}
	configured := make(map[string][]int)
	for _, channel := range channels {
		for _, name := range normalizeLookupValues(channel.GetRoutingModels()) {
			configured[name] = append(configured[name], channel.Id)
		}
	}
	return configured, nil
}
