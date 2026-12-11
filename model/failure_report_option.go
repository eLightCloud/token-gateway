package model

import (
	"errors"
	"slices"
	"sync"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/pkg/failurereport"
	"gorm.io/gorm"
)

var failureReportOptionMu sync.Mutex

func SyncFailureReportOption() {
	ticker := time.NewTicker(failurereport.ConfigRefreshInterval)
	defer ticker.Stop()
	for now := range ticker.C {
		if failurereport.NeedsConfigRefresh(now) {
			if err := reloadFailureReportOption(); err != nil {
				common.SysError(common.LogText("failed to load options from database: %s", err.Error()))
			}
		}
	}
}

// An in-flight options scan may contain the mode from before a local stop.
// Re-read the one archive option under its publication lock.
func reloadFailureReportOption() error {
	failureReportOptionMu.Lock()
	defer failureReportOptionMu.Unlock()
	var option Option
	verifiedAt := time.Now()
	err := DB.Where(&Option{Key: failurereport.OptionKey}).Take(&option).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	cfg, err := failurereport.ParseSettings(option.Value)
	if err != nil {
		common.SysLog("ignored invalid option " + option.Key + ": " + err.Error())
		return nil
	}
	publishFailureReportOption(option, cfg, verifiedAt)
	return nil
}

func publishFailureReportOption(option Option, cfg failurereport.Settings, verifiedAt time.Time) {
	common.OptionMapRWMutex.Lock()
	defer common.OptionMapRWMutex.Unlock()
	common.OptionMap[option.Key] = option.Value
	cfg.Publish(verifiedAt)
}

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
	verifiedAt := time.Now()
	err = DB.Transaction(func(tx *gorm.DB) error {
		if err := lockForUpdate(tx).FirstOrCreate(&option, Option{Key: failurereport.OptionKey}).Error; err != nil {
			return err
		}
		var previous failurereport.Settings
		if option.Value != "" {
			var err error
			previous, err = failurereport.ParseSettings(option.Value)
			if err != nil {
				return err
			}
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
			if err := cfg.ApplyStorageTransition(previous, time.Now()); err != nil {
				return err
			}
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
	publishFailureReportOption(option, cfg, verifiedAt)
	BumpSyncTopic(SyncTopicOptions)
	return nil
}
