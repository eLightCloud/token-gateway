package model

import (
	"slices"
	"sync"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/pkg/failurereport"
	"gorm.io/gorm"
)

var failureReportOptionMu sync.Mutex

func updateFailureReportOption(value string) error {
	failureReportOptionMu.Lock()
	defer failureReportOptionMu.Unlock()
	cfg, err := failurereport.ParseSettings(value)
	if err != nil {
		return err
	}
	if cfg.Mode != failurereport.CaptureOff && cfg.OSS == (failurereport.OSSSettings{}) {
		return common.NewMessage("Configure OSS before enabling report capture")
	}
	if err := cfg.ValidateLocalDirectory(); err != nil {
		return err
	}
	option := Option{Key: failurereport.OptionKey}
	err = DB.Transaction(func(tx *gorm.DB) error {
		if err := lockForUpdate(tx).FirstOrCreate(&option, Option{Key: failurereport.OptionKey}).Error; err != nil {
			return err
		}
		previous, err := failurereport.ParseSettings(option.Value)
		if err != nil {
			previous = failurereport.Settings{}
		}
		if previous.Mode != "" && previous.Mode != failurereport.CaptureOff &&
			(previous.OSS != cfg.OSS || previous.Directory != cfg.Directory) && cfg.ForgetRetired == "" {
			return common.NewMessage("Turn off report capture before changing storage")
		}
		if forget := cfg.ForgetRetired; forget != "" {
			// Root verifies cleanup on every node because equal paths can
			// refer to different volumes.
			if !slices.Contains(previous.Retired, forget) {
				return common.NewMessage("Archive directory is not retired")
			}
			cfg = previous
			cfg.ForgetRetired = ""
			cfg.Retired = slices.DeleteFunc(cfg.Retired, func(path string) bool { return path == forget })
		} else {
			cfg.Retired = slices.Clone(previous.Retired)
			if previous.Directory != "" && previous.Directory != cfg.Directory && !slices.Contains(cfg.Retired, previous.Directory) {
				cfg.Retired = append(cfg.Retired, previous.Directory)
			}
			cfg.Retired = slices.DeleteFunc(cfg.Retired, func(path string) bool { return path == cfg.Directory })
		}
		if len(cfg.Retired) > 16 {
			return common.NewMessage("Too many previous failure report directories")
		}
		raw, err := common.Marshal(cfg)
		if err != nil {
			return err
		}
		option.Value = string(raw)
		return tx.Save(&option).Error
	})
	if err != nil {
		return err
	}
	BumpSyncTopic(SyncTopicOptions)
	return updateOptionMap(option.Key, option.Value)
}
