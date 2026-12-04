package helper

import (
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/pkg/seedanceenhance"
)

// Derived video variants use the base model's mapping. Billing retains the
// independent identity on RelayInfo.OriginModelName.
func seedanceEnhanceMappingStart(name string) string {
	if base, enhanced := seedanceenhance.SplitEnhanced(name); enhanced && (seedanceenhance.IsBaseModel(base) || model.IsSeedanceEnhanceModel(name)) {
		return base
	}
	return name
}
