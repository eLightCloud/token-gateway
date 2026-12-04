package model

import (
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/pkg/jsplugin"
	"github.com/QuantumNous/new-api/pkg/seedanceenhance"
)

// TaskAliasTarget is one channel-exposed alias after cross-channel aggregation.
// Declared identifies the plugin capability used to route the request. When
// Seedance channels expose different generations under the same name, it is
// the shared video schema until the selected channel resolves its own profile.
// Mapped is the actual upstream ID when every channel agrees.
type TaskAliasTarget struct {
	Alias          string
	Declared       string
	PluginKey      string
	Mapped         string
	SeedanceFamily bool
}

type taskAliasView struct {
	generation     uint64
	expiresAt      time.Time
	byFold         map[string]TaskAliasTarget
	seedanceModels map[string]bool
}

const taskAliasViewTTL = 60 * time.Second

var (
	taskAliasViewPtr   atomic.Pointer[taskAliasView]
	taskAliasRebuildMu sync.Mutex
)

// ResolveTaskModelAlias returns the channel-exposed alias target for name
// (exact or ASCII-folded). g is the caller's routing generation: a Number
// mismatch or TTL expiry rebuilds the view against that generation.
func ResolveTaskModelAlias(g *jsplugin.RoutingGeneration, name string) (TaskAliasTarget, bool) {
	if g == nil || name == "" {
		return TaskAliasTarget{}, false
	}
	view := loadFreshTaskAliasView(g)
	if view == nil {
		return TaskAliasTarget{}, false
	}
	target, ok := view.byFold[jsplugin.ASCIIFold(name)]
	return target, ok
}

// HasSeedanceVideoBinding includes channels with obsolete protocols, so their
// short model names cannot fall through to an ordinary video relay.
func HasSeedanceVideoBinding(g *jsplugin.RoutingGeneration, name string) bool {
	if g == nil || name == "" {
		return false
	}
	view := loadFreshTaskAliasView(g)
	return view != nil && view.seedanceModels[jsplugin.ASCIIFold(name)]
}

// ResolveTaskPluginModel matches a client model name against a plugin's
// declared models as the host protocols do: a case variant is served under
// the declared spelling, a channel alias under the alias. declared is the
// model of models the name stands for. A nil g matches exact names only.
func ResolveTaskPluginModel(g *jsplugin.RoutingGeneration, name string, models []string, pluginKey string) (served, declared string, ok bool) {
	if slices.Contains(models, name) {
		return name, name, true
	}
	if canonical, found := g.CanonicalModel(name); found {
		if canonical != name {
			if target, ok := ResolveTaskModelAlias(g, name); ok && target.SeedanceFamily && target.Alias == name {
				if target.PluginKey == pluginKey && target.Declared != "" && slices.Contains(models, target.Declared) {
					return target.Alias, target.Declared, true
				}
				return "", "", false
			}
		}
		if !slices.Contains(models, canonical) {
			return "", "", false
		}
		return canonical, canonical, true
	}
	target, found := ResolveTaskModelAlias(g, name)
	if !found || (target.SeedanceFamily && target.PluginKey != pluginKey) || target.Declared == "" || !slices.Contains(models, target.Declared) {
		return "", "", false
	}
	return target.Alias, target.Declared, true
}

func loadFreshTaskAliasView(g *jsplugin.RoutingGeneration) *taskAliasView {
	view := taskAliasViewPtr.Load()
	if taskAliasViewFresh(view, g.Number) {
		return view
	}
	taskAliasRebuildMu.Lock()
	defer taskAliasRebuildMu.Unlock()
	view = taskAliasViewPtr.Load()
	if taskAliasViewFresh(view, g.Number) {
		return view
	}
	rebuilt := buildTaskAliasView(g)
	taskAliasViewPtr.Store(rebuilt)
	return rebuilt
}

func taskAliasViewFresh(view *taskAliasView, generation uint64) bool {
	return view != nil && view.generation == generation && time.Now().Before(view.expiresAt)
}

func rebuildTaskAliasView() {
	taskAliasRebuildMu.Lock()
	defer taskAliasRebuildMu.Unlock()
	taskAliasViewPtr.Store(buildTaskAliasView(jsplugin.DefaultRegistry.Generation()))
}

type taskAliasDraft struct {
	spellings      []string
	byPlugin       map[string]map[string]struct{}
	mapped         string
	seedanceFamily bool
}

