import { useQuery } from '@tanstack/react-query'
import { Link, getRouteApi } from '@tanstack/react-router'
import {
  functionalUpdate,
  type ColumnDef,
  type ColumnFiltersState,
  type PaginationState,
} from '@tanstack/react-table'
import { useCallback, useMemo, type Dispatch, type SetStateAction } from 'react'
import { useTranslation } from 'react-i18next'

import { DataTablePage, useDataTable } from '@/components/data-table'
import { SectionPageLayout } from '@/components/layout'
import { Button, buttonVariants } from '@/components/ui/button'
import { useMediaQuery } from '@/hooks/use-media-query'
import { toIntlLocale } from '@/i18n/languages'

import {
  customerBillReconciliationPollInterval,
  getCustomerBillDirectory,
  type CustomerBillCustomer,
} from '../customer-bill-api'
import { formatCustomerBillUSD } from '../customer-bill-money'
import { BillMonthPicker } from './bill-month-picker'
import { BillPerspectiveNav } from './bill-perspective-nav'
import { MonthlyBillExportButton } from './monthly-bill-export-button'
import { PlatformBillOverview } from './platform-bill-overview'

const route = getRouteApi('/_authenticated/reconciliation/')
const emptyCustomers: CustomerBillCustomer[] = []
const noColumnFilters: ColumnFiltersState = []

export type CustomerBillDirectoryState = {
  keyword: string
  pagination: PaginationState
}

