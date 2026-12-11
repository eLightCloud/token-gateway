package failurereport

import (
	"io"
	"strings"

	"github.com/QuantumNous/new-api/common"
)

const maxPreviewBytes = 32 << 10

// Preview projects a complete JSON message onto known, non-text request fields.
func Preview(part *Part, source io.Reader) ([]byte, bool) {
	if part == nil || part.Status != "captured" || part.Omitted != 0 || len(part.Messages) != 0 ||
		part.Length == 0 || part.Length > maxPreviewBytes ||
		(part.MediaType != "application/json" && !strings.HasSuffix(part.MediaType, "+json")) {
		return nil, false
	}
	var safe struct {
		Stream *bool `json:"stream,omitempty"`
		Status *int  `json:"status,omitempty"`
	}
	payload, err := io.ReadAll(io.LimitReader(source, maxPreviewBytes+1))
	if err != nil || len(payload) != part.Length || common.Unmarshal(payload, &safe) != nil {
		return nil, false
	}
	result := map[string]any{}
	if safe.Stream != nil {
		result["stream"] = *safe.Stream
	}
	if safe.Status != nil && *safe.Status >= 100 && *safe.Status <= 599 {
		result["status"] = *safe.Status
	}
	if len(result) == 0 {
		return nil, false
	}
	data, err := common.Marshal(result)
	return data, err == nil
}
