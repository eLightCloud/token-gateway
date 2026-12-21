package console_setting

import (
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/MoeForge/moego/regexp"
	"github.com/QuantumNous/new-api/common"
)

type HomeContact struct {
	Telegram string `json:"telegram,omitempty"`
	Email    string `json:"email,omitempty"`
}

var telegramHandle = regexp.MustCompile(`^[A-Za-z0-9_]{1,32}$`)
var contactEmail = regexp.MustCompile(`^[a-zA-Z0-9._+-]+@[a-zA-Z0-9-]+(\.[a-zA-Z0-9-]+)+$`)

func ParseHomeContact(raw string) (HomeContact, error) {
	var contact HomeContact
	if raw == "" {
		return contact, nil
	}
	if common.UnmarshalJsonStr(raw, &contact) != nil ||
		(contact.Telegram != "" && !telegramHandle.MatchString(contact.Telegram)) ||
		(contact.Email != "" && (len(contact.Email) > 254 || !contactEmail.MatchString(contact.Email))) {
		return HomeContact{}, common.NewMessage("Enter a valid Telegram username and contact email")
	}
	return contact, nil
}

// ValidatePublicationSettings checks new writes without changing the legacy
// announcement import contract.
func ValidatePublicationSettings(raw string) error {
	if err := ValidateConsoleSettings(raw, "Announcements"); err != nil {
		return err
	}
	for i, item := range getJSONList(raw) {
		if err := validatePublication(item, i+1); err != nil {
			return err
		}
	}
	return nil
}

func validatePublication(item map[string]any, index int) error {
	invalid := common.NewMessage("Announcement #{{index}} has invalid homepage settings", map[string]any{"index": index})
	for key, limit := range map[string]int{"title": 100, "summary": 240, "action": 40, "cover": 2048, "link": 2048, "category": 32, "expiresAt": 64} {
		if raw, exists := item[key]; exists {
			s, ok := raw.(string)
			if !ok || exceedsMaxCharacters(s, limit) {
				return invalid
			}
		}
	}
	for _, key := range []string{"featured", "popup", "pinned"} {
		if raw, exists := item[key]; exists {
			if _, ok := raw.(bool); !ok {
				return invalid
			}
		}
	}
	switch item["category"] {
	case nil, "", "product", "model", "campaign", "maintenance":
	default:
		return invalid
	}
	for _, key := range []string{"cover", "link"} {
		s, _ := item[key].(string)
		if s == "" {
			continue
		}
		u, err := url.Parse(s)
		if err != nil || strings.ContainsAny(s, " \\") || strings.HasPrefix(s, "//") ||
			(!strings.HasPrefix(s, "/") && !(strings.HasPrefix(s, "https://") && u.Hostname() != "" && u.User == nil)) {
			return invalid
		}
	}
	action, _ := item["action"].(string)
	link, _ := item["link"].(string)
	if (strings.TrimSpace(action) == "") != (link == "") {
		return invalid
	}
	if expiry, _ := item["expiresAt"].(string); expiry != "" {
		end, err := time.Parse(time.RFC3339, expiry)
		if err != nil || !end.After(getPublishTime(item)) {
			return invalid
		}
	}
	return nil
}

func publicationPriority(item map[string]any) int {
	priority := 0
	if item["type"] == "error" || item["type"] == "warning" || item["category"] == "maintenance" {
		priority = 2
	}
	if item["pinned"] == true {
		priority++
	}
	return priority
}

func publishedAnnouncements(list []map[string]any, now time.Time) []map[string]any {
	list = slices.DeleteFunc(list, func(item map[string]any) bool {
		start := getPublishTime(item)
		if start.IsZero() || start.After(now) {
			return true
		}
		if expiry, _ := item["expiresAt"].(string); expiry != "" {
			end, err := time.Parse(time.RFC3339, expiry)
			return err != nil || !now.Before(end)
		}
		return false
	})
	slices.SortStableFunc(list, func(a, b map[string]any) int {
		if diff := publicationPriority(b) - publicationPriority(a); diff != 0 {
			return diff
		}
		return getPublishTime(b).Compare(getPublishTime(a))
	})
	return list
}
