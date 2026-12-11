package model

import (
	"maps"
	"math"
	"strconv"
	"strings"
	"sync"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/config"
	"github.com/QuantumNous/new-api/setting/performance_setting"
)

const performanceOptionPrefix = "performance_setting."

var performanceOptionMu sync.Mutex

var performanceNumberLimits = map[string]struct{ min, max int64 }{
	"performance_setting.disk_cache_threshold_mb":  {1, math.MaxInt64 >> 20},
	"performance_setting.disk_cache_max_size_mb":   {100, math.MaxInt64 >> 20},
	"performance_setting.monitor_cpu_threshold":    {0, math.MaxInt},
	"performance_setting.monitor_memory_threshold": {0, 100},
	"performance_setting.monitor_disk_threshold":   {0, 100},
}

// UpdatePerformanceOptions validates the performance form before committing any of its fields.
// The returned field lets the console highlight the invalid path or value.
func UpdatePerformanceOptions(values map[string]string) (string, error) {
	if len(values) == 0 {
		return "", common.NewMessage("Invalid parameters")
	}
	values = maps.Clone(values)
	for key, value := range values {
		switch key {
		case common.DeploymentDiskPathOption, common.DiskCachePathOption:
			values[key] = strings.TrimSpace(value)
			if err := common.ValidatePerformanceDiskPath(key, values[key]); err != nil {
				return key, err
			}
		case "performance_setting.disk_cache_enabled", "performance_setting.monitor_enabled":
			if value != "true" && value != "false" {
				return key, common.NewMessage("Invalid parameters")
			}
		default:
			limits, known := performanceNumberLimits[key]
			number, err := strconv.Atoi(value)
			if !known || err != nil || int64(number) < limits.min || int64(number) > limits.max {
				return key, common.NewMessage("Invalid parameters")
			}
		}
	}
	return "", UpdateOptionsBulk(values)
}

// Apply the committed fields together so a new switch can only be observed with its new path.
func publishPerformanceOptions(values map[string]string) {
	if len(values) == 0 {
		return
	}
	fields := make(map[string]string, len(values))
	for key, value := range values {
		fields[strings.TrimPrefix(key, performanceOptionPrefix)] = value
	}
	common.OptionMapRWMutex.Lock()
	defer common.OptionMapRWMutex.Unlock()
	maps.Copy(common.OptionMap, values)
	config.UpdateConfigFromMap(performance_setting.GetPerformanceSetting(), fields)
	performance_setting.UpdateAndSync()
}
