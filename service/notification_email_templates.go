package service

import (
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/relaykit/dto"
)

func notificationEmailKind(event string) common.EmailKind {
	switch event {
	case dto.NotifyTypeQuotaExceed:
		return common.EmailQuotaWarning
	case dto.NotifyTypeChannelTest:
		return common.EmailChannelTest
	case dto.NotifyTypeChannelUpdate:
		return common.EmailModelUpdate
	}
	if strings.HasPrefix(event, dto.NotifyTypeChannelUpdate+"_") {
		return common.EmailChannelStatus
	}
	return common.EmailNotice
}

func notifyChannelAutoDisabled(id int, name, reason string, keyOnly bool) {
	params := map[string]any{"Name": name, "Id": id, "Reason": reason}
	NotifyChannelWatchers(formatNotifyType(id, common.ChannelStatusAutoDisabled), func(lang string, email bool) (string, string) {
		title := i18n.Translate(lang, i18n.MsgChannelNotifyDisabledSubject, params)
		if !email {
			return title, i18n.Translate(lang, i18n.MsgChannelNotifyDisabledContent, params)
		}
		summary := i18n.Translate(lang, "channel.mail_disabled_summary")
		if keyOnly {
			title = i18n.Translate(lang, "channel.mail_key_disabled_subject", params)
			summary = i18n.Translate(lang, "channel.mail_key_disabled_summary")
		}
		return title, common.EmailBrief{
			Summary: summary,
			Details: []common.EmailDetail{{Label: i18n.Translate(lang, "channel.mail_disable_reason"), Text: reason}},
		}.HTML()
	})
}
