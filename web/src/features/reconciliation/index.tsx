import { InformationCircleIcon } from '@hugeicons/core-free-icons'
import { HugeiconsIcon } from '@hugeicons/react'
import { useQuery } from '@tanstack/react-query'
import { getRouteApi, useNavigate } from '@tanstack/react-router'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { BillingFilterPanel } from '@/components/billing/billing-filter-panel'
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
  getBeijingMonthUnixRange,
  unixTimestampToBeijingDateInput,
} from '@/features/organizations/beijing-time'
import { OrganizationReportPeriodControls } from '@/features/organizations/report-period-controls'
import { getBeijingUsageDefaultRange } from '@/features/organizations/usage-default-range'
import { useUsageDateRange } from '@/features/organizations/use-usage-date-range'
import {
  dateToUnix,
  unixEndOfDate,
} from '@/features/organizations/use-usage-filters'

import { billKeys, getBillGroups, getBillSummary } from './api'
import { BillDetailsDrawer } from './components/bill-details-drawer'
import { BillFilterBar } from './components/bill-filter-bar'
import { BillGroupsTable } from './components/bill-groups'
import { BillSummaryPanel } from './components/bill-summary'
import {
  BILL_DEFAULT_PAGE_SIZE,
  BILL_DIMENSIONS,
  BILL_PERSPECTIVES,
} from './constants'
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
  if (perspective === 'api_address') return 'upstream_channel'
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
  const { t } = useTranslation()
  const navigate = useNavigate()
  const search = route.useSearch()
  const currentMonth = getBeijingUsageDefaultRange()
  const monthBounds = getBeijingMonthUnixRange()
  const perspective = (search.perspective ?? 'customer') as BillPerspective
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
      unixEndOfDate(currentMonth.endDate) ??
      monthBounds.endTimestamp + 1,
    perspective,
    dimension,
    billType: (search.billType ?? 'all') as BillType,
    organizationId: search.organizationId,
    modelName: search.modelName,
    channelId: search.channelId,
    apiAddress: undefined,
    requestId: search.requestId,
    page: search.page ?? 1,
    pageSize: BILL_DEFAULT_PAGE_SIZE,
  }
  const [showConfirmed, setShowConfirmed] = useState(false)
  const [requestDirty, setRequestDirty] = useState(false)
  const period = useUsageDateRange({
    initialRange: {
      startDate: unixTimestampToBeijingDateInput(filters.startTimestamp),
      endDate: unixTimestampToBeijingDateInput(filters.endTimestamp - 1),
    },
    required: true,
  })
  const start = dateToUnix(period.startDate)
  const end = unixEndOfDate(period.endDate)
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

  let perspectiveNote = t(
    'API addresses use current channel configuration, not historical snapshots.'
  )
  if (perspective === 'customer') {
    perspectiveNote = t('Refunds reduce the customer net bill.')
  } else if (perspective === 'upstream') {
    perspectiveNote = t(
      'Channel usage is recorded consumption, not provider cost.'
    )
  }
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
      <SectionPageLayout.Title>{t('Customer bill')}</SectionPageLayout.Title>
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
                <div className='border-border flex max-w-full flex-wrap rounded-lg border p-0.5'>
                  {BILL_PERSPECTIVES.map((item) => (
                    <Button
                      key={item.value}
                      type='button'
                      size='sm'
                      variant={
                        perspective === item.value ? 'secondary' : 'ghost'
                      }
                      aria-pressed={perspective === item.value}
                      onClick={() => changePerspective(item.value)}
                    >
                      {t(item.labelKey)}
                    </Button>
                  ))}
                </div>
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
              <OrganizationReportPeriodControls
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
