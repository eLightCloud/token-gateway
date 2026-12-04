package model

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/pkg/jsplugin"
	"github.com/QuantumNous/new-api/pkg/seedanceenhance"
	"github.com/QuantumNous/new-api/relaykit/dto"
)

const seedanceGenericVideoModel = "doubao-seedance-2-0-260128"

// BindsDoubaoVideo checks the channel's task-plugin binding without changing
// stored channel settings when the alias index encounters malformed JSON.
func (ch *Channel) BindsDoubaoVideo() bool {
	if ch == nil {
		return false
	}
	switch ch.Type {
	case constant.ChannelTypeDoubaoVideo, constant.ChannelTypeVolcEngine:
		return true
	case constant.ChannelTypeTaskPlugin, constant.ChannelTypeNewAPI:
		var setting dto.ChannelSettings
		if ch.Setting == nil || common.UnmarshalJsonStr(*ch.Setting, &setting) != nil {
			return false
		}
		return setting.TaskPluginKey == "doubao" || ch.Type == constant.ChannelTypeNewAPI && setting.BindsTaskPlugin("doubao")
	default:
		return false
	}
}

// SupportsSeedanceV3 checks the actual configured protocol. Invalid stored
// values must not inherit the historical default used for an empty setting.
func (ch *Channel) SupportsSeedanceV3() bool {
	if !ch.BindsDoubaoVideo() {
		return false
	}
	var setting dto.ChannelSettings
	if ch.Setting != nil && strings.TrimSpace(*ch.Setting) != "" && common.UnmarshalJsonStr(*ch.Setting, &setting) != nil {
		return false
	}
	return IsSeedanceV3Protocol(setting)
}

func IsSeedanceV3Protocol(setting dto.ChannelSettings) bool {
	protocol, _ := setting.ResolvedVideoUpstream()
	return setting.ValidateVideoUpstream() == nil && protocol == dto.VideoUpstreamProtocolArk
}

// SeedanceVideoModels maps published base names to the final upstream ID.
// Channel create/update can validate settings before its record has an ID.
func (ch *Channel) SeedanceVideoModels() map[string]string {
	models, _ := ch.seedanceModelsAndError()
	return models
}

func (ch *Channel) SeedanceVideoBase(name string) (string, bool) {
	target, ok := ch.SeedanceVideoModels()[name]
	return target, ok
}

func (ch *Channel) ValidateSeedanceV3() error {
	models, err := ch.seedanceModelsAndError()
	if err != nil {
		return err
	}
	if len(models) > 0 && !ch.SupportsSeedanceV3() {
		return errors.New("Seedance video generation requires the ModelArk V3 protocol")
	}
	return nil
}

func (ch *Channel) seedanceModelsAndError() (map[string]string, error) {
	if !ch.BindsDoubaoVideo() {
		return nil, nil
	}
	var mapping map[string]string
	if raw := ch.GetModelMapping(); raw != "" && raw != "{}" {
		if err := common.UnmarshalJsonStr(raw, &mapping); err != nil {
			return nil, fmt.Errorf("invalid channel model mapping: %w", err)
		}
	}
	g := jsplugin.DefaultRegistry.Generation()
	plugin, _ := g.Get("doubao")
	var videos []string
	if plugin != nil {
		videos = seedanceVideoDeclarations(plugin)
	}
	models := make(map[string]string)
	var firstErr error
	for _, name := range ch.GetModels() {
		tail, cycle := followChannelModelMapping(mapping, name)
		if cycle {
			if firstErr == nil {
				firstErr = fmt.Errorf("channel model mapping contains a cycle for %q", name)
			}
			continue
		}
		if !seedanceenhance.IsBaseModel(name, tail) {
			if seedanceenhance.IsBaseModel(name) && strings.HasSuffix(strings.ToLower(tail), seedanceenhance.Suffix) && firstErr == nil {
				firstErr = fmt.Errorf("Seedance base model %q maps to a reserved enhancement name", name)
			}
			continue
		}
		incompatible := false
		for _, id := range []string{name, tail} {
			if canonical, found := g.CanonicalModel(id); found && (!slices.Contains(videos, canonical) || strings.HasSuffix(canonical, seedanceenhance.Suffix)) {
				incompatible = true
			}
		}
		if incompatible {
			if firstErr == nil {
				firstErr = fmt.Errorf("Seedance model %q maps to an incompatible task model", name)
			}
			continue
		}
		models[name] = tail
	}
	return models, firstErr
}

