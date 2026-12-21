package model

import (
	"errors"
	"strconv"
	"strings"
)

const (
	claudeRecoveryEnabled  = "claude_recovery.enabled"
	claudeRecoveryChannels = "claude_recovery.channel_ids"
)

// ClaudeRecoveryPolicy is published atomically with the other routing options.
type ClaudeRecoveryPolicy struct {
	enabled  bool
	channels map[int]bool
}

func (p ClaudeRecoveryPolicy) Allows(channel int) bool {
	return p.enabled && channel > 0 && (len(p.channels) == 0 || p.channels[channel])
}

func (p *ClaudeRecoveryPolicy) parse(options map[string]string) error {
	switch options[claudeRecoveryEnabled] {
	case "true":
		p.enabled = true
	case "false":
	default:
		return errors.New("invalid Claude recovery switch")
	}
	ids := strings.TrimSpace(options[claudeRecoveryChannels])
	if ids == "" {
		return nil
	}
	p.channels = make(map[int]bool)
	for id := range strings.SplitSeq(ids, ",") {
		id = strings.TrimSpace(id)
		n, err := strconv.Atoi(id)
		if err != nil || n <= 0 || strconv.Itoa(n) != id || int64(n) > 1<<53-1 {
			return errors.New("invalid Claude recovery channel IDs")
		}
		p.channels[n] = true
	}
	return nil
}
