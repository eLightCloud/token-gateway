import {
  keepPreviousData,
  useQuery,
  useQueryClient,
} from '@tanstack/react-query'
import { Link, getRouteApi } from '@tanstack/react-router'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { SectionPageLayout } from '@/components/layout'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Button, buttonVariants } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Skeleton } from '@/components/ui/skeleton'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { BillingExportButton } from '@/features/billing-export/report-export-button'
import {
  formatBeijingDateRange,
  formatTimestampInBeijingTime,
  getBeijingMonthUnixRange,
} from '@/lib/beijing-time'

import {
  channelBillExportUrl,
  downloadChannelBillDetails,
  getChannelBill,
  getChannelBillCatalog,
  getChannelBillHistory,
} from '../channel-bill-api'
import { BillMonthPicker } from './bill-month-picker'
import { BillPerspectiveNav } from './bill-perspective-nav'
import { ChannelBillDirectory } from './channel-bill-directory'
import { ChannelBillPicker } from './channel-bill-picker'
import {
  ChannelBillEntries,
  ChannelBillGroups,
  ChannelBillHistory,
  ChannelBillPagination,
  ChannelBillTotalsBar,
} from './channel-bill-tables'
import { MonthlyBillExportButton } from './monthly-bill-export-button'

const route = getRouteApi('/_authenticated/reconciliation/')

export function ChannelBillPage() {
  const search = route.useSearch()
  const month = getBeijingMonthUnixRange()
  const from = search.start ?? month.startTimestamp
  const until = search.end ?? month.endTimestamp + 1
  return (
    <ChannelBillContent
      key={`${search.channelId}:${from}:${until}`}
      from={from}
      until={until}
    />
  )
}

