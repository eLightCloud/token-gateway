package common

// Lighting response headers are separate from context keys and upstream headers.
const (
	LightingRequestIDHeader           = "X-Lighting-Request-Id"
	LightingAttemptIDHeader           = "X-Lighting-Attempt-Id"
	LightingVersionHeader             = "X-Lighting-Version"
	LightingOtherRatiosHeader         = "X-Lighting-Other-Ratios"
	LightingUsageReconciliationHeader = "X-Lighting-Usage-Reconciliation"
	LightingMediaDeliveryHeader       = "X-Lighting-Media-Delivery"
)
