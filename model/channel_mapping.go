package model

import (
	"errors"

	"github.com/QuantumNous/new-api/setting/reasoning"
)

// ResolveChannelMapping follows the same chain for the catalog and the relay.
// A direct self-map explicitly opts out of rewriting the request.
func ResolveChannelMapping(mapping map[string]string, origin string) (target string, self bool, err error) {
	target = origin
	visited := make(map[string]bool)
	for {
		next := mapping[target]
		if next == "" {
			next = mapping[reasoning.BaseModelName(target)]
		}
		if next == "" || next == target {
			return target, next == target && target == origin, nil
		}
		visited[target] = true
		if visited[next] {
			return "", false, errors.New("model_mapping_contains_cycle")
		}
		target = next
	}
}
