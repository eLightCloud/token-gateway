import { RefreshCw } from 'lucide-react'
import type { ReactNode } from 'react'
import { useTranslation } from 'react-i18next'

import { BillingPeriodControls } from '@/components/billing/billing-period-controls'
import type { BillingDateRange } from '@/components/billing/use-billing-date-range'
import { Button } from '@/components/ui/button'
import {
  BillingExportButton,
  type BillingExportReport,
} from '@/features/billing-export/report-export-button'
import { getBeijingMonthToDateRange } from '@/lib/beijing-time'

import { FilterDraftNotice } from './filter-draft-notice'

type OrganizationUsagePeriodActionsProps = {
  isDateRangeValid: boolean
  onRefresh: () => void
  hasChanges?: boolean
  isRefreshing?: boolean
  recalculateAction?: ReactNode
  exportReport?: BillingExportReport
}

export function OrganizationUsagePeriodActions(
  props: OrganizationUsagePeriodActionsProps
) {
  const { t } = useTranslation()
  const unavailable = !props.isDateRangeValid || props.isRefreshing

  return (
    <>
      <Button
        variant='outline'
        size='sm'
        onClick={props.onRefresh}
        disabled={unavailable}
        aria-busy={props.isRefreshing}
      >
        <RefreshCw aria-hidden='true' />
        {t('Query')}
      </Button>
      {props.recalculateAction}
      <BillingExportButton
        report={props.exportReport}
        disabled={unavailable || props.hasChanges}
      />
    </>
  )
}

export function OrganizationPeriodToolbar(props: {
  periodControls: ReactNode
  actions: ReactNode
  children?: ReactNode
  status?: ReactNode
}) {
  return (
    <div className='min-w-0'>
      <div className='flex flex-wrap items-center gap-x-3 gap-y-2'>
        <div className='min-w-0 flex-[1_1_26rem]'>{props.periodControls}</div>
        <div className='ml-auto flex flex-wrap items-center gap-1.5'>
          {props.actions}
        </div>
      </div>
      {props.children}
      {props.status}
    </div>
  )
}

export function OrganizationBillingPeriodBar(
  props: Omit<OrganizationUsagePeriodActionsProps, 'isDateRangeValid'> & {
    range: BillingDateRange
  }
) {
  return (
    <OrganizationPeriodToolbar
      periodControls={
        <BillingPeriodControls
          range={props.range}
          currentMonth={getBeijingMonthToDateRange()}
        />
      }
      actions={
        <OrganizationUsagePeriodActions
          isDateRangeValid={props.range.isDateRangeValid}
          onRefresh={props.onRefresh}
          hasChanges={props.hasChanges}
          isRefreshing={props.isRefreshing}
          recalculateAction={props.recalculateAction}
          exportReport={props.exportReport}
        />
      }
      status={<FilterDraftNotice visible={Boolean(props.hasChanges)} />}
    />
  )
}
