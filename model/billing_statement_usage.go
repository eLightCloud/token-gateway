package model

// Usage in the statement is a subtotal of recorded quantities. An old row
// with unknown usage contributes no quantities to the subtotal.
func addBillingStatementUsage(total, usage map[string]float64) map[string]float64 {
	for _, unit := range []struct {
		name string
		keys []string
	}{
		{"input_tokens", []string{"input_tokens"}},
		{"output_tokens", []string{"output_tokens"}},
		{"image_count", []string{"image_count_used", "image_count_returned", "image_count"}},
		{"seconds", []string{"seconds", "duration_seconds", "video_seconds", "duration"}},
		{"units", []string{"units"}},
		{"count", []string{"count"}},
		{"tokens", []string{"tokens"}},
	} {
		for _, key := range unit.keys {
			if value, ok := usage[key]; ok {
				if total == nil {
					total = make(map[string]float64, 7)
				}
				total[unit.name] += value
				break
			}
		}
	}
	return total
}