func seedanceVideoDeclarations(plugin *jsplugin.LoadedPlugin) []string {
	for _, claim := range plugin.Meta.Protocols {
		if claim.Name == "openai_video" {
			if len(claim.Models) == 0 {
				return plugin.Meta.Models
			}
			return claim.Models
		}
	}
	return nil
}

// seedanceAliasProfile selects a declaration for routing and metering. The
// channel's actual mapped model can be an opaque endpoint ID.
func seedanceAliasProfile(plugin *jsplugin.LoadedPlugin, alias, base, tail, declaredTail string) (string, bool) {
	videos := seedanceVideoDeclarations(plugin)
	if declaredTail != "" && !slices.Contains(videos, declaredTail) {
		return "", false
	}
	if alias != base {
		return seedanceenhance.UsageProfileModel, slices.Contains(videos, seedanceenhance.UsageProfileModel)
	}
	if declaredTail != "" {
		return declaredTail, !strings.HasSuffix(declaredTail, seedanceenhance.Suffix)
	}
	if profile := SeedanceVideoProfileModel(plugin, base, tail); profile != "" {
		return profile, true
	}
	// The plugin's standard 2.0 profile declares every video resolution and
	// the token/reference-video facts used by an unversioned video alias.
	return seedanceGenericVideoModel, slices.Contains(videos, seedanceGenericVideoModel)
}

// SeedanceVideoProfileModel resolves the execution-time profile of a
// channel-defined base video alias. An unrecognized generation leaves the
// driver in charge of its default profile. No channel lookup is required.
func SeedanceVideoProfileModel(plugin *jsplugin.LoadedPlugin, publicName, upstreamName string) string {
	if plugin == nil || plugin.Meta.Key != "doubao" || !seedanceenhance.IsBaseModel(publicName, upstreamName) {
		return ""
	}
	videos := seedanceVideoDeclarations(plugin)
	if upstreamName != "" {
		folded := jsplugin.ASCIIFold(upstreamName)
		for _, name := range videos {
			if jsplugin.ASCIIFold(name) == folded && !strings.HasSuffix(name, seedanceenhance.Suffix) {
				return name
			}
		}
	}
	if profile := namedSeedanceVideoProfile(videos, upstreamName); profile != "" {
		return profile
	}
	return namedSeedanceVideoProfile(videos, publicName)
}

func namedSeedanceVideoProfile(videos []string, base string) string {
	// Match the longest named specification (e.g. 2-0-fast before 2-0)
	// without requiring a channel alias to include the upstream release date.
	folded := strings.ReplaceAll(jsplugin.ASCIIFold(base), ".", "-")
	before, spec, found := strings.Cut(folded, "seedance-")
	if !found {
		return ""
	}
	prefix := "doubao-seedance-"
	if strings.HasSuffix(spec, "-byteplus") || strings.HasSuffix(before, "dreamina-") {
		prefix = "dreamina-seedance-"
	}
	var best string
	bestLength := 0
	for _, name := range videos {
		stem, ok := strings.CutPrefix(name, prefix)
		if !ok || strings.HasSuffix(name, seedanceenhance.Suffix) {
			continue
		}
		if pos := strings.LastIndexByte(stem, '-'); pos >= 0 && len(stem[pos+1:]) == 6 {
			if _, err := strconv.Atoi(stem[pos+1:]); err == nil {
				stem = stem[:pos]
			}
		}
		if len(stem) > bestLength && (spec == stem || strings.HasPrefix(spec, stem+"-")) {
			best, bestLength = name, len(stem)
		}
	}
	return best
}
