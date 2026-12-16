package model

import "math"

func logConsumeQuotaData(other *LogOther, params QuotaDataLogParams) {
	if other != nil {
		params.CacheReadTokens = dashboardTokenCount(other.public["cache_tokens"])
		// Settlement already includes all cache lifetimes in the write total.
		params.CacheCreationTokens = dashboardTokenCount(other.public["cache_write_tokens"])
	}
	LogQuotaData(params)
}

func dashboardTokenCount(value any) int64 {
	switch n := value.(type) {
	case int:
		return int64(n)
	case int64:
		return n
	case float64:
		// The settlement journal decodes numbers in LogOther as float64.
		if n > 0 && n < 1<<53 && n == math.Trunc(n) {
			return int64(n)
		}
	}
	return 0
}
