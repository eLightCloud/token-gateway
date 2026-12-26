import { useTranslation } from 'react-i18next'

import { formatPersonalRatio } from '@/features/reseller/format'
import { toIntlLocale } from '@/i18n/languages'

import { useQuote } from '../hooks/use-catalog-prices'
import {
  catalogAmount,
  standardRate,
  unitAmount,
  type Rate,
  type CatalogQuote,
} from '../lib/catalog-prices'
import {
  getDynamicPriceUnitLabelKey,
  type DynamicPriceEntry,
} from '../lib/dynamic-price'
import { taskPriceLabel, taskUsageUnitLabel } from '../lib/task-price-display'
import type { PricingModel, TokenUnit } from '../types'

export function RateBadge({ rate = standardRate }: { rate?: Rate }) {
  const { t, i18n } = useTranslation()
  if (rate.min === 1 && rate.max === 1) return null
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const range = (scale: number) => {
    const low = formatPersonalRatio(String(rate.min * scale), locale),
      high = formatPersonalRatio(String(rate.max * scale), locale)
    return low === high ? low : `${low}–${high}`
  }
  if (rate.max > 1) {
    return (
      <span className='text-muted-foreground text-xs'>
        {t('Price multiplier {{rate}}×', { rate: range(1) })}
      </span>
    )
  }
  return (
    <span className='inline-flex rounded-md bg-emerald-50 px-2 py-0.5 text-xs font-semibold text-emerald-800'>
      {t('{{rate}}% of standard price', {
        rate: range(locale?.startsWith('zh') ? 10 : 100),
      })}
    </span>
  )
}
export function BillingLabel({ quote }: { quote: CatalogQuote }) {
  const { t } = useTranslation()
  const s = quote.summary
  let label = t('Token-based')
  let color = 'bg-blue-50 text-blue-800'
  if (s?.isTaskUsage || quote.model.billing_usage_schema) {
    label = t('Task billing')
    color = 'bg-orange-50 text-orange-800'
  } else if (s?.isTimePricing) {
    label = t('Time-based pricing')
    color = 'bg-violet-50 text-violet-800'
  } else if (
    s &&
    (s.tierCount > 1 || s.hasRequestRules || s.isSpecialExpression)
  ) {
    label = t('Tiered pricing')
    color = 'bg-indigo-50 text-indigo-800'
  } else if (quote.request) {
    label = t('Per Request')
    color = 'bg-slate-100 text-slate-700'
  }
  return (
    <span
      className={`inline-block rounded-md px-2 py-1 text-xs font-medium ${color}`}
    >
      {label}
      {s?.isTimePricing && s.tier?.label === 'peak' && (
        <> · {t('Peak hours')}</>
      )}
      {s?.isTimePricing && s.tier?.label === 'valley' && (
        <> · {t('Off-peak hours')}</>
      )}
    </span>
  )
}
export function PriceLabel({
  entry,
  unit,
}: {
  entry: DynamicPriceEntry
  unit: TokenUnit
}) {
  const { t, i18n } = useTranslation()
  const label =
    entry.labelKind === 'schema'
      ? taskPriceLabel(
          entry.description,
          entry.field,
          i18n.resolvedLanguage || i18n.language
        )
      : t(entry.shortLabel)
  const suffix =
    entry.unit === 'token'
      ? `1${unit} Token`
      : taskUsageUnitLabel(
          entry,
          i18n.resolvedLanguage || i18n.language,
          t(getDynamicPriceUnitLabelKey(entry) ?? 'unit')
        )
  return (
    <>
      {label} <span className='text-muted-foreground text-xs'>/ {suffix}</span>
    </>
  )
}
export function ListQuote({
  model,
  unit,
  rate = standardRate,
  part,
}: {
  model: PricingModel
  unit: TokenUnit
  rate?: Rate
  part: 'billing' | 'cache' | 'prices' | 'card'
}) {
  const { t } = useTranslation()
  const quote = useQuote(model)
  const amount = (entry?: DynamicPriceEntry) =>
    entry ? unitAmount(entry, unit, rate) : '—'
  const prices = [
    [t('Input'), quote.input],
    [t('Output'), quote.output],
    [t('Cache Read'), quote.cache],
  ] as const
  if (part === 'billing') return <BillingLabel quote={quote} />
  if (part === 'cache') {
    return (
      <div className='flex justify-between gap-1 md:justify-end'>
        <span className='catalog-mobile-label'>{t('Cache Read')}</span>
        <span className='font-mono'>{amount(quote.cache)}</span>
      </div>
    )
  }
  if (!quote.input && !quote.output) {
    const item = quote.request ?? quote.entries[0]
    const example = quote.example
    if (!example && !item) {
      return (
        <span className='text-muted-foreground text-xs'>
          {t('See pricing rules')}
        </span>
      )
    }
    return (
      <div className='text-sm'>
        <span className='text-muted-foreground block text-xs'>
          {example?.label ?? <PriceLabel entry={item} unit={unit} />}
        </span>
        <span className='font-mono'>
          {example ? catalogAmount(example.total, rate) : amount(item)}
        </span>
      </div>
    )
  }
  return (
    <div
      className={
        part === 'card'
          ? 'grid gap-2 text-sm'
          : 'grid grid-cols-2 gap-2 md:text-right'
      }
    >
      {prices.slice(0, part === 'card' ? 3 : 2).map(([label, entry]) => (
        <div
          key={label}
          className={part === 'card' ? 'flex justify-between gap-2' : ''}
        >
          <span
            className={
              part === 'card' ? 'text-muted-foreground' : 'catalog-mobile-label'
            }
          >
            {label}
          </span>
          <span className='block font-mono'>{amount(entry)}</span>
        </div>
      ))}
    </div>
  )
}
