package service

import "strings"

// BillingCSVText protects user-editable text opened by spreadsheet software.
// Amounts are encoded separately so signed numeric cells stay numeric.
func BillingCSVText(value string) string {
	if value == "" {
		return value
	}
	if strings.ContainsRune("\t\r\n", rune(value[0])) {
		return "'" + value
	}
	if text := strings.TrimSpace(value); text != "" && strings.ContainsRune("=+-@", rune(text[0])) {
		return "'" + value
	}
	return value
}
