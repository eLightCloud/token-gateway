import { useTranslation } from 'react-i18next'

import { BillingAppliedRate } from '@/components/billing/billing-discount'

import type { CustomerBillTransaction } from '../customer-bill-api'

export function CustomerBillPricingLine(props: {
  pricing: NonNullable<CustomerBillTransaction['pricing']>
  amount: string
  money: (value?: string) => string
}) {
  const { t } = useTranslation()

  return (
    <p className='text-muted-foreground px-1 pb-2 text-xs wrap-anywhere tabular-nums'>
      <span>
        {t('Base amount')} {props.money(props.pricing.base)}
      </span>
      {' · '}
      <BillingAppliedRate
        source={props.pricing.source}
        ratio={props.pricing.ratio}
      />
      {' · '}
      <span>
        {t('Settled {{amount}}', { amount: props.money(props.amount) })}
      </span>
    </p>
  )
}
