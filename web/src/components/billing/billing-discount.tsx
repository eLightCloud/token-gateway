import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import {
  Collapsible,
  CollapsibleContent,
  CollapsibleTrigger,
} from '@/components/ui/collapsible'
import { toIntlLocale } from '@/i18n/languages'
import { formatNumber } from '@/lib/format'

export type BillingPricing = {
  source?: string
  ratio: string
  base_quota: number
  discount_quota: number
  markup_quota: number
}

export type BillingDiscountCoverage = {
  base_quota?: number
  charged_quota?: number
  discount_quota: number
  markup_quota: number
  eligible: number
  verified: number
  unknown_scope?: boolean
  rates?: Record<string, BillingPricing & { charged_quota: number }>
}

export function BillingDiscountTotal(props: {
  coverage?: BillingDiscountCoverage
  procurement?: boolean
  format?: (value: number) => string
  amountOnly?: boolean
  amountText?: string
}) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const amount =
    props.format ?? ((value: number) => formatNumber(value, locale))
  const coverage = props.coverage
  const rates = Object.entries(coverage?.rates ?? {})
  const empty = coverage && !coverage.unknown_scope && coverage.eligible === 0
  const discount =
    coverage?.verified || empty
      ? (props.amountText ?? amount(coverage.discount_quota))
      : '—'
  if (props.amountOnly) return <span className='tabular-nums'>{discount}</span>
  let description = ''
  if (coverage && !empty && !coverage.verified) {
    description = t('Missing historical pricing evidence')
  } else if (
    coverage &&
    (coverage.unknown_scope || coverage.verified < coverage.eligible)
  ) {
    description = t('Discount amount includes verifiable consumption only')
  }
  return (
    <div className='tabular-nums'>
      {discount}
      {description ? (
        <span className='text-muted-foreground block text-xs font-normal'>
          {description}
        </span>
      ) : null}
      {coverage?.verified && coverage.base_quota != null ? (
        <Collapsible className='text-muted-foreground text-xs font-normal'>
          <CollapsibleTrigger
            render={
              <Button
                variant='link'
                size='sm'
                className='h-auto px-0 text-xs'
              />
            }
          >
            {t('Applied pricing')}
          </CollapsibleTrigger>
          <CollapsibleContent className='space-y-1'>
            <p>
              {t('Base amount')} {amount(coverage.base_quota)}
            </p>
            {rates.length > 1 ? (
              <ul className='space-y-1'>
                {rates.map(([key, rate]) => (
                  <li key={key}>
                    <BillingAppliedRate
                      source={rate.source}
                      ratio={rate.ratio}
                      procurement={props.procurement}
                    />
                    <span className='block'>
                      {props.procurement
                        ? t('Settlement discount amount')
                        : t('Customer discount')}{' '}
                      {amount(rate.discount_quota)}
                    </span>
                  </li>
                ))}
              </ul>
            ) : null}
          </CollapsibleContent>
        </Collapsible>
      ) : null}
    </div>
  )
}

export function BillingAppliedRate(props: {
  source?: string
  ratio: string
  procurement?: boolean
}) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const sources: Record<string, string> = {
    organization: t('Organization agreed price'),
    user: t('Personal agreed price'),
    agent: t('Agent agreed price'),
    system: t('At base price'),
  }
  const rate = Number(props.ratio)
  const number = (value: number) =>
    new Intl.NumberFormat(locale, { maximumFractionDigits: 6 }).format(value)
  let label = t('Base rate')
  if (rate < 1) {
    label = t('{{factor}}× of base price', {
      factor: number(rate),
      fold: number(rate * 10),
    })
  }
  if (rate > 1) {
    label = t('Agreed rate {{factor}}×', { factor: number(rate) })
  }
  if (props.source === 'system' && rate === 1) return sources.system
  const prefix = props.procurement
    ? t('Settlement rate')
    : sources[props.source ?? '']
  return prefix ? `${prefix} · ${label}` : label
}

export function BillingDiscountDetail(props: {
  price?: BillingPricing
  kind: string
  status?: string
  procurement?: boolean
  format?: (value: number) => string
  compact?: boolean
  amountOnly?: boolean
}) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const amount =
    props.format ?? ((value: number) => formatNumber(value, locale))
  const price = props.price
  if (props.amountOnly) {
    return <span>{price ? amount(price.discount_quota) : '—'}</span>
  }
  if (!price) {
    const reason =
      props.status === 'missing' ||
      (!props.status &&
        ['settle', 'consume', 'net', 'review'].includes(props.kind))
        ? t('Missing historical pricing evidence')
        : undefined
    return (
      <span className='block'>
        —
        {reason ? (
          <span className='text-muted-foreground block text-xs'>{reason}</span>
        ) : null}
      </span>
    )
  }
  const discount = amount(price.discount_quota)
  if (props.compact) return <span>{discount}</span>
  return (
    <Collapsible className='whitespace-normal'>
      <span className='font-medium tabular-nums'>{discount}</span>
      <CollapsibleTrigger
        render={
          <Button
            variant='link'
            size='sm'
            className='ml-2 h-auto px-0 text-xs'
          />
        }
      >
        {props.procurement
          ? t('Settlement pricing details')
          : t('Applied pricing')}
      </CollapsibleTrigger>
      <CollapsibleContent className='text-muted-foreground space-y-1 text-xs'>
        <div>
          <BillingAppliedRate
            source={price.source}
            ratio={price.ratio}
            procurement={props.procurement}
          />
        </div>
        <div>
          {t('Base amount')} {amount(price.base_quota)}
        </div>
      </CollapsibleContent>
    </Collapsible>
  )
}

export function BillingProcurementMovement(props: {
  kind: string
  value?: number
  format: (value: number) => string
}) {
  const { t } = useTranslation()
  if (props.kind === 'reserve' || props.kind === 'wallet_reserve') {
    return t('Pending settlement')
  }
  if (props.kind === 'release' || props.value === undefined) return '—'
  return (
    <span className='block tabular-nums'>
      {props.format(props.value)}
      {props.value < 0 ? (
        <span className='text-muted-foreground block text-xs'>
          {t('Settlement refund amount')}
        </span>
      ) : null}
    </span>
  )
}
