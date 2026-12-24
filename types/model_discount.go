package types

// PriceForChannel returns the price frozen for this attempt. A model-wide
// discount can never authorize a missing channel in a restricted snapshot.
func (s *PersonalPricingSnapshot) PriceForChannel(id int) (PersonalChannelPrice, bool) {
	if !s.RestrictsChannels() && s.AllChannels != nil {
		return *s.AllChannels, true
	}
	price, ok := s.Channels[id]
	return price, ok
}
