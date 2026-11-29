import { useQuery } from '@tanstack/react-query'
import { useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { ErrorState } from '@/components/error-state'
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetHeader,
  SheetTitle,
} from '@/components/ui/sheet'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { BillingExportButton } from '@/features/billing-export/report-export-button'
import { organizationReportRange } from '@/features/organizations/billing-export-reports'

import { billKeys, getBillEntries, getBillGroups } from '../api'
import { reconciliationExportReport } from '../export-report'
import { billDetailBreakdownDimension, filtersForBillGroup } from '../grouping'
import type { BillDimension, BillFilters, BillGroupRow } from '../types'
import { BillDetailBreakdown } from './bill-detail-breakdown'
import { BillEntriesTable } from './bill-entries'

export function BillDetailsDrawer(props: {
  filters: BillFilters
  dimension: BillDimension
  selected?: BillGroupRow
  onOpenChange: (open: boolean) => void
}) {
  const { t } = useTranslation()
  const [page, setPage] = useState(1)
  const [breakdownPage, setBreakdownPage] = useState(1)

  useEffect(() => {
    setPage(1)
    setBreakdownPage(1)
  }, [props.selected?.key, props.dimension])

  const selectedFilters = props.selected
    ? filtersForBillGroup(props.filters, props.selected)
    : props.filters
  const detailFilters: BillFilters = { ...selectedFilters, page }
  const breakdownDimension = billDetailBreakdownDimension(props.dimension)
  const breakdownFilters: BillFilters = {
    ...selectedFilters,
    dimension: breakdownDimension ?? props.dimension,
    page: breakdownPage,
    pageSize: 10,
  }
  const detailsQuery = useQuery({
    queryKey: billKeys.entries(detailFilters),
    queryFn: () => getBillEntries(detailFilters),
    enabled: Boolean(props.selected),
  })
  const breakdownQuery = useQuery({
    queryKey: billKeys.groups(breakdownFilters),
    queryFn: () => getBillGroups(breakdownFilters),
    enabled: Boolean(props.selected && breakdownDimension),
  })

  let selectedLabel = props.selected?.label || ''
  if (props.dimension === 'user_model') {
    selectedLabel += ` / ${props.selected?.model_name || '-'}`
  } else if (props.dimension === 'user_channel') {
    selectedLabel += ` / ${props.selected?.channel_name || '-'}`
  } else if (props.dimension === 'channel_model') {
    selectedLabel += ` / ${props.selected?.model_name || '-'}`
  } else if (props.dimension === 'upstream_channel') {
    selectedLabel = `${props.selected?.api_address || t('Unknown API address')} / ${props.selected?.channel_name || '-'}`
  } else if (props.dimension === 'upstream_channel_model') {
    selectedLabel = `${props.selected?.api_address || t('Unknown API address')} / ${props.selected?.channel_name || '-'} / ${props.selected?.model_name || '-'}`
  }

  const entries = detailsQuery.isError ? (
    <ErrorState
      title={t('Unable to load customer bill')}
      onRetry={() => void detailsQuery.refetch()}
    />
  ) : (
    <BillEntriesTable
      page={detailsQuery.data}
      customer={props.filters.perspective === 'customer'}
      isLoading={detailsQuery.isLoading}
      onPageChange={setPage}
    />
  )

  return (
    <Sheet open={Boolean(props.selected)} onOpenChange={props.onOpenChange}>
      <SheetContent className='w-full gap-0 sm:w-[96vw] sm:max-w-4xl'>
        <SheetHeader className='border-border gap-1 border-b px-3 py-3 pr-12 sm:px-5 sm:pr-12'>
          <div className='flex flex-wrap items-center justify-between gap-x-3 gap-y-1'>
            <SheetTitle className='min-w-0 wrap-anywhere'>
              {t('Bill details')}: {selectedLabel}
            </SheetTitle>
            <BillingExportButton
              report={
                props.selected
                  ? reconciliationExportReport(
                      t,
                      selectedFilters,
                      () => {
                        void detailsQuery.refetch()
                      },
                      undefined,
                      selectedLabel
                    )
                  : undefined
              }
              disabled={detailsQuery.isFetching || detailsQuery.isError}
            />
          </div>
          <SheetDescription className='text-xs tabular-nums'>
            {t('Billing period (Beijing time)')}{' '}
            {organizationReportRange(
              selectedFilters.startTimestamp,
              selectedFilters.endTimestamp
            )}
          </SheetDescription>
        </SheetHeader>
        <div className='min-h-0 flex-1 overflow-auto'>
          {breakdownDimension ? (
            <Tabs
              key={props.selected?.key}
              defaultValue='records'
              className='gap-0'
            >
              <TabsList className='mx-3 mt-3 mb-1 h-auto max-w-[calc(100%-1.5rem)] flex-wrap justify-start sm:mx-5'>
                <TabsTrigger value='records'>{t('Bill records')}</TabsTrigger>
                <TabsTrigger value='breakdown'>
                  {breakdownDimension === 'user_channel'
                    ? t('By channel')
                    : t('By model')}
                </TabsTrigger>
              </TabsList>
              <TabsContent value='records'>{entries}</TabsContent>
              <TabsContent value='breakdown'>
                {breakdownQuery.isError ? (
                  <ErrorState
                    title={t('Unable to load customer bill')}
                    onRetry={() => void breakdownQuery.refetch()}
                  />
                ) : (
                  <BillDetailBreakdown
                    dimension={breakdownDimension}
                    page={breakdownQuery.data}
                    isLoading={breakdownQuery.isLoading}
                    onPageChange={setBreakdownPage}
                  />
                )}
              </TabsContent>
            </Tabs>
          ) : (
            entries
          )}
        </div>
      </SheetContent>
    </Sheet>
  )
}
