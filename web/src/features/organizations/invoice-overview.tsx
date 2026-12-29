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

import { BillingDiscountTotal } from '@/components/billing/billing-discount'
import { Skeleton } from '@/components/ui/skeleton'
import { formatTimestampInBeijingTime } from '@/lib/beijing-time'

import {
  formatInvoiceConsumption,
  formatOrganizationInvoiceUSD,
} from './invoice-format'
import { organizationInvoiceNeedsExpenseReview } from './invoice-presentation'
import { OrganizationInvoiceReconciliation } from './invoice-reconciliation'
import type {
  OrganizationInvoice,
  OrganizationInvoiceParams,
} from './invoice-types'

export function OrganizationInvoiceOverview(props: {
  invoice?: OrganizationInvoice
  params: OrganizationInvoiceParams
  isLoading: boolean
}) {
  const { t } = useTranslation()
  const invoice = props.invoice
  const delivery = invoice?.export
  const discount = delivery?.customer_discount
  const start = invoice?.period?.start_date ?? props.params.start_date
  const end = invoice?.period?.end_date ?? props.params.end_date
  const differentPeriod =
    start !== props.params.start_date || end !== props.params.end_date
  const asOf = invoice?.coverage.as_of
  let amountLabel = t('Consumption total')
  if (invoice?.coverage.status === 'partial') {
    amountLabel = t('Covered consumption subtotal')
  } else if (organizationInvoiceNeedsExpenseReview(invoice)) {
    amountLabel = t('Confirmed usage subtotal')
  }

  return (
    <div className='space-y-2'>
      <dl className='text-muted-foreground flex flex-wrap items-baseline gap-x-5 gap-y-1 border-t pt-2 text-sm'>
        <div className='flex flex-wrap items-baseline gap-x-2'>
          <dt>{amountLabel}</dt>
          <dd className='text-foreground text-base font-semibold tabular-nums'>
            {props.isLoading || !invoice ? (
              <Skeleton className='h-4 w-20' />
            ) : (
              formatInvoiceConsumption(invoice, true)
            )}
          </dd>
        </div>
        {delivery && discount ? (
          <div className='flex flex-wrap items-baseline gap-x-2'>
            <dt>{t('Customer discount')}</dt>
            <dd className='text-foreground text-base font-semibold tabular-nums'>
              <BillingDiscountTotal
                coverage={discount}
                format={(quota) =>
                  `$${formatOrganizationInvoiceUSD(String(quota / Number(delivery.quota_per_usd)))}`
                }
              />
            </dd>
          </div>
        ) : null}
        {differentPeriod && (
          <div className='flex flex-wrap items-baseline gap-x-2'>
            <dt>{t('Billing period')}</dt>
            <dd className='text-foreground tabular-nums'>
              {start} – {end}
            </dd>
          </div>
        )}
        {asOf ? (
          <div className='flex flex-wrap items-baseline gap-x-2 text-xs'>
            <dt>{t('Data as of')}</dt>
            <dd className='tabular-nums'>
              {formatTimestampInBeijingTime(asOf)} ({t('Beijing Time')})
            </dd>
          </div>
        ) : null}
      </dl>
      <OrganizationInvoiceReconciliation invoice={invoice} />
    </div>
  )
}
