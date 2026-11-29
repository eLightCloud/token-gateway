package common

import "unicode/utf8"

// BoundedUpstreamRequestID preserves exact matches for IDs that fit the
// relational log and channel snapshot columns.
func BoundedUpstreamRequestID(value string) string {
	if len(value) > 128 || !utf8.ValidString(value) {
		return ""
	}
	return value
}