function ChannelBillContent(props: { from: number; until: number }) {
  const { t } = useTranslation()
  const search = route.useSearch()
  const navigate = route.useNavigate()
  const queryClient = useQueryClient()
  const directory = search.channelId === undefined
  const detailTab =
    search.channelTab ??
    (search.requestId || search.modelName !== undefined ? 'entries' : 'groups')
  const tab = directory ? 'groups' : detailTab
  const history = tab === 'history'
  const page = history ? (search.historyPage ?? 1) : (search.page ?? 1)
  const scope = {
    from: props.from,
    until: props.until,
    channel_id: search.channelId,
  }
  const location = {
    perspective: 'upstream' as const,
    start: props.from,
    end: props.until,
    channelId: search.channelId,
    channelVersion: search.channelVersion,
    customerId: search.customerId,
  }
  const [asOf, setAsOf] = useState<number>()
  const [draftRequest, setDraftRequest] = useState<string>()
  const read = {
    view: tab === 'entries' ? ('entries' as const) : ('groups' as const),
    page,
    as_of: asOf,
    version: search.channelVersion,
    model_name: tab === 'entries' ? search.modelName : undefined,
    request_id: tab === 'entries' ? search.requestId : undefined,
  }
  const catalog = useQuery({
    queryKey: ['channel-bill-catalog'],
    queryFn: ({ signal }) => getChannelBillCatalog(signal),
    staleTime: 60_000,
  })
  const query = useQuery({
    queryKey: ['channel-bill', scope, read],
    queryFn: ({ signal }) => getChannelBill(scope, read, signal),
    enabled: !history,
    placeholderData: keepPreviousData,
    refetchInterval: (query) => (query.state.data?.pending ? 5_000 : false),
  })
  const historyQuery = useQuery({
    queryKey: ['channel-bill-history', search.channelId, page],
    queryFn: ({ signal }) =>
      getChannelBillHistory(search.channelId, page, signal),
    enabled: history,
  })
  const active = history ? historyQuery : query
  const bill = query.data
  const until =
    bill?.until ?? Math.min(props.until, Math.floor(Date.now() / 1000) + 1)
  const channelName = catalog.data?.find(
    (item) => item.id === search.channelId
  )?.name
  let scopeLabel = t('All channels')
  if (search.channelId === 0) scopeLabel = t('Unassigned channel')
  else if (search.channelId !== undefined) {
    scopeLabel = [channelName, `#${search.channelId}`]
      .filter(Boolean)
      .join(' · ')
  }
  const openPage = (next: number) => {
    if (!history) setAsOf(bill?.as_of)
    void navigate({
      search: {
        ...location,
        channelTab: tab,
        channelVersion: history ? undefined : bill?.version || undefined,
        requestId: search.requestId,
        modelName: search.modelName,
        page: history ? undefined : next,
        historyPage: history ? next : undefined,
      },
    })
  }
  const refresh = () => {
    if (search.channelVersion) {
      setAsOf(undefined)
      void navigate({ search: { ...search, channelVersion: undefined } })
      return
    }
    if (asOf === undefined) {
      void query.refetch()
      return
    }
    void queryClient
      .invalidateQueries({
        queryKey: ['channel-bill', scope],
        refetchType: 'none',
      })
      .then(() => setAsOf(undefined))
  }
  const report = bill?.version
    ? {
        title: t('Export channel bill'),
        file: t('Consumption details'),
        description: t(
          'Includes the selected channels for the entire billing period.'
        ),
        range: formatBeijingDateRange(bill.from, bill.until),
        cutoff: formatTimestampInBeijingTime(bill.as_of),
        filters: `${scopeLabel} · USD`,
        url: channelBillExportUrl(scope, bill, 'details'),
        files: [
          {
            file: t('Consumption details'),
            url: channelBillExportUrl(scope, bill, 'details'),
            run: (signal: AbortSignal) =>
              downloadChannelBillDetails(scope, bill, signal),
          },
          {
            file: t('Usage summary'),
            url: channelBillExportUrl(scope, bill, 'summary'),
          },
          {
            file: t('Grouped summary'),
            url: channelBillExportUrl(scope, bill, 'groups'),
          },
        ],
        refresh,
      }
    : undefined

  return (
    <SectionPageLayout stackActionsOnMobile>
      <SectionPageLayout.Title>{t('Channel bill')}</SectionPageLayout.Title>
      {!history && (
        <SectionPageLayout.Actions>
          <MonthlyBillExportButton kind='channel' from={props.from} />
          <BillingExportButton
            report={report}
            disabled={!report || query.isFetching || query.isError}
          />
        </SectionPageLayout.Actions>
      )}
      <SectionPageLayout.Content>
        <div className='space-y-4'>
          <BillPerspectiveNav
            value='upstream'
            onChange={(perspective) => {
              if (perspective === 'customer') {
                void navigate({
                  search: {
                    start: props.from,
                    end: props.until,
                  },
                })
              }
            }}
          />
          <div className='flex flex-wrap items-center gap-x-4 gap-y-2'>
            {!directory && (
              <Link
                className={buttonVariants({ size: 'sm', variant: 'outline' })}
                to='/reconciliation'
                search={{
                  perspective: 'upstream',
                  start: props.from,
                  end: props.until,
                  customerId: search.customerId,
                }}
              >
                {t('Back')}
              </Link>
            )}
            <ChannelBillPicker
              items={catalog.data ?? []}
              id={search.channelId}
              loading={catalog.isPending}
              failed={catalog.isError}
              onRetry={() => void catalog.refetch()}
              onSelect={(channelId) => {
                setDraftRequest(undefined)
                void navigate({
                  search: {
                    ...location,
                    channelId,
                    channelVersion: undefined,
                    channelTab: tab,
                  },
                })
              }}
            />
            {history ? (
              <span className='text-muted-foreground text-xs'>
                {t('Beijing Time')} · USD
              </span>
            ) : (
              <>
                <BillMonthPicker
                  from={props.from}
                  until={until}
                  onChange={(start, end) => {
                    setDraftRequest(undefined)
                    void navigate({
                      search: {
                        ...location,
                        start,
                        end,
                        channelVersion: undefined,
                        channelTab: tab,
                      },
                    })
                  }}
                />
                {bill && bill.as_of > 0 && !query.isError && (
                  <span className='text-muted-foreground text-xs tabular-nums'>
                    {t('Data as of')} {formatTimestampInBeijingTime(bill.as_of)}
                  </span>
                )}
              </>
            )}
          </div>
          {directory ? (
            <ChannelBillDirectory
              query={query}
              page={page}
              onRetry={refresh}
              onPage={openPage}
              onOpen={(row) =>
                void navigate({
                  search: {
                    ...location,
                    channelId: row.channel_id,
                    channelVersion: undefined,
                    channelTab: 'entries',
                  },
                })
              }
            />
          ) : (
            <Tabs
              value={tab}
              className='gap-3'
              onValueChange={(value) => {
                if (
                  value !== 'groups' &&
                  value !== 'entries' &&
                  value !== 'history'
                ) {
                  return
                }
                setAsOf(bill?.as_of)
                setDraftRequest(undefined)
                void navigate({
                  search: {
                    ...location,
                    channelTab: value,
                    channelVersion:
                      value === 'history'
                        ? undefined
                        : bill?.version || undefined,
                  },
                })
              }}
            >
              <TabsList aria-label={t('Bill details')}>
                <TabsTrigger value='groups'>{t('Channel summary')}</TabsTrigger>
                <TabsTrigger value='entries'>
                  {t('Consumption details')}
                </TabsTrigger>
                <TabsTrigger value='history'>{t('Bill history')}</TabsTrigger>
              </TabsList>
              {active.isPending && (
                <div
                  role='status'
                  aria-label={t('Loading...')}
                  className='space-y-3'
                >
                  <Skeleton className='h-16 w-full' />
                  <Skeleton className='h-36 w-full' />
                </div>
              )}
              {active.isError && (
                <div
                  role='alert'
                  className='flex items-center gap-3 rounded-lg border p-4'
                >
                  <span>{t('Unable to load channel bill')}</span>
                  <Button
                    size='sm'
                    variant='outline'
                    onClick={() =>
                      history ? void historyQuery.refetch() : refresh()
                    }
                  >
                    {t('Retry')}
                  </Button>
                </div>
              )}
              {!history && bill?.pending && (
                <Alert>
                  <AlertDescription>
                    {t('Channel bill is being prepared')}
                  </AlertDescription>
                </Alert>
              )}
              {!history && bill?.as_of !== 0 && bill && !query.isError && (
                <>
                  <ChannelBillTotalsBar
                    totals={bill.totals}
                    limited={bill.limited}
                  />
                  {bill.limited && (
                    <Alert>
                      <AlertDescription>
                        {t('Records may be incomplete')}
                      </AlertDescription>
                    </Alert>
                  )}
                  <TabsContent value='groups' className='rounded-lg border'>
                    {query.isPlaceholderData ? (
                      <Skeleton className='m-3 h-24' />
                    ) : (
                      <ChannelBillGroups
                        rows={bill.groups}
                        byModel
                        onOpen={(row) => {
                          setAsOf(bill.as_of)
                          setDraftRequest(undefined)
                          void navigate({
                            search: {
                              ...location,
                              channelId: row.channel_id,
                              channelVersion: bill.version || undefined,
                              channelTab: 'entries',
                              modelName: row.model,
                            },
                          })
                        }}
                      />
                    )}
                    <ChannelBillPagination
                      page={page}
                      more={bill.more}
                      busy={query.isFetching}
                      onPage={openPage}
                    />
                  </TabsContent>
                  <TabsContent value='entries' className='rounded-lg border'>
                    <div className='flex flex-wrap items-center justify-between gap-2 px-3 py-2'>
                      <div className='text-sm'>
                        {search.modelName !== undefined && (
                          <Button
                            type='button'
                            size='sm'
                            variant='outline'
                            onClick={() =>
                              void navigate({
                                search: {
                                  ...location,
                                  channelTab: 'entries',
                                  requestId: search.requestId,
                                },
                              })
                            }
                          >
                            {t('Clear model filter')} ·{' '}
                            {search.modelName || '—'}
                          </Button>
                        )}
                      </div>
                      <form
                        role='search'
                        className='flex min-w-0 gap-2'
                        onSubmit={(event) => {
                          event.preventDefault()
                          const requestId = (
                            draftRequest ??
                            search.requestId ??
                            ''
                          ).trim()
                          setAsOf(bill.as_of)
                          void navigate({
                            search: {
                              ...location,
                              channelTab: 'entries',
                              channelVersion: bill.version || undefined,
                              modelName: search.modelName,
                              requestId: requestId || undefined,
                            },
                          })
                        }}
                      >
                        <Input
                          type='search'
                          value={draftRequest ?? search.requestId ?? ''}
                          onChange={(event) =>
                            setDraftRequest(event.target.value)
                          }
                          aria-label={t('Search local or upstream Request ID')}
                          placeholder={t('Search local or upstream Request ID')}
                          maxLength={256}
                          className='min-w-0 sm:w-72'
                        />
                        <Button type='submit' size='sm' variant='outline'>
                          {t('Search')}
                        </Button>
                      </form>
                    </div>
                    {query.isPlaceholderData ? (
                      <Skeleton className='m-3 h-24' />
                    ) : (
                      <ChannelBillEntries
                        rows={bill.entries}
                        filtered={
                          Boolean(search.requestId) ||
                          search.modelName !== undefined
                        }
                      />
                    )}
                    <ChannelBillPagination
                      page={page}
                      more={bill.more}
                      busy={query.isFetching}
                      onPage={openPage}
                    />
                  </TabsContent>
                </>
              )}
              {history && historyQuery.data && (
                <TabsContent value='history' className='rounded-lg border'>
                  <ChannelBillHistory
                    rows={historyQuery.data.items}
                    onOpen={(month) => {
                      setAsOf(undefined)
                      setDraftRequest(undefined)
                      void navigate({
                        search: {
                          ...location,
                          start: month.from,
                          end: month.until,
                          channelVersion: undefined,
                          channelTab: 'entries',
                        },
                      })
                    }}
                  />
                  <ChannelBillPagination
                    page={page}
                    more={historyQuery.data.more}
                    busy={historyQuery.isFetching}
                    onPage={openPage}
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
