import { useTranslation } from 'react-i18next'

import { toIntlLocale } from '@/i18n/languages'
import { formatChannelTestCharge } from '@/lib/billing-amount'
import { formatNumber } from '@/lib/format'
import { useSystemConfigStore } from '@/stores/system-config-store'

import { formatResponseTime } from '../../lib'
import type { ChannelTestUsage } from '../../types'

export function ChannelTestChargeNotice() {
  const { t } = useTranslation()
  return t(
    "Manual tests are charged to the initiating user's balance at platform rates. See Common Logs for details."
  )
}

export function ChannelTestUsageSummary(props: {
  usage?: ChannelTestUsage
  responseTime?: number
}) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  useSystemConfigStore((state) => state.config.currency)
  const usage = props.usage
  const quota = usage?.charged_quota
  let charge = '—'
  if (quota != null && Number.isSafeInteger(quota) && quota >= 0) {
    const raw = t('{{amount}} quota', { amount: formatNumber(quota, locale) })
    const amount = formatChannelTestCharge(quota, locale)
    charge = amount ?? raw
    if (amount != null && quota > 0) charge = `${amount} (${raw})`
  }

  const hasTokens =
    usage?.prompt_tokens != null || usage?.completion_tokens != null
  return (
    <div className='grid gap-0.5 tabular-nums'>
      <div
        className='text-muted-foreground flex flex-wrap items-center gap-x-2'
        data-table-text='secondary'
      >
        {props.responseTime != null && (
          <span>{formatResponseTime(props.responseTime, t)}</span>
        )}
        {hasTokens ? (
          <span>
            {t('Input')} {formatNumber(usage.prompt_tokens, locale)} ·{' '}
            {t('Output')} {formatNumber(usage.completion_tokens, locale)}{' '}
            {t('Tokens')}
            {usage.tokens_estimated && ` (${t('Local estimate')})`}
          </span>
        ) : (
          t('No token usage reported')
        )}
      </div>
      <span>
        {t('Account charge')} {charge}
      </span>
    </div>
  )
}
