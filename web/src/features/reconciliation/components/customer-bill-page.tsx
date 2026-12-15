import { keepPreviousData, useQuery } from '@tanstack/react-query'
import { Link, getRouteApi } from '@tanstack/react-router'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { SectionPageLayout } from '@/components/layout'
import { Button, buttonVariants } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { BillingStatement } from '@/features/billing-statements/billing-statement'
import { toIntlLocale } from '@/i18n/languages'
import {
  formatBeijingDateRange,
  formatTimestampInBeijingTime,
  getBeijingMonthUnixRange,
  unixTimestampToBeijingDateInput,
} from '@/lib/beijing-time'

import {
  customerBillReconciliationPollInterval,
  getCustomerBill,
  getCustomerBillDirectory,
  getCustomerBillHistory,
  type CustomerBillPages,
} from '../customer-bill-api'
import { formatCustomerBillUSD } from '../customer-bill-money'
import { BillMonthPicker } from './bill-month-picker'
import { BillPerspectiveNav } from './bill-perspective-nav'
import {
  CustomerBillDirectory,
  type CustomerBillDirectoryState,
} from './customer-bill-directory'
import { CustomerBillExportButton } from './customer-bill-export-button'
import { CustomerBillHistory } from './customer-bill-history'
import { CustomerBillOverview } from './customer-bill-overview'
import { CustomerBillPicker } from './customer-bill-picker'
import { CustomerBillReconciliationNotice } from './customer-bill-reconciliation-notice'
import { CustomerBillTransactions } from './customer-bill-transactions'
import { MonthlyBillExportButton } from './monthly-bill-export-button'

const route = getRouteApi('/_authenticated/reconciliation/')

export function CustomerBillPage() {
  const search = route.useSearch()
  const [directory, setDirectory] = useState<CustomerBillDirectoryState>({
    keyword: '',
    pagination: { pageIndex: 0, pageSize: 20 },
  })
  const month = getBeijingMonthUnixRange()
  const from = search.start ?? month.startTimestamp
  const until = search.end ?? month.endTimestamp + 1
  if (!search.customerId && !search.agentId) {
    return (
      <CustomerBillDirectory
        state={directory}
        setState={setDirectory}
        start={from}
        end={until}
      />
    )
  }
  return (
    <CustomerBillContent
      key={`${search.customerId}:${search.agentId}:${from}:${until}`}
      customerId={search.customerId}
      agentId={search.agentId}
      from={from}
      until={until}
    />
  )
}

