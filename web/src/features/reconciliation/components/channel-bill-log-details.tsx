import { useQuery } from '@tanstack/react-query'
import { lazy, Suspense, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Dialog } from '@/components/dialog'
import { ErrorState } from '@/components/error-state'
import { LoadingState } from '@/components/loading-state'
import { Button } from '@/components/ui/button'
import { getAllLogs } from '@/features/usage-logs/api'
import { LOG_TYPE_ENUM } from '@/features/usage-logs/constants'
import {
  usageLogSchema,
  type UsageLog,
} from '@/features/usage-logs/data/schema'
import { formatTimestampInBeijingTime } from '@/lib/beijing-time'
import { requireServerSuccess } from '@/lib/server-error-message'

import type { ChannelBillEntry } from '../channel-bill-api'

const DetailsDialog = lazy(() =>
  import('@/features/usage-logs/components/dialogs/details-dialog').then(
    (module) => ({ default: module.DetailsDialog })
  )
)

export function ChannelBillLogDetails(props: { row: ChannelBillEntry }) {
  const { t } = useTranslation()
  const [open, setOpen] = useState(false)

  return (
    <Dialog
      open={open}
      onOpenChange={setOpen}
      trigger={
        <Button variant='outline' size='sm' className='min-h-11 min-w-11'>
          {t('Details')}
        </Button>
      }
      title={t('Consumption details')}
      description={
        <span className='wrap-anywhere'>
          {formatTimestampInBeijingTime(props.row.at)} · {t('Beijing Time')}
          {props.row.model && ` · ${props.row.model}`}
        </span>
      }
      contentClassName='min-w-0 overflow-hidden sm:max-w-3xl'
    >
      {open && <ChannelBillUsageLog row={props.row} />}
    </Dialog>
  )
}

function ChannelBillUsageLog(props: { row: ChannelBillEntry }) {
  const { t } = useTranslation()
  const row = props.row
  const canLookUp = Boolean(row.request_id || row.upstream_request_id)
  const query = useQuery({
    queryKey: ['channel-bill', 'usage-log', row],
    enabled: canLookUp,
    queryFn: async ({ signal }) => {
      // A snapshot row's key identifies the snapshot entry, not the source log.
      const logs: UsageLog[] = []
      for (let page = 1; ; page++) {
        const { data } = requireServerSuccess(
          await getAllLogs(
            {
              p: page,
              type: LOG_TYPE_ENUM.CONSUME,
              start_timestamp: row.at,
              end_timestamp: row.at,
              channel: row.channel_id,
              request_id: row.request_id,
              upstream_request_id: row.upstream_request_id,
            },
            signal
          )
        )
        if (!data?.items?.length) return logs
        for (const candidate of data.items) {
          const item = usageLogSchema.safeParse(candidate)
          if (!item.success) continue
          const log = item.data
          if (
            log.type === LOG_TYPE_ENUM.CONSUME &&
            log.created_at === row.at &&
            log.channel === row.channel_id &&
            log.model_name === row.model &&
            log.request_id === (row.request_id || '') &&
            log.upstream_request_id === (row.upstream_request_id || '') &&
            log.prompt_tokens === row.prompt_tokens &&
            log.completion_tokens === row.completion_tokens
          ) {
            logs.push(log)
          }
        }
        if (page * data.page_size >= data.total) return logs
      }
    },
    retry: false,
    meta: { errorToast: false },
  })

  const loading = (
    <div role='status'>
      <LoadingState inline size='sm' message={t('Loading...')} />
    </div>
  )
  if (canLookUp && query.isPending) return loading
  if (query.isError) {
    return (
      <div role='alert'>
        <ErrorState
          className='min-h-0'
          title={t('Could not load usage log')}
          onRetry={() => void query.refetch()}
        />
      </div>
    )
  }
  if (!query.data?.length) {
    return (
      <p role='status' className='text-muted-foreground text-sm'>
        {t('No matching usage log available')}
      </p>
    )
  }

  return (
    <Suspense fallback={loading}>
      <div className='divide-y'>
        {query.data.map((log) => (
          <section key={log.id} className='py-2'>
            <DetailsDialog
              log={log}
              isAdmin
              isRoot
              open
              embedded
              billingSummary={null}
            />
          </section>
        ))}
      </div>
    </Suspense>
  )
}
