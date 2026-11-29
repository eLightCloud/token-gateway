import {
  ArrowLeft01Icon,
  ArrowRight01Icon,
  File02Icon,
} from '@hugeicons/core-free-icons'
import { HugeiconsIcon } from '@hugeicons/react'
import { useTranslation } from 'react-i18next'

import { BillingAmountBasis } from '@/components/billing/billing-display-amount'
import { Button } from '@/components/ui/button'
import {
  Empty,
  EmptyDescription,
  EmptyHeader,
  EmptyMedia,
  EmptyTitle,
} from '@/components/ui/empty'
import { Skeleton } from '@/components/ui/skeleton'
import { Table, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { toIntlLocale } from '@/i18n/languages'
import { formatNumber } from '@/lib/format'

import type { BillEntriesPage } from '../types'
import { BillEntryRow } from './bill-entry-row'

function BillEntriesEmpty() {
  const { t } = useTranslation()
  return (
    <Empty className='min-h-36'>
      <EmptyHeader>
        <EmptyMedia variant='icon'>
          <HugeiconsIcon icon={File02Icon} strokeWidth={2} aria-hidden='true' />
        </EmptyMedia>
        <EmptyTitle>{t('No bill records in this period')}</EmptyTitle>
        <EmptyDescription>
          {t('Try another period or adjust the current filters.')}
        </EmptyDescription>
      </EmptyHeader>
    </Empty>
  )
}

export function BillEntriesTable(props: {
  page?: BillEntriesPage
  customer?: boolean
  isLoading: boolean
  onPageChange: (page: number) => void
}) {
  const { t, i18n } = useTranslation()
  if (props.isLoading) {
    return (
      <div className='space-y-2 p-4'>
        <Skeleton className='h-10 w-full' />
        <Skeleton className='h-11 w-full' />
        <Skeleton className='h-11 w-full' />
        <Skeleton className='h-11 w-full' />
      </div>
    )
  }
  if (!props.page?.items.length) return <BillEntriesEmpty />

  const currentPage = props.page
  const pageCount = Math.max(
    1,
    Math.ceil(currentPage.total / currentPage.page_size)
  )

  return (
    <div className='min-h-0'>
      <div className='text-muted-foreground flex flex-wrap items-baseline justify-between gap-x-4 gap-y-1 px-3 py-2.5 text-xs sm:px-5'>
        <p>{props.customer ? <BillingAmountBasis /> : 'USD'}</p>
        <p className='shrink-0 tabular-nums'>
          {t('{{count}} bill records', {
            count: formatNumber(currentPage.total, toIntlLocale(i18n.language)),
          })}
        </p>
      </div>
      <Table
        withContainer={false}
        aria-label={t('Bill records')}
        className='table-fixed border-y'
      >
        <TableHeader className='bg-muted/40'>
          <TableRow>
            <TableHead className='pl-3 sm:pl-5'>{t('Model')}</TableHead>
            <TableHead className='w-[34%] text-right md:w-[24%]'>
              {t('Amount')}
            </TableHead>
            <TableHead className='w-21 pr-0 pl-2 whitespace-normal sm:w-40 sm:pl-6'>
              {t('Time (Beijing time)')}
            </TableHead>
            <TableHead className='w-13 text-right sm:w-32 sm:pr-5'>
              <span className='sr-only'>{t('Details')}</span>
            </TableHead>
          </TableRow>
        </TableHeader>
        {currentPage.items.map((entry) => (
          <BillEntryRow
            key={`${entry.id}:${entry.request_id}`}
            entry={entry}
            customer={props.customer}
          />
        ))}
      </Table>
      {pageCount > 1 && (
        <nav
          aria-label={t('Page')}
          className='flex justify-end gap-2 px-3 py-2 sm:px-5'
        >
          <Button
            type='button'
            variant='outline'
            size='icon-sm'
            disabled={currentPage.page <= 1}
            aria-label={t('Previous page')}
            onClick={() => props.onPageChange(currentPage.page - 1)}
          >
            <HugeiconsIcon icon={ArrowLeft01Icon} strokeWidth={2} />
          </Button>
          <span className='min-w-24 text-center text-sm tabular-nums'>
            {t('Page {{page}} of {{count}}', {
              page: currentPage.page,
              count: pageCount,
            })}
          </span>
          <Button
            type='button'
            variant='outline'
            size='icon-sm'
            disabled={currentPage.page >= pageCount}
            aria-label={t('Next page')}
            onClick={() => props.onPageChange(currentPage.page + 1)}
          >
            <HugeiconsIcon icon={ArrowRight01Icon} strokeWidth={2} />
          </Button>
        </nav>
      )}
    </div>
  )
}