func buildTaskAliasView(generation *jsplugin.RoutingGeneration) *taskAliasView {
	genNum := uint64(0)
	if generation != nil {
		genNum = generation.Number
	}
	view := &taskAliasView{
		generation:     genNum,
		expiresAt:      time.Now().Add(taskAliasViewTTL),
		byFold:         make(map[string]TaskAliasTarget),
		seedanceModels: make(map[string]bool),
	}
	if DB == nil {
		return view
	}

	var channels []Channel
	err := DB.Select("id", "type", "models", "model_mapping", "setting").
		Where("status = ?", common.ChannelStatusEnabled).
		Find(&channels).Error
	if err != nil {
		common.SysError(common.LogText("rebuild task alias view: %s", err.Error()))
		return view
	}

	drafts := make(map[string]*taskAliasDraft)
	doubao, _ := generation.Get("doubao")
	for i := range channels {
		channel := &channels[i]
		mappingJSON := channel.GetModelMapping()
		var modelMap map[string]string
		if mappingJSON != "" && mappingJSON != "{}" {
			if err := common.UnmarshalJsonStr(mappingJSON, &modelMap); err != nil {
				common.SysError(common.LogText("task alias view: channel %d model_mapping: %s", channel.Id, err.Error()))
				continue
			}
		}
		bindsDoubao := doubao != nil && channel.BindsDoubaoVideo()
		if !bindsDoubao && len(modelMap) == 0 {
			continue
		}
		var models []string
		var seedanceModels map[string]string
		if bindsDoubao {
			seedanceModels = channel.SeedanceVideoModels()
			for base := range seedanceModels {
				view.seedanceModels[jsplugin.ASCIIFold(base)] = true
			}
			models = channel.GetRoutingModels()
		} else {
			models = channel.GetModels()
		}
		for _, alias := range models {
			base := alias
			if candidate, enhanced := seedanceenhance.SplitEnhanced(alias); enhanced && seedanceModels[candidate] != "" {
				base = candidate
			}
			if canonical, declared := generation.CanonicalModel(alias); declared && (canonical == alias || seedanceModels[base] == "") {
				continue
			}
			tail, cyclic := followChannelModelMapping(modelMap, base)
			if cyclic {
				common.SysError(common.LogText("task alias mapping cycle dropped: channel=%d key=%q", channel.Id, alias))
				continue
			}
			_, family := seedanceModels[base]
			if family {
				view.seedanceModels[jsplugin.ASCIIFold(alias)] = true
				if !channel.SupportsSeedanceV3() {
					continue
				}
			} else if modelMap[alias] == "" {
				continue
			}
			declared, ok := generation.CanonicalModel(tail)
			var plugin *jsplugin.LoadedPlugin
			if family {
				declared, ok = seedanceAliasProfile(doubao, alias, base, tail, declared)
				plugin = doubao
			} else if ok {
				plugin, ok = generation.GetByModel(declared)
				if ok && plugin.Meta.Key == "doubao" && seedanceenhance.IsBaseModel(base, tail) {
					continue
				}
			}
			if !ok {
				continue
			}
			fold := jsplugin.ASCIIFold(alias)
			draft := drafts[fold]
			if draft == nil {
				draft = &taskAliasDraft{byPlugin: make(map[string]map[string]struct{}), mapped: tail, seedanceFamily: family}
				drafts[fold] = draft
			} else if draft.mapped != tail {
				draft.mapped = ""
			}
			draft.seedanceFamily = draft.seedanceFamily || family
			draft.spellings = append(draft.spellings, alias)
			declareds := draft.byPlugin[plugin.Meta.Key]
			if declareds == nil {
				declareds = make(map[string]struct{})
				draft.byPlugin[plugin.Meta.Key] = declareds
			}
			declareds[declared] = struct{}{}
		}
	}

	for _, draft := range drafts {
		alias := draft.spellings[0]
		for _, spelling := range draft.spellings[1:] {
			if spelling < alias {
				alias = spelling
			}
		}
		if len(draft.byPlugin) != 1 {
			pluginKeys := make([]string, 0, len(draft.byPlugin))
			for key := range draft.byPlugin {
				pluginKeys = append(pluginKeys, key)
			}
			common.SysLog(common.LogText("task model alias %q dropped: maps to multiple plugins %v", alias, pluginKeys))
			continue
		}
		var pluginKey, declared string
		for key, declareds := range draft.byPlugin {
			pluginKey = key
			if len(declareds) == 1 {
				for name := range declareds {
					declared = name
				}
			} else if draft.seedanceFamily && pluginKey == "doubao" {
				// Channels may publish one public video name for different
				// generations. The selected channel supplies its real schema.
				declared = seedanceGenericVideoModel
			}
		}
		view.byFold[jsplugin.ASCIIFold(alias)] = TaskAliasTarget{
			Alias:          alias,
			Declared:       declared,
			PluginKey:      pluginKey,
			Mapped:         draft.mapped,
			SeedanceFamily: draft.seedanceFamily,
		}
	}
	return view
}

// followChannelModelMapping walks one channel's mapping the same way
// ModelMappedHelper does: visited-set cycle detection, self-map stops at
// the current hop, a non-self cycle is reported to the caller.
func followChannelModelMapping(modelMap map[string]string, start string) (string, bool) {
	current := start
	visited := map[string]bool{current: true}
	for {
		mapped, exists := modelMap[current]
		if !exists || mapped == "" {
			return current, false
		}
		if visited[mapped] {
			if mapped == current {
				return current, false
			}
			return "", true
		}
		visited[mapped] = true
		current = mapped
	}
}
