package console_setting

import (
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestHomepagePublishing(t *testing.T) {
	now := time.Date(2026, 12, 18, 0, 0, 0, 0, time.UTC)
	list := []map[string]any{
		{"content": "scheduled", "publishDate": now.Add(time.Minute).Format(time.RFC3339)},
		{"content": "old", "publishDate": now.Add(-time.Hour).Format(time.RFC3339), "expiresAt": now.Format(time.RFC3339)},
		{"content": "ordinary", "publishDate": now.Format(time.RFC3339)},
		{"content": "pin", "pinned": true, "publishDate": now.Add(-time.Hour).Format(time.RFC3339)},
		{"content": "incident", "type": "error", "publishDate": now.Format(time.RFC3339)},
	}
	raw, err := common.Marshal(list)
	require.NoError(t, err)
	require.NoError(t, ValidatePublicationSettings(string(raw)))
	assert.Equal(t, []map[string]any{list[4], list[3], list[2]}, publishedAnnouncements(getJSONList(string(raw)), now))
	entry := map[string]any{"content": "Release", "publishDate": now.Format(time.RFC3339), "link": "/#tools", "action": "Read", "cover": "https://example.com/cover.png"}
	for key, value := range map[string]any{"link": "//example.com", "cover": "javascript:x", "action": "", "expiresAt": now.Format(time.RFC3339), "popup": "yes", "category": "unknown"} {
		saved := entry[key]
		entry[key] = value
		raw, err := common.Marshal([]map[string]any{entry})
		require.NoError(t, err)
		assert.Error(t, ValidatePublicationSettings(string(raw)), key)
		if saved == nil {
			delete(entry, key)
		} else {
			entry[key] = saved
		}
	}
	raw, err = common.Marshal([]map[string]any{entry})
	require.NoError(t, err)
	assert.NoError(t, ValidatePublicationSettings(string(raw)))
	_, err = ParseHomeContact(`{"telegram":"support_team","email":"help@example.com"}`)
	assert.NoError(t, err)
	for _, bad := range []string{`{"telegram":"//example.com"}`, `{"email":"a@example.com?bcc=b@example.com"}`} {
		_, err = ParseHomeContact(bad)
		assert.Error(t, err)
	}
}
