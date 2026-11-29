/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/
import { useTranslation } from 'react-i18next'

import { formatPricingAmount } from '@/features/model-pricing/currency'
import { toIntlLocale } from '@/i18n/languages'
import { formatNumber } from '@/lib/format'

import { formatHistoricalCNY } from './historical-billing'

export type BillMoneySnapshot = {
  exchange_rate: string
  quota_per_unit: string
  amount: string
}

export function HistoricalBillAmount({
  quota,
  snapshot,
  variant = 'default',
}: {
  quota: number
  snapshot?: BillMoneySnapshot
  variant?: 'default' | 'compact'
}) {
  const { t, i18n } = useTranslation()
  const usdAmount = snapshot
    ? formatPricingAmount(quota / Number(snapshot.quota_per_unit))
    : undefined
  const cnyAmount = snapshot ? formatHistoricalCNY(snapshot.amount) : undefined

  if (variant === 'compact' && snapshot) {
    return (
      <>
        <span className='block'>{cnyAmount}</span>
        <span
          data-table-text='secondary'
          className='text-muted-foreground block'
        >
          {t('USD {{amount}}', { amount: usdAmount })}
        </span>
      </>
    )
  }

  return (
    <>
      <span>
        {snapshot
          ? usdAmount
          : t('{{amount}} quota', {
              amount: formatNumber(quota, toIntlLocale(i18n.language)),
            })}
      </span>
      <span
        data-table-text={variant === 'compact' ? 'secondary' : undefined}
        className='text-muted-foreground block text-xs'
      >
        {snapshot
          ? `${cnyAmount} · ${t('1 USD = {{rate}} CNY', { rate: snapshot.exchange_rate })}`
          : t('Historical exchange rate unavailable')}
      </span>
    </>
  )
}
