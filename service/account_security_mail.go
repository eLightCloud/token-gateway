package service

import (
	"html"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/i18n"
)

// Only fixed event labels can enter the inbox subject. Provider names and
// other caller-supplied details stay in the escaped message body.
var accountSecurityEventLabels = map[string]string{
	i18n.MsgSecurityEventPasswordUpdated:                                                     i18n.MsgSecurityEventPasswordUpdated,
	i18n.MsgSecurityEventEmailChangeRequested:                                                i18n.MsgSecurityEventEmailChangeRequested,
	i18n.MsgSecurityEventEmailChanged:                                                        i18n.MsgSecurityEventEmailChanged,
	i18n.MsgSecurityEventEmailConfirmed:                                                      i18n.MsgSecurityEventEmailConfirmed,
	i18n.MsgSecurityEventLoginLinked:                                                         i18n.MsgSecurityEventLoginLinkedTitle,
	i18n.MsgSecurityEventLoginUnlinked:                                                       i18n.MsgSecurityEventLoginUnlinked,
	i18n.MsgSecurityEventWeChatLinked:                                                        i18n.MsgSecurityEventWeChatLinked,
	"security_mail.agent_activation.completed":                                               "security_mail.agent_activation.completed",
	"Your account password was set.":                                                         i18n.MsgSecurityEventPasswordSet,
	"Your account password was reset.":                                                       i18n.MsgSecurityEventPasswordReset,
	"An administrator approved MFA recovery. Contact support immediately if unexpected.":     i18n.MsgSecurityEventMFARecoveryApproved,
	"An administrator approved Passkey recovery. Contact support immediately if unexpected.": i18n.MsgSecurityEventPasskeyRecoveryApproved,
	"Your authenticator is being replaced.":                                                  i18n.MsgSecurityEventAuthenticatorReplacement,
	"Your authenticator is being replaced. Complete setup before using the dashboard.":       i18n.MsgSecurityEventAuthenticatorReplacement,
	"An administrator requested an email address change after identity verification. Contact support if unexpected.": i18n.MsgSecurityEventAdminEmailRequested,
	"Your account email address was changed after administrative identity verification":                              i18n.MsgSecurityEventAdminEmailChanged,
	"Your new email address was verified and applied":                                                                i18n.MsgSecurityEventEmailApplied,
	"Two-factor authentication was enabled":                                                                          i18n.MsgSecurityEventTwoFactorEnabled,
	"Two-factor authentication was disabled":                                                                         i18n.MsgSecurityEventTwoFactorDisabled,
}

func accountSecurityChangeMail(lang, eventKey string, args ...map[string]any) (string, string) {
	subject := i18n.Translate(lang, i18n.MsgEmailSecurityNoticeSubject, map[string]any{"SystemName": common.SystemName})
	event := i18n.Translate(lang, eventKey, args...)
	if key, known := accountSecurityEventLabels[eventKey]; known {
		label := i18n.Translate(lang, key)
		subject = common.SystemName + " — " + label
		if eventKey != i18n.MsgSecurityEventLoginLinked {
			event = label
		}
	}
	if eventKey == "Your authenticator is being replaced. Complete setup before using the dashboard." {
		event = i18n.Translate(lang, i18n.MsgSecurityEventAuthenticatorSetupRequired)
	}
	changed := i18n.Translate(lang, i18n.MsgEmailSecurityNoticeChanged, map[string]any{"Event": event})
	advice := i18n.Translate(lang, i18n.MsgEmailSecurityNoticeAdvice)
	return subject, "<p>" + html.EscapeString(changed) + "</p><p>" + html.EscapeString(advice) + "</p>"
}
