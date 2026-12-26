package operation_setting

import (
	"strconv"
	"sync/atomic"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/config"
)

// Zero delegates each limit to pluginkit's adaptive default.
type PluginRuntimeSetting struct {
	Concurrency  int `json:"concurrency"`
	MaxParked    int `json:"max_parked"`
	IdlePoolSize int `json:"idle_pool_size"`
}

var pluginRuntimeSetting PluginRuntimeSetting
var pluginRuntimeSnapshot atomic.Pointer[PluginRuntimeSetting]

func init() {
	config.GlobalConfig.Register("plugin_runtime_setting", &pluginRuntimeSetting)
	PublishPluginRuntimeSetting()
}

// PublishPluginRuntimeSetting is called under the option writer lock. Plugin
// admission may run under engine locks and must not wait on the option cache.
func PublishPluginRuntimeSetting() {
	snapshot := pluginRuntimeSetting
	pluginRuntimeSnapshot.Store(&snapshot)
}

func GetPluginRuntimeSetting() PluginRuntimeSetting {
	return *pluginRuntimeSnapshot.Load()
}

func ValidatePluginRuntimeOption(key, value string) error {
	switch key {
	case "plugin_runtime_setting.concurrency", "plugin_runtime_setting.max_parked", "plugin_runtime_setting.idle_pool_size":
		if n, err := strconv.Atoi(value); err != nil || n < 0 {
			return common.NewMessage("Plugin runtime limits must be non-negative integers")
		}
	}
	return nil
}
