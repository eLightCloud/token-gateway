import { InformationCircleIcon } from '@hugeicons/core-free-icons'
import { HugeiconsIcon } from '@hugeicons/react'
import { useQuery } from '@tanstack/react-query'
import { getRouteApi, useNavigate } from '@tanstack/react-router'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { BillingFilterPanel } from '@/components/billing/billing-filter-panel'
import { BillingPeriodControls } from '@/components/billing/billing-period-controls'
import { useBillingDateRange } from '@/components/billing/use-billing-date-range'
import { SectionPageLayout } from '@/components/layout'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import {
  Empty,
  EmptyDescription,
  EmptyHeader,
  EmptyMedia,
  EmptyTitle,
} from '@/components/ui/empty'
import { BillingExportButton } from '@/features/billing-export/report-export-button'
import { BillingDailyPilot } from '@/features/billing-statements/billing-daily-pilot'
import { BillingStatement } from '@/features/billing-statements/billing-statement'
import {
  beijingDateEndExclusiveToUnix,
  beijingDateStartToUnix,
  getBeijingMonthToDateRange,
  getBeijingMonthUnixRange,
  unixTimestampToBeijingDateInput,
} from '@/lib/beijing-time'

import { billKeys, getBillGroups, getBillSummary } from './api'
import { BillDetailsDrawer } from './components/bill-details-drawer'
import { BillFilterBar } from './components/bill-filter-bar'
import { BillGroupsTable } from './components/bill-groups'
import { BillPerspectiveNav } from './components/bill-perspective-nav'
import { BillSummaryPanel } from './components/bill-summary'
import { ChannelBillPage } from './components/channel-bill-page'
import { CustomerBillPage } from './components/customer-bill-page'
import { BILL_DEFAULT_PAGE_SIZE, BILL_DIMENSIONS } from './constants'
import { reconciliationExportReport } from './export-report'
import type {
  BillDimension,
  BillFilters,
  BillGroupRow,
  BillPerspective,
  BillType,
} from './types'

const route = getRouteApi('/_authenticated/reconciliation/')

function defaultDimension(perspective: BillPerspective): BillDimension {
  if (perspective === 'customer') return 'user'
  return 'channel'
}

function QueryErrorState(props: { onRetry: () => void }) {
  const { t } = useTranslation()
  return (
    <Empty className='min-h-80'>
      <EmptyHeader>
        <EmptyMedia variant='icon'>
          <HugeiconsIcon
            icon={InformationCircleIcon}
            strokeWidth={2}
            aria-hidden='true'
          />
        </EmptyMedia>
        <EmptyTitle>{t('Unable to load customer bill')}</EmptyTitle>
        <EmptyDescription>
          {t(
            'The billing query failed. No relay or billing operation was affected.'
          )}
        </EmptyDescription>
      </EmptyHeader>
      <Button type='button' variant='outline' onClick={props.onRetry}>
        {t('Retry')}
      </Button>
    </Empty>
  )
}

export function Reconciliation() {
  const search = route.useSearch()
  if (search.perspective === 'upstream') return <ChannelBillPage />
  if (
    search.view === 'logs' ||
    (search.perspective && search.perspective !== 'customer')
  ) {
    return <ReconciliationLogs />
  }
  return <CustomerBillPage />
}