export function CustomerBillDirectory(props: {
  state: CustomerBillDirectoryState
  setState: Dispatch<SetStateAction<CustomerBillDirectoryState>>
  start: number
  end: number
}) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const navigate = route.useNavigate()
  const compactPagination = useMediaQuery('(max-width: 640px)')
  const { start, end, setState } = props
  const { keyword, pagination } = props.state
  const searchKeyword = keyword.trim()
  const position = {
    page: pagination.pageIndex + 1,
    pageSize: pagination.pageSize,
  }
  const customers = useQuery({
    queryKey: [
      'platform-customer-bill-directory-page',
      searchKeyword,
      position,
    ],
    queryFn: ({ signal }) =>
      getCustomerBillDirectory(searchKeyword, position, signal),
    placeholderData: (previous, previousQuery) =>
      previousQuery?.queryKey[1] === searchKeyword ? previous : undefined,
  })
  const period = { from: start, until: end }
  const amounts = useQuery({
    queryKey: [
      'platform-customer-bill-directory-amounts',
      searchKeyword,
      position,
      period,
    ],
    queryFn: ({ signal }) =>
      getCustomerBillDirectory(searchKeyword, position, signal, period),
    refetchInterval: ({ state }) =>
      state.data?.items.some((item) => item.amounts?.reconciliation_pending)
        ? customerBillReconciliationPollInterval
        : false,
  })
  const amountsByCustomer = useMemo(
    () => new Map(amounts.data?.items.map((item) => [item.id, item.amounts])),
    [amounts.data]
  )
  const hasCurrentTotal =
    Boolean(customers.data) && !customers.isPlaceholderData
  const ensurePageInRange = useCallback(
    (pageCount: number) => {
      const lastPageIndex = Math.max(0, pageCount - 1)
      if (hasCurrentTotal && pagination.pageIndex > lastPageIndex) {
        setState((previous) => ({
          ...previous,
          pagination: { ...previous.pagination, pageIndex: lastPageIndex },
        }))
      }
    },
    [hasCurrentTotal, pagination.pageIndex, setState]
  )
  const columns = useMemo<ColumnDef<CustomerBillCustomer, unknown>[]>(() => {
    const subjectLabels = {
      direct: t('Direct customer'),
      agent: t('Agent account'),
      agent_customer: t('Agent customer'),
    }
    return [
      {
        accessorKey: 'display_name',
        header: t('Customer'),
        meta: { mobileTitle: true },
        cell: ({ row }) => {
          const { id, kind, display_name, username } = row.original
          return (
            <div className='break-words whitespace-normal'>
              <Link
                className='text-primary rounded-sm font-medium hover:underline focus-visible:ring-2 focus-visible:outline-none'
                to='/reconciliation'
                search={{
                  start,
                  end,
                  customerId: kind === 'agent' ? undefined : id,
                  agentId: kind === 'agent' ? id : undefined,
                }}
              >
                {display_name || username}
              </Link>
              {display_name && username !== display_name && (
                <div className='text-muted-foreground text-xs'>{username}</div>
              )}
            </div>
          )
        },
      },
      {
        accessorKey: 'id',
        header: t('ID'),
        cell: ({ row }) => (
          <span className='tabular-nums'>#{row.original.id}</span>
        ),
      },
      {
        accessorKey: 'kind',
        header: t('Account type'),
        cell: ({ row }) => subjectLabels[row.original.kind],
      },
      {
        id: 'status',
        header: t('Status'),
        meta: { mobileBadge: true },
        cell: ({ row }) => {
          if (row.original.deleted) return t('Deleted')
          if (row.original.disabled) return t('Disabled')
          return t('Enabled')
        },
      },
      {
        id: 'opening',
        header: t('Opening balance'),
        cell: ({ row }) =>
          formatCustomerBillUSD(
            amountsByCustomer.get(row.original.id)?.opening,
            locale
          ),
      },
      {
        id: 'consumption',
        header: t('Consumption'),
        cell: ({ row }) =>
          formatCustomerBillUSD(
            amountsByCustomer.get(row.original.id)?.consumption,
            locale
          ),
      },
      {
        id: 'closing',
        header: t('Closing balance'),
        cell: ({ row }) =>
          formatCustomerBillUSD(
            amountsByCustomer.get(row.original.id)?.closing,
            locale
          ),
      },
      {
        id: 'actions',
        header: t('Actions'),
        cell: ({ row }) => {
          const { id, kind, display_name, username } = row.original
          return (
            <Link
              className={buttonVariants({ size: 'sm', variant: 'outline' })}
              aria-label={`${t('View bill')} · ${display_name || username} · #${id}`}
              to='/reconciliation'
              search={{
                start,
                end,
                customerId: kind === 'agent' ? undefined : id,
                agentId: kind === 'agent' ? id : undefined,
              }}
            >
              {t('View bill')}
            </Link>
          )
        },
      },
    ]
  }, [amountsByCustomer, end, locale, start, t])

  const { table } = useDataTable({
    data: customers.data?.items ?? emptyCustomers,
    columns,
    columnFilters: noColumnFilters,
    getRowId: (customer) => String(customer.id),
    manualFiltering: true,
    manualPagination: true,
    totalCount: customers.data?.total ?? 0,
    ensurePageInRange,
    pagination,
    onPaginationChange: (updater) =>
      setState((previous) => ({
        ...previous,
        pagination: functionalUpdate(updater, previous.pagination),
      })),
    globalFilter: keyword,
    onGlobalFilterChange: (updater) =>
      setState((previous) => ({
        keyword: functionalUpdate(updater, previous.keyword),
        pagination: { ...previous.pagination, pageIndex: 0 },
      })),
  })

  return (
    <SectionPageLayout fixedContent>
      <SectionPageLayout.Title>
        {t('Customer reconciliation')}
      </SectionPageLayout.Title>
      <SectionPageLayout.Actions>
        <MonthlyBillExportButton kind='customer' from={start} />
      </SectionPageLayout.Actions>
      <SectionPageLayout.Content>
        <div className='flex h-full min-h-0 flex-col items-start gap-4'>
          <BillPerspectiveNav
            value='customer'
            onChange={(perspective) => {
              if (perspective === 'customer') return
              void navigate({ search: { start, end, perspective } })
            }}
          />
          <PlatformBillOverview customerPeriod={period} />
          <DataTablePage
            panelTitle={t('Reconciliation details')}
            table={table}
            columns={columns}
            className='w-full flex-1'
            isLoading={customers.isPending || customers.isPlaceholderData}
            isFetching={customers.isFetching}
            emptyTitle={
              customers.isError ? t('Failed to load') : t('No customers found')
            }
            compactPagination={compactPagination}
            hideMobile
            getColumnClassName={(id) =>
              id === 'opening' || id === 'consumption' || id === 'closing'
                ? 'text-right'
                : undefined
            }
            showPagination={Boolean(customers.data?.total)}
            toolbarProps={{
              searchPlaceholder: t('Search by customer name or ID'),
              additionalSearch: (
                <BillMonthPicker
                  from={start}
                  until={Math.min(end, Math.floor(Date.now() / 1000) + 1)}
                  onChange={(start, end) =>
                    void navigate({ search: { start, end } })
                  }
                />
              ),
              searchDebounceMs: 200,
              hideViewOptions: true,
              preActions:
                customers.isError || amounts.isError ? (
                  <Button
                    variant='outline'
                    onClick={() => {
                      if (customers.isError) void customers.refetch()
                      if (amounts.isError) void amounts.refetch()
                    }}
                  >
                    {t('Retry')}
                  </Button>
                ) : undefined,
            }}
          />
        </div>
      </SectionPageLayout.Content>
    </SectionPageLayout>
  )
}
