package service

import "github.com/QuantumNous/new-api/common"

// Repeated values retain their wire order within each header's priority.
func firstValidUpstreamRequestID(values []string) string {
	for _, value := range values {
		if id := common.BoundedUpstreamRequestID(value); id != "" {
			return id
		}
	}
	return ""
}