function ReconciliationLogs() {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const search = route.useSearch()
  const currentMonth = getBeijingMonthToDateRange()
  const monthBounds = getBeijingMonthUnixRange()
  const perspective =
    search.perspective === 'upstream' ? 'upstream' : 'customer'
  let perspectiveTitle = t('Recorded log details')
  if (perspective === 'upstream') perspectiveTitle = t('Channel bill')
  const allowedDimensions = BILL_DIMENSIONS[perspective].map(
    (item) => item.value
  )
  const requestedDimension = search.dimension as BillDimension | undefined
  const dimension =
    requestedDimension && allowedDimensions.includes(requestedDimension)
      ? requestedDimension
      : defaultDimension(perspective)
  const filters: BillFilters = {
    startTimestamp: search.start ?? monthBounds.startTimestamp,
    endTimestamp:
      search.end ??
      beijingDateEndExclusiveToUnix(currentMonth.endDate) ??
      monthBounds.endTimestamp + 1,
    perspective,
    dimension,
    billType: (search.billType ?? 'all') as BillType,
    organizationId: search.organizationId,
    modelName: search.modelName,
    channelId: search.channelId,
    requestId: search.requestId,
    page: search.page ?? 1,
    pageSize: BILL_DEFAULT_PAGE_SIZE,
  }
  const [showConfirmed, setShowConfirmed] = useState(false)
  const [requestDirty, setRequestDirty] = useState(false)
  const period = useBillingDateRange({
    initialRange: {
      startDate: unixTimestampToBeijingDateInput(filters.startTimestamp),
      endDate: unixTimestampToBeijingDateInput(filters.endTimestamp - 1),
    },
    required: true,
  })
  const start = beijingDateStartToUnix(period.startDate)
  const end = beijingDateEndExclusiveToUnix(period.endDate)
  const datesDirty =
    start !== filters.startTimestamp || end !== filters.endTimestamp
  const validPeriod =
    period.isDateRangeValid &&
    start !== undefined &&
    end !== undefined &&
    end - start <= 92 * 86400
  const [selectedGroup, setSelectedGroup] = useState<BillGroupRow>()

  const summaryQuery = useQuery({
    queryKey: billKeys.summary(filters),
    queryFn: () => getBillSummary(filters),
    enabled: !showConfirmed,
  })
  const groupsQuery = useQuery({
    queryKey: billKeys.groups(filters),
    queryFn: () => getBillGroups(filters),
    enabled: !showConfirmed,
  })

  const updateFilters = (patch: Partial<BillFilters>) => {
    const next = { ...filters, ...patch }
    void navigate({
      to: '/reconciliation',
      search: {
        start: next.startTimestamp,
        end: next.endTimestamp,
        view: next.perspective === 'customer' ? 'logs' : undefined,
        customerId: search.customerId,
        perspective:
          next.perspective === 'customer' ? undefined : next.perspective,
        dimension:
          next.dimension === defaultDimension(next.perspective)
            ? undefined
            : next.dimension,
        billType: next.billType === 'all' ? undefined : next.billType,
        organizationId: next.organizationId,
        modelName: next.modelName,
        channelId: next.channelId,
        requestId: next.requestId,
        page: next.page > 1 ? next.page : undefined,
      },
    })
  }

  const changePerspective = (nextPerspective: BillPerspective) => {
    if (nextPerspective === 'customer') {
      void navigate({
        to: '/reconciliation',
        search: {
          start: filters.startTimestamp,
          end: filters.endTimestamp,
          customerId: search.customerId,
        },
      })
      return
    }
    setSelectedGroup(undefined)
    updateFilters({
      perspective: nextPerspective,
      dimension: defaultDimension(nextPerspective),
      billType: 'all',
      page: 1,
    })
  }

  const retry = () => {
    void Promise.all([summaryQuery.refetch(), groupsQuery.refetch()])
  }

  const perspectiveNote =
    perspective === 'customer'
      ? t('Refunds reduce the customer net bill.')
      : t('Channel usage is recorded consumption, not provider cost.')
  const displayedPeriod = `${unixTimestampToBeijingDateInput(filters.startTimestamp)} – ${unixTimestampToBeijingDateInput(filters.endTimestamp - 1)}`
  const activeFilterCount = [
    filters.billType !== 'all',
    filters.organizationId,
    filters.modelName,
    filters.channelId,
    filters.requestId,
  ].filter(Boolean).length

  if (showConfirmed) {
    return (
      <SectionPageLayout>
        <SectionPageLayout.Title>{t('Customer bill')}</SectionPageLayout.Title>
        <SectionPageLayout.Actions>
          <Button variant='outline' onClick={() => setShowConfirmed(false)}>
            {t('Recorded log details')}
          </Button>
        </SectionPageLayout.Actions>
        <SectionPageLayout.Content>
          <div className='space-y-3'>
            <BillingStatement
              view='platform'
              initial={{
                start: unixTimestampToBeijingDateInput(filters.startTimestamp),
                end: unixTimestampToBeijingDateInput(filters.endTimestamp - 1),
                customer: search.customerId ? String(search.customerId) : '',
                request: filters.requestId ?? '',
                model: filters.modelName ?? '',
              }}
            />
            <BillingDailyPilot />
          </div>
        </SectionPageLayout.Content>
      </SectionPageLayout>
    )
  }

  return (
    <SectionPageLayout fixedContent>
      <SectionPageLayout.Title>{perspectiveTitle}</SectionPageLayout.Title>
      <SectionPageLayout.Actions>
        {perspective === 'customer' ? (
          <Button variant='outline' onClick={() => setShowConfirmed(true)}>
            {t('Confirmed billing statement')}
          </Button>
        ) : null}
        <BillingExportButton
          report={reconciliationExportReport(
            t,
            filters,
            retry,
            summaryQuery.data?.filter_options
          )}
          disabled={
            datesDirty ||
            requestDirty ||
            summaryQuery.isFetching ||
            groupsQuery.isFetching ||
            summaryQuery.isError ||
            groupsQuery.isError
          }
        />
      </SectionPageLayout.Actions>
      <SectionPageLayout.Content>
        <div className='h-full min-h-0 overflow-auto'>
          <div className='pb-2'>
            <BillingFilterPanel
              dateRange={displayedPeriod}
              activeCount={activeFilterCount}
              leading={
                <BillPerspectiveNav
                  value={search.view === 'logs' ? undefined : perspective}
                  onChange={changePerspective}
                />
              }
              actions={
                <Button
                  variant='outline'
                  size='sm'
                  disabled={!validPeriod || !datesDirty}
                  onClick={() => {
                    setSelectedGroup(undefined)
                    updateFilters({
                      startTimestamp: start,
                      endTimestamp: end,
                      page: 1,
                    })
                  }}
                >
                  {t('Query')}
                </Button>
              }
              status={
                datesDirty || requestDirty ? (
                  <p
                    role='status'
                    className='text-muted-foreground mt-1 text-xs'
                  >
                    {datesDirty && !validPeriod
                      ? t('The date range cannot exceed 92 days.')
                      : t('Apply filters before exporting')}
                  </p>
                ) : null
              }
            >
              <BillingPeriodControls
                range={period}
                currentMonth={currentMonth}
                compact
              />
              <div className='mt-2 border-t pt-2'>
                <BillFilterBar
                  filters={filters}
                  options={summaryQuery.data?.filter_options}
                  onChange={updateFilters}
                  onDraftChange={setRequestDirty}
                />
              </div>
            </BillingFilterPanel>
          </div>

          <div className='bg-background min-w-0 overflow-hidden rounded-xl border'>
            {summaryQuery.data && !summaryQuery.data.consume_logging_enabled ? (
              <Alert variant='destructive' className='m-3 w-auto'>
                <AlertDescription>
                  {t(
                    'Consumption logging is disabled. Bills may be incomplete.'
                  )}
                </AlertDescription>
              </Alert>
            ) : null}
            {summaryQuery.isError || groupsQuery.isError ? (
              <QueryErrorState onRetry={retry} />
            ) : (
              <>
                <BillSummaryPanel
                  summary={summaryQuery.data}
                  isLoading={summaryQuery.isLoading}
                  note={perspectiveNote}
                />
                <BillGroupsTable
                  perspective={perspective}
                  dimension={dimension}
                  page={groupsQuery.data}
                  isLoading={groupsQuery.isLoading}
                  onDimensionChange={(nextDimension) => {
                    setSelectedGroup(undefined)
                    updateFilters({ dimension: nextDimension, page: 1 })
                  }}
                  onPageChange={(page) => updateFilters({ page })}
                  onOpenDetails={setSelectedGroup}
                />
              </>
            )}
          </div>
        </div>
        <BillDetailsDrawer
          filters={filters}
          dimension={dimension}
          selected={selectedGroup}
          onOpenChange={(open) => {
            if (!open) setSelectedGroup(undefined)
          }}
        />
      </SectionPageLayout.Content>
    </SectionPageLayout>
  )
}
