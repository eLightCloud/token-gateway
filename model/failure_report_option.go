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
	cfg, err := failurereport.ParseStoredSettings(option.Value)
	if err != nil {
		common.SysLog("ignored invalid option " + option.Key + ": " + err.Error())
		return nil
	}
	if cfg.HasExpiredHistory() {
		// A concurrent administrator may already have replaced the destination.
		// Never rewrite a different row snapshot during background cleanup.
		err = DB.Transaction(func(tx *gorm.DB) error {
			var current Option
			if err := lockForUpdate(tx).Where(&Option{Key: failurereport.OptionKey}).Take(&current).Error; err != nil {
				return err
			}
			if current.Value != option.Value {
				cfg, err = failurereport.ParseStoredSettings(current.Value)
				return err
			}
			clean, err := cfg.StoredValue()
			if err != nil {
				return err
			}
			return tx.Model(&current).Update("value", clean).Error
		})
		if err != nil {
			return err
		}
	}
	return publishFailureReportOption(cfg, verifiedAt)
}

func publishFailureReportOption(cfg failurereport.Settings, verifiedAt time.Time) error {
	public, err := common.Marshal(cfg)
	if err != nil {
		return err
	}
	common.OptionMapRWMutex.Lock()
	defer common.OptionMapRWMutex.Unlock()
	common.OptionMap[failurereport.OptionKey] = string(public)
	cfg.Publish(verifiedAt)
	return nil
}

var ErrArchiveVerificationRequired = errors.New("additional verification required for OSS settings")

func UpdateFailureReportOption(value string, verified bool) error {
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
		if option.Key != failurereport.OptionKey {
			return common.NewMessage("Invalid failure report settings")
		}
		var previous failurereport.Settings
		if option.Value != "" {
			var err error
			previous, err = failurereport.ParseStoredSettings(option.Value)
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
			// Check both sides under the row lock, including attempts to clear a
			// saved key or replace it with an instance role from a stale browser.
			if !verified && cfg.OSS.RequiresVerification(previous.OSS) {
				return ErrArchiveVerificationRequired
			}
			if err := cfg.OSS.ResolveCredentials(value, previous.OSS); err != nil {
				return err
			}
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
		raw, err := cfg.StoredValue()
		if err != nil {
			return err
		}
		option.Value = raw
		return tx.Save(&option).Error
	})
	if err != nil {
		return err
	}
	if err := publishFailureReportOption(cfg, verifiedAt); err != nil {
		return err
	}
	BumpSyncTopic(SyncTopicOptions)
	return nil
}
