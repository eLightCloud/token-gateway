package types

import "slices"

// RequiresChannelGrant distinguishes a positive allowlist (even when empty)
// from a model-wide rule that also applies to newly added channels.
func (s *PersonalPricingSnapshot) RequiresChannelGrant() bool {
	return s != nil && (s.AgentUserID > 0 || s.ChannelRestricted)
}

func (s *PersonalPricingSnapshot) AllowsChannel(id int) bool {
	if !s.RestrictsChannels() {
		return true
	}
	_, ok := s.PriceForChannel(id)
	return ok
}

// PriceForChannel returns the price frozen for this attempt. A model-wide
// discount can never authorize a missing channel in a restricted snapshot.
func (s *PersonalPricingSnapshot) PriceForChannel(id int) (PersonalChannelPrice, bool) {
	if _, excluded := slices.BinarySearch(s.ExcludedChannelIDs, id); excluded {
		return PersonalChannelPrice{}, false
	}
	if price, ok := s.Channels[id]; ok {
		return price, true
	}
	if !s.RequiresChannelGrant() && s.AllChannels != nil {
		return *s.AllChannels, true
	}
	return PersonalChannelPrice{}, false
}
