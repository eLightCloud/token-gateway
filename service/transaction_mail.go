package service

import (
	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/i18n"
)

func EmailDeliveryTestMail(lang string) (string, string) {
	return i18n.Translate(lang, i18n.MsgEmailDeliveryTestSubject),
		common.EmailBrief{Summary: i18n.Translate(lang, i18n.MsgEmailDeliveryTestReceived)}.HTML()
}

func lowQuotaMail(lang, remaining string) string {
	return common.EmailBrief{
		Summary:     i18n.Translate(lang, i18n.MsgNotifyQuotaMailRemaining, map[string]any{"Quota": remaining}),
		ActionLabel: i18n.Translate(lang, i18n.MsgNotifyQuotaMailWallet),
		ActionURL:   PaymentReturnURL("/wallet"),
	}.HTML()
}
