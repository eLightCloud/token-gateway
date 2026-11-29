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

import { FilterDraftNotice } from './filter-draft-notice'
import { OrganizationReportPeriodControls } from './report-period-controls'
import type { useUsageDateRange } from './use-usage-date-range'

type InvoiceDateRange = { startDate: string; endDate: string }

export function OrganizationInvoiceFilterBar(props: {
  dateRange: ReturnType<typeof useUsageDateRange>
  currentRange: InvoiceDateRange & { currentMonthPending: boolean }
  appliedRange: InvoiceDateRange
  hasChanges: boolean
  children: ReactNode
}) {
  const { t } = useTranslation()
  const labelId = useId()
  const previousMonthShown =
    props.currentRange.currentMonthPending &&
    props.appliedRange.startDate === props.currentRange.startDate &&
    props.appliedRange.endDate === props.currentRange.endDate

  return (
    <BillingFilterPanel
      dateRange={`${props.appliedRange.startDate} – ${props.appliedRange.endDate}`}
      actions={props.children}
      status={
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
      }
    >
      <div
        role='group'
        aria-labelledby={labelId}
        className='grid min-w-0 gap-2'
      >
        <span
          id={labelId}
          className='text-muted-foreground w-full text-sm max-sm:text-xs sm:w-auto'
        >
          {t('Billing period (Beijing time)')}
        </span>
        <OrganizationReportPeriodControls
          compact
          range={props.dateRange}
          currentMonth={props.currentRange}
        />
      </div>
    </BillingFilterPanel>
  )
}
