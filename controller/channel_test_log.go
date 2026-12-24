package controller

// Manual test receipts expose the wallet settlement only. A missing charge
// means that the settlement has not been confirmed.
type channelTestLog struct {
	At               int64  `json:"at"`
	RequestID        string `json:"request_id"`
	ChargedQuota     *int   `json:"charged_quota,omitempty"`
	PromptTokens     *int   `json:"prompt_tokens,omitempty"`
	CompletionTokens *int   `json:"completion_tokens,omitempty"`
	TokensEstimated  bool   `json:"tokens_estimated,omitempty"`
}
