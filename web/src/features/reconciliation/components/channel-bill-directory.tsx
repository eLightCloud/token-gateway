import type { UseQueryResult } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'

import { Alert, AlertDescription } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'

import type { ChannelBill, ChannelBillGroup } from '../channel-bill-api'
import {
  ChannelBillGroups,
  ChannelBillPagination,
  ChannelBillTotalsBar,
} from './channel-bill-tables'

export function ChannelBillDirectory(props: {
  query: UseQueryResult<ChannelBill>
  page: number
  onOpen: (row: ChannelBillGroup) => void
  onPage: (page: number) => void
  onRetry: () => void
}) {
  const { t } = useTranslation()
  const { query } = props
  const bill = query.data
  return (
    <>
      {bill && bill.as_of !== 0 && !query.isError && (
        <ChannelBillTotalsBar totals={bill.totals} limited={bill.limited} />
      )}
      {query.isError && (
        <div
          role='alert'
          className='flex items-center gap-3 rounded-lg border p-3'
        >
          <span>{t('Unable to load channel bill')}</span>
          <Button size='sm' variant='outline' onClick={props.onRetry}>
            {t('Retry')}
          </Button>
        </div>
      )}
      {bill?.pending && (
        <Alert>
          <AlertDescription>
            {t('Channel bill is being prepared')}
          </AlertDescription>
        </Alert>
      )}
      {bill?.limited && (
        <Alert>
          <AlertDescription>{t('Records may be incomplete')}</AlertDescription>
        </Alert>
      )}
      {(query.isPending || query.isPlaceholderData) && (
        <Skeleton role='status' aria-label={t('Loading...')} className='h-28' />
      )}
      {bill &&
        bill.as_of !== 0 &&
        !query.isError &&
        !query.isPlaceholderData && (
          <div className='min-w-0 rounded-lg border'>
            <ChannelBillGroups
              rows={bill.groups}
              byModel={false}
              onOpen={props.onOpen}
            />
            <ChannelBillPagination
              page={props.page}
              more={bill.more}
              busy={query.isFetching}
              onPage={props.onPage}
            />
          </div>
        )}
    </>
  )
}
