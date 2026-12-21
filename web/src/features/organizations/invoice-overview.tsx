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

import { formatOrganizationInvoiceUSD } from './invoice-format'
import { organizationInvoiceNeedsExpenseReview } from './invoice-presentation'
import { OrganizationInvoiceReconciliation } from './invoice-reconciliation'
import type {
  OrganizationInvoice,
  OrganizationInvoiceParams,
} from './invoice-types'

export function OrganizationInvoiceOverview(props: {
  showPeriod?: boolean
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
  const sourceAsOf = invoice?.source_as_of
    ? new Intl.DateTimeFormat(undefined, {
        dateStyle: 'medium',
        timeStyle: 'medium',
        timeZone: 'Asia/Shanghai',
      }).format((invoice.evidence_as_of || invoice.source_as_of) * 1000)
    : undefined

  return (
    <div className='space-y-2'>
      <dl
        data-slot={props.showPeriod ? 'statement-summary' : undefined}
        className='text-muted-foreground flex flex-wrap items-baseline gap-x-5 gap-y-1 border-t pt-2 text-sm'
      >
        <div className='flex flex-wrap items-baseline gap-x-2'>
          <dt>
            {t(
              organizationInvoiceNeedsExpenseReview(invoice)
                ? 'Confirmed usage subtotal'
                : 'Consumption total'
            )}
          </dt>
          <dd className='text-foreground text-base font-semibold tabular-nums'>
            {props.isLoading ? (
              <Skeleton className='h-4 w-20' />
            ) : (
              `$${formatOrganizationInvoiceUSD(invoice?.gross_total_amount_usd ?? '0')}`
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
        {(differentPeriod || props.showPeriod) && (
          <div className='flex flex-wrap items-baseline gap-x-2'>
            <dt>{t('Billing period')}</dt>
            <dd className='text-foreground tabular-nums'>
              {start} – {end}
            </dd>
          </div>
        )}
        {props.showPeriod &&
          invoice?.generation_status === 'ready' &&
          !sourceAsOf && (
            <div>
              <dt>{t('Statement status')}</dt>
              <dd>{t('Ready')}</dd>
            </div>
          )}
        {sourceAsOf ? (
          <div className='flex flex-wrap items-baseline gap-x-2 text-xs'>
            <dt>{t('Updated at')}</dt>
            <dd className='tabular-nums'>{sourceAsOf}</dd>
          </div>
        ) : null}
      </dl>
      <OrganizationInvoiceReconciliation invoice={invoice} />
    </div>
  )
}
