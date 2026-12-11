package failurereport

import (
	"crypto/sha256"
	"encoding/hex"
	"time"

	"github.com/QuantumNous/new-api/common"
)

const ConfigRefreshInterval = time.Minute
const configValidity = 3 * ConfigRefreshInterval

func (s *Settings) canCapture(now time.Time) bool {
	return s.Mode.enabled() && (s.validUntil == nil || now.UnixNano() < s.validUntil.Load())
}

// A slow general options sync must not leave a healthy node stuck with an expired setting.
func NeedsConfigRefresh(now time.Time) bool {
	cfg := configured.Load()
	return cfg != nil && cfg.validUntil != nil && now.Add(ConfigRefreshInterval).UnixNano() >= cfg.validUntil.Load()
}

// ApplyStorageTransition derives the migration state from the locked, persisted
// option. The client cannot shorten retention or re-enable unbound legacy files.
func (s *Settings) ApplyStorageTransition(previous Settings, now time.Time) error {
	changedOSS := previous.OSS != s.OSS
	if previous.Mode.enabled() && (changedOSS || previous.Directory != s.Directory) {
		return common.NewMessage("Turn off report capture before changing storage")
	}
	hadOSS := previous.OSS != (OSSSettings{})
	if hadOSS && changedOSS {
		if previous.OSSChangeAfter == 0 {
			return common.NewMessage("Save the current OSS settings with capture off to start the 48-hour retention period")
		}
		if now.Unix() < previous.OSSChangeAfter {
			return common.NewMessage("Keep the current OSS destination until the 48-hour report retention period ends")
		}
	}
	s.BoundSpoolOnly = previous.BoundSpoolOnly || hadOSS && changedOSS
	s.OSSChangeAfter = previous.OSSChangeAfter
	switch {
	case s.Mode.enabled() || s.OSS == (OSSSettings{}):
		s.OSSChangeAfter = 0
	case changedOSS:
		// This destination has never captured a report.
		s.OSSChangeAfter = now.Unix()
	case previous.OSSChangeAfter == 0:
		// Also covers an existing disabled installation with unknown stop time.
		// An isolated node can still finish a request under its last verified configuration.
		s.OSSChangeAfter = now.Add(configValidity + retention).Truncate(time.Second).Add(time.Second).Unix()
	}
	return nil
}

func (s OSSSettings) destinationID() string {
	sum := sha256.Sum256([]byte(s.Endpoint + "/" + s.Bucket + "/" + s.Prefix))
	return hex.EncodeToString(sum[:])
}
