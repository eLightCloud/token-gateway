import { useTranslation } from 'react-i18next'

import { toIntlLocale } from '@/i18n/languages'
import { formatBillQuota } from '@/lib/billing-amount'
import { getCurrencyLabel } from '@/lib/currency'
import { formatNumber } from '@/lib/format'

import type { BillMoneySnapshot } from './historical-bill-amount'
import { formatHistoricalCNY } from './historical-billing'

export function BillingDisplayAmount(props: {
  quota: number
  snapshot?: BillMoneySnapshot
  showAuditDetails?: boolean
  formatAmount?: typeof formatBillQuota
}) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  return (
    <>
      <span className='block tabular-nums'>
        {(props.formatAmount ?? formatBillQuota)(props.quota, locale)}
      </span>
      <span className='text-muted-foreground block text-xs'>
        {props.snapshot
          ? `${t('Historical CNY amount')} ${formatHistoricalCNY(props.snapshot.amount)}`
          : t('Historical exchange rate unavailable')}
      </span>
      {props.showAuditDetails && (
        <span className='text-muted-foreground block text-xs'>
          {t('{{amount}} quota', { amount: formatNumber(props.quota, locale) })}
          {props.snapshot &&
            ` · ${t('1 USD = {{rate}} CNY', { rate: props.snapshot.exchange_rate })}`}
        </span>
      )}
    </>
  )
}

export function BillingAmountBasis() {
  const { t } = useTranslation()
  const unit = getCurrencyLabel()
  return (
    <span>
      {t('Amounts use current currency settings')} ·{' '}
      {unit === 'Tokens' ? t('Billing quota') : unit}
    </span>
  )
}
