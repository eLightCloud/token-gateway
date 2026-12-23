import { useQuery } from '@tanstack/react-query'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { EmptyState } from '@/components/empty-state'
import { ErrorState } from '@/components/error-state'
import { LoadingState } from '@/components/loading-state'
import { Button } from '@/components/ui/button'
import { getChannelBill } from '@/features/reconciliation/channel-bill-api'
import { BillMonthPicker } from '@/features/reconciliation/components/bill-month-picker'
import { ChannelBillPagination } from '@/features/reconciliation/components/channel-bill-tables'
import {
  formatTimestampInBeijingTime,
  getBeijingMonthUnixRange,
} from '@/lib/beijing-time'

import { ChannelTestLogTable } from './channel-test-log-table'

type SnapshotPage = { page: number; version?: string; as_of?: number }

export function ChannelTestHistory(props: { channelId: number }) {
  const { t } = useTranslation()
  const [month, setMonth] = useState(() => {
    const range = getBeijingMonthUnixRange()
    return { from: range.startTimestamp, until: range.endTimestamp + 1 }
  })
  const [page, setPage] = useState<SnapshotPage>({ page: 1 })
  const scope = { ...month, channel_id: props.channelId }
  const read = { ...page, source: 'tests', view: 'entries' } as const
  const query = useQuery({
    queryKey: ['channel-bill', scope, read],
    queryFn: ({ signal }) => getChannelBill(scope, read, signal),
    refetchInterval: (query) => (query.state.data?.pending ? 5000 : false),
    retry: false,
    gcTime: 0,
    meta: { errorToast: false },
  })
  const bill = query.isError ? undefined : query.data

  function refresh() {
    if (page.page > 1 || page.version || page.as_of) setPage({ page: 1 })
    else void query.refetch()
  }

  return (
    <div className='flex min-w-0 flex-col gap-3'>
      <div className='flex flex-wrap items-center gap-2'>
        <BillMonthPicker
          from={month.from}
          until={month.until}
          onChange={(from, until) => {
            setMonth({ from, until })
            setPage({ page: 1 })
          }}
        />
        {bill && bill.as_of > 0 && (
          <span className='text-muted-foreground text-xs tabular-nums'>
            {t('Data as of')} {formatTimestampInBeijingTime(bill.as_of)}
          </span>
        )}
        <Button
          variant='outline'
          size='sm'
          onClick={refresh}
          disabled={query.isFetching}
        >
          {t('Refresh')}
        </Button>
      </div>
      {query.isPending && <LoadingState className='min-h-24' size='sm' />}
      {query.isError && (
        <div role='alert'>
          <ErrorState
            className='min-h-0'
            title={t('Could not load usage log')}
            onRetry={refresh}
          />
        </div>
      )}
      {bill?.pending && (
        <p role='status' className='text-muted-foreground text-sm'>
          {t('Test history is updating. Recent tests may not appear yet.')}
        </p>
      )}
      {bill?.limited && (
        <p role='status' className='text-muted-foreground text-sm'>
          {t('Records may be incomplete')}
        </p>
      )}
      {bill && !bill.pending && !bill.entries.length && (
        <EmptyState
          className='min-h-0'
          title={
            bill.limited
              ? t('No records')
              : t('No channel tests in this period')
          }
        />
      )}
      {bill && bill.entries.length > 0 && (
        <>
          <ChannelTestLogTable entries={bill.entries} showProvider />
          <ChannelBillPagination
            page={page.page}
            more={bill.more}
            busy={query.isFetching}
            onPage={(page) =>
              setPage({
                page,
                version: bill.version || undefined,
                // Pending snapshots still have a published cutoff, even before
                // the server can pin the full month to a version.
                as_of: bill.as_of > 0 ? bill.as_of : undefined,
              })
            }
          />
        </>
      )}
    </div>
  )
}
