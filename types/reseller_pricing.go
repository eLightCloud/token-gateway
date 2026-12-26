package types

// PersonalPricingSnapshot belongs to the host; protocol DTOs remain independent.
// All ratios are millionths and are frozen before the first upstream attempt.
type PersonalPricingSnapshot struct {
	Realtime           *RealtimePricingContext      `json:"realtime,omitempty"`
	UserID             int                          `json:"user_id"`
	AgentUserID        int                          `json:"agent_user_id"`
	Model              string                       `json:"model"`
	Revision           int64                        `json:"revision"`
	AgentRevision      int64                        `json:"agent_revision"`
	ChannelRestricted  bool                         `json:"channel_restricted,omitempty"`
	ExcludedChannelIDs []int                        `json:"excluded_channel_ids,omitempty"` // sorted, frozen for retries
	AllChannels        *PersonalChannelPrice        `json:"all_channels,omitempty"`
	Channels           map[int]PersonalChannelPrice `json:"channels"`
}

// RestrictsChannels means a missing price must never fall back to system pricing.
func (s *PersonalPricingSnapshot) RestrictsChannels() bool {
	return s != nil && (s.RequiresChannelGrant() || len(s.ExcludedChannelIDs) > 0)
}

type PersonalChannelPrice struct {
	Source         string `json:"source,omitempty"`
	Revision       int64  `json:"revision,omitempty"`
	PricingVersion int    `json:"pricing_version,omitempty"`
	CustomerRatio  int64  `json:"customer_ratio"`
	AgentRatio     int64  `json:"agent_ratio"`
}