function CustomerBillContent(props: {
  customerId?: number
  agentId?: number
  from: number
  until: number
}) {
  const { t, i18n } = useTranslation()
  const { customerTab, historyPage = 1 } = route.useSearch()
  const navigate = route.useNavigate()
  const showHistory = !props.agentId && customerTab === 'history'
  const tab = showHistory ? 'history' : 'transactions'
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const money = (value?: string) => formatCustomerBillUSD(value, locale)
  const [pages, setPages] = useState<CustomerBillPages>({
    transaction_page: 1,
    transaction_kind:
      customerTab === 'expenses' || customerTab === 'wallet'
        ? customerTab
        : 'all',
  })
  const scope = {
    customer_id: props.customerId ?? 0,
    from: props.from,
    until: props.until,
  }
  const location = {
    customerId: props.customerId,
    agentId: props.agentId,
    start: props.from,
    end: props.until,
  }
  const query = useQuery({
    queryKey: ['platform-customer-bill', scope, pages],
    queryFn: ({ signal }) => getCustomerBill(scope, pages, signal),
    enabled: Boolean(props.customerId) && !props.agentId && !showHistory,
    placeholderData: keepPreviousData,
    refetchInterval: ({ state }) =>
      state.data?.reconciliation_pending
        ? customerBillReconciliationPollInterval
        : false,
  })
  const historyQuery = useQuery({
    queryKey: ['platform-customer-bill-history', props.customerId, historyPage],
    queryFn: ({ signal }) =>
      getCustomerBillHistory(scope.customer_id, historyPage, signal),
    enabled: Boolean(props.customerId) && showHistory,
    refetchInterval: ({ state }) =>
      state.data?.items.some((month) => month.reconciliation_pending)
        ? customerBillReconciliationPollInterval
        : false,
  })
  const agentQuery = useQuery({
    queryKey: ['platform-customer-bill-agent', props.agentId],
    queryFn: ({ signal }) =>
      getCustomerBillDirectory(`#${props.agentId}`, { id: 0 }, signal),
    enabled: Boolean(props.agentId),
  })
  const agent = agentQuery.data?.items[0]
  const activeQuery = showHistory ? historyQuery : query
  const bill = query.data
  const periodEnd =
    bill?.until ?? Math.min(props.until, Math.floor(Date.now() / 1000) + 1)
  const period = formatBeijingDateRange(props.from, periodEnd)
  const cutoff = bill ? formatTimestampInBeijingTime(bill.until - 1) : ''
  const refresh = () => {
    if (pages.as_of) {
      setPages({
        ...pages,
        transaction_page: 1,
        as_of: undefined,
      })
    } else {
      void query.refetch()
    }
  }

  return (
    <SectionPageLayout stackActionsOnMobile>
      <SectionPageLayout.Title>{t('Customer bill')}</SectionPageLayout.Title>
      {!showHistory && !props.agentId && (
        <SectionPageLayout.Actions>
          <MonthlyBillExportButton kind='customer' from={props.from} />
          <CustomerBillExportButton
            bill={bill}
            allowIssue={!query.isFetching && !query.isError}
            period={period}
            cutoff={cutoff}
            refresh={refresh}
          />
        </SectionPageLayout.Actions>
      )}
      <SectionPageLayout.Content>
        <div className='space-y-4'>
          <BillPerspectiveNav
            value='customer'
            onChange={(perspective) => {
              if (perspective === 'customer') return
              void navigate({ search: { ...location, perspective } })
            }}
          />
          <div className='flex flex-wrap items-center gap-x-4 gap-y-2'>
            <Link
              className={buttonVariants({ size: 'sm', variant: 'outline' })}
              to='/reconciliation'
              search={{ start: props.from, end: props.until }}
            >
              {t('Back')}
            </Link>
            <CustomerBillPicker
              id={props.agentId ?? props.customerId}
              name={
                agent?.display_name ||
                agent?.username ||
                bill?.name ||
                historyQuery.data?.name
              }
              onSelect={(id, kind) =>
                void navigate({
                  search: {
                    ...location,
                    customerId: kind === 'agent' ? undefined : id,
                    agentId: kind === 'agent' ? id : undefined,
                    customerTab: kind === 'agent' ? undefined : customerTab,
                  },
                })
              }
            />
            {!showHistory && !props.agentId && (
              <BillMonthPicker
                from={props.from}
                until={periodEnd}
                onChange={(start, end) =>
                  void navigate({
                    search: { ...location, start, end, customerTab },
                  })
                }
              />
            )}
          </div>
          {props.agentId && (
            <BillingStatement
              view='procurement'
              platformAgentId={props.agentId}
              initial={{
                start: unixTimestampToBeijingDateInput(props.from),
                end: unixTimestampToBeijingDateInput(periodEnd - 1),
              }}
            />
          )}
          {!props.agentId && (
            <Tabs
              className='gap-3'
              value={tab}
              onValueChange={(value) => {
                if (value !== 'transactions' && value !== 'history') return
                void navigate({
                  search: {
                    ...location,
                    customerTab: value === 'history' ? 'history' : undefined,
                  },
                })
              }}
            >
              <TabsList aria-label={t('Bill details')}>
                <TabsTrigger value='transactions'>
                  {t('Transaction details')}
                </TabsTrigger>
                <TabsTrigger value='history'>{t('Bill history')}</TabsTrigger>
              </TabsList>
              {props.customerId && activeQuery.isPending && (
                <div
                  className='space-y-3'
                  role='status'
                  aria-label={t('Loading...')}
                >
                  <Skeleton className='h-20 w-full' />
                  <Skeleton className='h-36 w-full' />
                </div>
              )}
              {props.customerId && activeQuery.isError && (
                <div
                  role='alert'
                  className='flex items-center gap-3 rounded-lg border p-4'
                >
                  <span>{t('Unable to load customer bill')}</span>
                  <Button
                    size='sm'
                    variant='outline'
                    onClick={() => void activeQuery.refetch()}
                  >
                    {t('Retry')}
                  </Button>
                </div>
              )}
              {bill && !showHistory && !query.isError && (
                <>
                  <CustomerBillReconciliationNotice
                    bill={bill}
                    periodEnd={props.until}
                    money={money}
                  />
                  <CustomerBillOverview
                    bill={bill}
                    periodEnd={props.until}
                    money={money}
                  />
                  <TabsContent value='transactions'>
                    <CustomerBillTransactions
                      bill={bill}
                      pages={pages}
                      money={money}
                      busy={query.isFetching}
                      loading={query.isPlaceholderData}
                      period={period}
                      cutoff={cutoff}
                      refresh={refresh}
                      onChange={setPages}
                    />
                  </TabsContent>
                </>
              )}
              {showHistory && historyQuery.data && !historyQuery.isError && (
                <TabsContent value='history'>
                  <CustomerBillHistory
                    items={historyQuery.data.items}
                    money={money}
                    page={historyPage}
                    more={historyQuery.data.more}
                    busy={historyQuery.isFetching}
                    onPage={(page) =>
                      void navigate({
                        search: {
                          ...location,
                          customerTab: 'history',
                          historyPage: page === 1 ? undefined : page,
                        },
                      })
                    }
                    onOpen={(month) =>
                      void navigate({
                        search: {
                          ...location,
                          start: month.from,
                          end: month.until,
                        },
                      })
                    }
                  />
                </TabsContent>
              )}
            </Tabs>
          )}
        </div>
      </SectionPageLayout.Content>
    </SectionPageLayout>
  )
}
