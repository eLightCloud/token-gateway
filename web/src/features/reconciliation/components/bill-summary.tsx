import { useTranslation } from 'react-i18next'

import { BillingDiscountTotal } from '@/components/billing/billing-discount'
import { BillingAmountBasis } from '@/components/billing/billing-display-amount'
import { formatHistoricalCNY } from '@/components/billing/historical-billing'
import { Skeleton } from '@/components/ui/skeleton'
import { toIntlLocale } from '@/i18n/languages'
import { formatBillQuota } from '@/lib/billing-amount'

import { formatPlatformBillUSD } from '../customer-bill-money'
import type { BillSummary } from '../types'

const numberFormatter = new Intl.NumberFormat()

function SummaryMetric(props: { label: string; value: string }) {
  return (
    <div className='min-w-0 px-3 py-2'>
      <p className='text-muted-foreground text-xs'>{props.label}</p>
      <p className='mt-0.5 text-lg font-semibold tracking-tight wrap-anywhere tabular-nums'>
        {props.value}
      </p>
    </div>
  )
}

export function BillSummaryPanel(props: {
  summary?: BillSummary
  isLoading: boolean
  note?: string
}) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  if (props.isLoading) {
    return <Skeleton className='h-32 w-full rounded-none' />
  }
  if (!props.summary) return null

  const totalTokens =
    props.summary.prompt_tokens + props.summary.completion_tokens
  const history = props.summary.historical_amounts
  const hasHistory =
    history && (history.recorded > 0 || props.summary.record_count === 0)
  const isCustomer = props.summary.perspective === 'customer'
  const money = (value: number) =>
    isCustomer
      ? formatBillQuota(value, locale)
      : formatPlatformBillUSD(value, locale)
  return (
    <section className='border-border border-b'>
      <div className='flex flex-wrap items-baseline gap-x-3 gap-y-1 border-b px-3 py-2'>
        <h2 className='font-semibold'>{t('Overall usage')}</h2>
        <p className='text-muted-foreground text-xs'>
          {isCustomer ? <BillingAmountBasis /> : 'USD'}
        </p>
        {props.note && (
          <p className='text-muted-foreground text-xs'>{props.note}</p>
        )}
        {isCustomer ? (
          <p className='text-muted-foreground text-xs tabular-nums sm:ml-auto'>
            {t('Confirmed consumption')}: {money(props.summary.consume_quota)} ·{' '}
            {t('Post-settlement refunds')}:{' '}
            {money(Math.abs(props.summary.refund_quota))}
          </p>
        ) : null}
      </div>
      <div className='divide-border grid grid-cols-2 divide-x min-[480px]:grid-cols-3 xl:grid-cols-5'>
        <SummaryMetric
          label={
            isCustomer
              ? t('Recorded net expense')
              : t('Platform recorded consumption')
          }
          value={money(props.summary.net_quota)}
        />
        {isCustomer && hasHistory && history.net_cny !== undefined ? (
          <SummaryMetric
            label={t('Recorded historical amount')}
            value={formatHistoricalCNY(history.net_cny)}
          />
        ) : null}
        {isCustomer ? (
          <div className='px-4 py-2'>
            <p className='text-muted-foreground text-xs'>
              {t('Customer discount')}
            </p>
            <BillingDiscountTotal
              coverage={props.summary.customer_discount}
              format={money}
            />
          </div>
        ) : null}
        <SummaryMetric
          label={isCustomer ? t('Bill records') : t('Consumption records')}
          value={numberFormatter.format(props.summary.record_count)}
        />
        <SummaryMetric
          label={t('Input Tokens')}
          value={numberFormatter.format(props.summary.prompt_tokens)}
        />
        <SummaryMetric
          label={t('Output Tokens')}
          value={numberFormatter.format(props.summary.completion_tokens)}
        />
        <SummaryMetric
          label={t('Total tokens')}
          value={numberFormatter.format(totalTokens)}
        />
      </div>
      {isCustomer && Boolean(history?.missing) && (
        <p className='text-muted-foreground px-4 pb-3 text-xs'>
          {t('Records without a historical exchange rate: {{count}}', {
            count: history?.missing ?? 0,
          })}
        </p>
      )}
    </section>
  )
}
