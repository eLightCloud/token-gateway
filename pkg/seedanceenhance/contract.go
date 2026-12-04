package seedanceenhance

import (
	"errors"
	"math"
	"strings"
)

const (
	Suffix = "-enhance"
	// UsageProfileModel declares the per-second contract shared by all enhanced videos.
	UsageProfileModel = "doubao-seedance-2-0-260128" + Suffix
	MaxAttempts       = 3
	MediaKitURL       = "https://mediakit.cn-beijing.volces.com"
)

// Models lists the original statically declared bases for historical task records.
var Models = []string{"doubao-seedance-2-0-260128", "doubao-seedance-2-0-fast-260128", "doubao-seedance-2-0-mini-260615", "doubao-seedance-2-5-260628"}

type ChannelConfig struct {
	Enabled  bool   `json:"enabled"`
	Supplier string `json:"supplier"`
}

func BaseModel(model string) (string, bool) {
	base, ok := SplitEnhanced(model)
	return base, ok && IsBaseModel(base)
}

// SplitEnhanced preserves the spelling of the public model. A suffix alone
// does not identify a Seedance task; short names also require a channel binding.
func SplitEnhanced(name string) (string, bool) {
	if !strings.HasSuffix(strings.ToLower(name), Suffix) {
		return name, false
	}
	base := name[:len(name)-len(Suffix)]
	return base, base != "" && !strings.HasSuffix(strings.ToLower(base), Suffix)
}

func IsBaseModel(name string, mapped ...string) bool {
	if name == "" || strings.HasSuffix(strings.ToLower(name), Suffix) {
		return false
	}
	matches := ContainsSeedance(name)
	for _, terminal := range mapped {
		folded := strings.ToLower(terminal)
		if strings.HasSuffix(folded, Suffix) {
			return false
		}
		matches = matches || ContainsSeedance(terminal)
	}
	return matches
}

func ContainsSeedance(name string) bool {
	return strings.Contains(strings.ToLower(name), "seedance")
}

func (c ChannelConfig) Validate() error {
	if c.Supplier != "" && c.Supplier != "volcengine" && c.Supplier != "byteplus" && c.Supplier != "runyyitd" {
		return errors.New("unsupported enhancement generation supplier")
	}
	if c.Enabled && c.Supplier == "" {
		return errors.New("enhancement generation supplier is required")
	}
	return nil
}

// Seconds retains the upstream millisecond quantity. Sub-millisecond precision
// is rejected rather than inventing an upstream rounding rule.
func Seconds(duration float64, maximum int) (int64, error) {
	if math.IsNaN(duration) || math.IsInf(duration, 0) || duration <= 0 || duration > float64(maximum) {
		return 0, errors.New("invalid enhanced video duration")
	}
	ms := duration * 1000
	rounded := math.Round(ms)
	if math.Abs(ms-rounded) > 0.000001 {
		return 0, errors.New("enhanced video duration exceeds millisecond precision")
	}
	return int64(rounded), nil
}
