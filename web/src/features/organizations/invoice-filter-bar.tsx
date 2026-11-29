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
import { useId, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'

import { BillingFilterPanel } from '@/components/billing/billing-filter-panel'
import { BillingPeriodControls } from '@/components/billing/billing-period-controls'
import type { BillingDateRange } from '@/components/billing/use-billing-date-range'

import { FilterDraftNotice } from './filter-draft-notice'
import { OrganizationPeriodToolbar } from './organization-billing-period-bar'

type InvoiceDateRange = { startDate: string; endDate: string }

export function OrganizationInvoiceFilterBar(props: {
  dateRange: BillingDateRange
  currentRange: InvoiceDateRange & { currentMonthPending: boolean }
  appliedRange: InvoiceDateRange
  hasChanges: boolean
  children: ReactNode
  alwaysVisible?: boolean
}) {
  const { t } = useTranslation()
  const labelId = useId()
  const previousMonthShown =
    props.currentRange.currentMonthPending &&
    props.appliedRange.startDate === props.currentRange.startDate &&
    props.appliedRange.endDate === props.currentRange.endDate

  const appliedRange = `${props.appliedRange.startDate} – ${props.appliedRange.endDate}`
  const status = (
    <>
      <FilterDraftNotice visible={props.hasChanges} />
      {previousMonthShown && (
        <p className='text-muted-foreground mt-1 text-xs'>
          {t(
            'The current month has no completed day yet; the previous month invoice is shown.'
          )}
        </p>
      )}
    </>
  )
  const periodControls = (
    <div role='group' aria-labelledby={labelId} className='grid min-w-0 gap-2'>
      <span
        id={labelId}
        className={
          props.alwaysVisible
            ? 'sr-only'
            : 'text-muted-foreground w-full text-sm max-sm:text-xs sm:w-auto'
        }
      >
        {t('Billing period (Beijing time)')}
      </span>
      <BillingPeriodControls
        compact
        range={props.dateRange}
        currentMonth={props.currentRange}
      />
    </div>
  )

  if (props.alwaysVisible) {
    return (
      <OrganizationPeriodToolbar
        periodControls={periodControls}
        actions={props.children}
        status={status}
      >
        <p className='text-muted-foreground mt-1 text-xs tabular-nums'>
          <span className='sr-only'>{t('Billing period (Beijing time)')} </span>
          {appliedRange}
        </p>
      </OrganizationPeriodToolbar>
    )
  }

  return (
    <BillingFilterPanel
      dateRange={appliedRange}
      actions={props.children}
      status={status}
    >
      {periodControls}
    </BillingFilterPanel>
  )
}
