package controller

import (
	"fmt"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/relaykit/types"
)

const channelMailFailureLimit = 10

func (summary *channelTestSummary) recordResult(channel *model.Channel, apiErr *types.NewAPIError, localErr error) {
	summary.Tested++
	if apiErr == nil && localErr == nil {
		summary.Succeeded++
		return
	}
	summary.Failed++
	var reason string
	if apiErr != nil {
		reason = string(apiErr.GetErrorCode())
		if apiErr.StatusCode > 0 {
			reason += fmt.Sprintf(" (HTTP %d)", apiErr.StatusCode)
		}
	} else {
		reason = localErr.Error()
	}
	summary.failures = append(summary.failures, channelMailFailure(channel, reason))
}

func channelMailFailure(channel *model.Channel, reason string) string {
	reason = common.MaskSensitiveInfo(reason, channel.GetBaseURL())
	return fmt.Sprintf("#%d %.120s — %.320s", channel.Id, channel.Name, reason)
}

func channelFailureDetails(lang string, failures []string, total int) common.EmailDetail {
	return common.EmailDetail{
		Label: i18n.Translate(lang, "channel.mail_failed_details", map[string]any{"Shown": len(failures), "Total": total}),
		Text:  strings.Join(failures, "\n"),
	}
}

func (summary channelTestSummary) notification(lang string, email bool) (string, string) {
	if !email {
		return i18n.Translate(lang, i18n.MsgChannelTestCompletedSubject), i18n.Translate(lang, i18n.MsgChannelTestCompletedContent)
	}
	params := map[string]any{"Tested": summary.Tested, "Succeeded": summary.Succeeded, "Failed": summary.Failed}
	return i18n.Translate(lang, "channel.mail_test_subject", params), common.EmailBrief{
		Summary: i18n.Translate(lang, "channel.mail_test_summary", params),
		Details: []common.EmailDetail{channelFailureDetails(lang, summary.failures, summary.Failed)},
	}.HTML()
}
