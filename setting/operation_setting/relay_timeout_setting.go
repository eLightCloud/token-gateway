package operation_setting

import (
	"strconv"
	"sync/atomic"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
)

const (
	RelayTimeoutPrefix = "relay_timeout_setting."
	totalTimeoutKey    = RelayTimeoutPrefix + "total_seconds"
	headerTimeoutKey   = RelayTimeoutPrefix + "response_header_seconds"
	idleTimeoutKey     = RelayTimeoutPrefix + "stream_idle_seconds"
	drainTimeoutKey    = RelayTimeoutPrefix + "disconnect_drain_seconds"
	maxRelaySeconds    = 24 * 60 * 60
)

type RelayTimeoutSetting struct {
	TotalSeconds           int
	ResponseHeaderSeconds  int
	StreamIdleSeconds      int
	DisconnectDrainSeconds int
}

func (s RelayTimeoutSetting) StreamIdleTimeout() time.Duration {
	return time.Duration(s.StreamIdleSeconds) * time.Second
}

func (s RelayTimeoutSetting) DisconnectDrainTimeout() time.Duration {
	return time.Duration(s.DisconnectDrainSeconds) * time.Second
}

var relayTimeouts atomic.Pointer[RelayTimeoutSetting]

// Keep the existing deployment's timeouts until an administrator saves
// overrides. Previously the same value limited stream idle time and draining.
func initialRelayTimeouts() RelayTimeoutSetting {
	// Out-of-range startup values must not invalidate the whole policy.
	idle := min(constant.StreamingTimeout, maxRelaySeconds)
	if idle <= 0 {
		idle = 300
	}
	return RelayTimeoutSetting{
		TotalSeconds:           min(max(0, common.RelayTimeout), maxRelaySeconds),
		ResponseHeaderSeconds:  min(max(0, common.RelayResponseHeaderTimeout), maxRelaySeconds),
		StreamIdleSeconds:      idle,
		DisconnectDrainSeconds: idle,
	}
}

func RelayTimeoutDefaults() map[string]string {
	s := initialRelayTimeouts()
	return map[string]string{
		totalTimeoutKey:  strconv.Itoa(s.TotalSeconds),
		headerTimeoutKey: strconv.Itoa(s.ResponseHeaderSeconds),
		idleTimeoutKey:   strconv.Itoa(s.StreamIdleSeconds),
		drainTimeoutKey:  strconv.Itoa(s.DisconnectDrainSeconds),
	}
}

func ValidateRelayTimeoutOption(key, value string) error {
	minimum := 0
	switch key {
	case idleTimeoutKey, drainTimeoutKey:
		minimum = 1
	case totalTimeoutKey, headerTimeoutKey:
	default:
		return common.NewMessage("Invalid parameters")
	}
	seconds, err := strconv.Atoi(value)
	if err != nil || seconds < minimum || seconds > maxRelaySeconds {
		return common.NewMessage("Invalid parameters")
	}
	return nil
}

func GetRelayTimeoutSetting() RelayTimeoutSetting {
	if snapshot := relayTimeouts.Load(); snapshot != nil {
		return *snapshot
	}
	return initialRelayTimeouts()
}

// Publish one snapshot after the options transaction commits. Readers never
// share a mutable settings object with an administrator or the sync worker.
func PublishRelayTimeoutSettings(options map[string]string) {
	if options == nil {
		relayTimeouts.Store(nil)
		return
	}
	s := initialRelayTimeouts()
	for key, field := range map[string]*int{
		totalTimeoutKey:  &s.TotalSeconds,
		headerTimeoutKey: &s.ResponseHeaderSeconds,
		idleTimeoutKey:   &s.StreamIdleSeconds,
		drainTimeoutKey:  &s.DisconnectDrainSeconds,
	} {
		if value, ok := options[key]; ok && ValidateRelayTimeoutOption(key, value) == nil {
			*field, _ = strconv.Atoi(value)
		}
	}
	relayTimeouts.Store(&s)
}
