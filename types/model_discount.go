package types

// PriceForChannel returns the price frozen for this attempt. A model-wide
// discount can never authorize a missing channel in a restricted snapshot.
func (s *PersonalPricingSnapshot) PriceForChannel(id int) (PersonalChannelPrice, bool) {
	// Explicit prices include the regular rate for channels excluded from
	// an otherwise model-wide discount. They do not change routing.
	if price, ok := s.Channels[id]; ok {
		return price, true
	}
	if !s.RestrictsChannels() && s.AllChannels != nil {
		return *s.AllChannels, true
	}
	return PersonalChannelPrice{}, false
}
