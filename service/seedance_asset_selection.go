package service

import (
	"slices"

	"github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/model"
)

// On a failed selection, distinguish an incompatible asset library from an
// unavailable model, missing entitlement or unrelated routing constraint.
func seedanceAssetChannelMismatch(groups []string, modelName string, filters []dto.ChannelFilter) bool {
	isAsset := func(filter dto.ChannelFilter) bool { return filter.Kind == dto.FilterSeedanceAsset }
	if !slices.ContainsFunc(filters, isAsset) {
		return false
	}
	other := slices.DeleteFunc(slices.Clone(filters), isAsset)
	for _, group := range groups {
		candidate, err := model.GetRandomSatisfiedChannel(group, modelName, 0, other)
		if err == nil && candidate != nil {
			return true
		}
	}
	return false
}
