import { useTranslation } from 'react-i18next'

import type { CustomerBillData } from '../customer-bill-api'

export function CustomerBillOverview(props: {
  bill: CustomerBillData
  periodEnd: number
  money: (value?: string) => string
}) {
  const { t } = useTranslation()
  const { bill, money } = props
  const hasRefund = Number(bill.refund) > 0
  const coverage = bill.discount_coverage
  const discountIncomplete =
    !coverage || coverage.unknown_scope || coverage.verified < coverage.eligible
  const hasDiscount = Boolean(coverage?.verified && Number(bill.discount) > 0)
  let discount = ''
  if (hasDiscount) {
    discount = discountIncomplete
      ? t('Verified discounts {{amount}}', { amount: money(bill.discount) })
      : t('Saved {{amount}}', { amount: money(bill.discount) })
  }
  let walletLabel = t('Period outflow')
  if (bill.wallet_balance_gap) {
    walletLabel = t('Wallet balance difference')
  } else if (bill.under_review) {
    walletLabel = t('Verified wallet outflow')
  }

  const amounts = [
    { label: t('Opening balance'), value: bill.opening },
    { label: t('Period inflow'), value: bill.inflow },
    {
      label: hasRefund ? t('Period net consumption') : t('Period consumption'),
      value: hasRefund ? bill.net : bill.consumption,
      notes: [
        hasRefund &&
          t('Settled {{consumption}} − refunds {{refund}}', {
            consumption: money(bill.consumption),
            refund: money(bill.refund),
          }),
        discount,
      ].filter(Boolean),
    },
    { label: walletLabel, value: bill.wallet_balance_gap || bill.outflow },
    {
      label:
        bill.until < props.periodEnd
          ? t('Balance at cutoff')
          : t('Closing balance'),
      value: bill.closing,
    },
  ]

  return (
    <dl className='grid grid-cols-2 divide-x rounded-lg border sm:grid-cols-5'>
      {amounts.map(({ label, value, notes }) => (
        <div
          key={label}
          className='last:bg-muted/50 min-w-0 px-3 py-2 max-sm:nth-[2n]:border-r-0 max-sm:nth-[n+3]:border-t sm:px-4 sm:py-3'
        >
          <dt className='text-muted-foreground text-xs'>{label}</dt>
          <dd className='font-semibold wrap-anywhere tabular-nums sm:text-lg'>
            {value ? money(value) : t('Balance pending confirmation')}
          </dd>
          {notes && notes.length > 0 && (
            <dd className='text-muted-foreground mt-1 text-xs wrap-anywhere tabular-nums'>
              {notes.join(' · ')}
            </dd>
          )}
        </div>
      ))}
    </dl>
  )
}
