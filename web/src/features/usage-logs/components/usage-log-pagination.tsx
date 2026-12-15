import { useIsFetching } from '@tanstack/react-query'
import type { Table } from '@tanstack/react-table'
import { useTranslation } from 'react-i18next'

import { DataTablePagination } from '@/components/data-table'
import { Button } from '@/components/ui/button'
import { toIntlLocale } from '@/i18n/languages'
import { formatNumber } from '@/lib/format'
import { getServerErrorMessage } from '@/lib/server-error-message'

import type { useUsageLogPaging } from '../lib/usage-log-paging'
import { PersonalLogPager } from './personal-log-pager'

export function UsageLogPagination<TData>(props: {
  paging: ReturnType<typeof useUsageLogPaging>
  table: Table<TData>
  compact: boolean
  busy: boolean
  countError: Error | null
  onRefresh: () => void
  onCount: () => void
}) {
  const { t, i18n } = useTranslation()
  const fetchingStats = useIsFetching({ queryKey: ['usage-logs-stats'] })
  const { page, numbered, keepSnapshot } = props.paging
  if (numbered) {
    return (
      <div className='flex flex-wrap items-center justify-end gap-2'>
        <Button
          variant='outline'
          size='sm'
          disabled={props.busy}
          onClick={() => {
            keepSnapshot()
            props.table.setPageIndex(0)
          }}
        >
          {t('Back to quick paging')}
        </Button>
        {props.compact ? (
          <DataTablePagination table={props.table} compact />
        ) : (
          // The desktop pager uses inline-size containment and has no
          // intrinsic flex width. Give it room to grow or wrap to a new line.
          <nav aria-label={t('Page')} className='min-w-0 grow basis-sm'>
            <DataTablePagination table={props.table} wrap />
          </nav>
        )}
      </div>
    )
  }

  const rows = page.query.data?.rows
  const singlePage = rows && !page.canGoNext && !page.canGoBack
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  return (
    <div className='flex flex-wrap items-center justify-end gap-2'>
      {singlePage && (
        <span className='text-muted-foreground text-sm'>
          {t('Total')} {formatNumber(rows.length, locale)}
        </span>
      )}
      {props.countError && (
        <span role='status' className='text-muted-foreground text-sm'>
          {getServerErrorMessage(props.countError, t('Failed to query logs'))}
        </span>
      )}
      {rows && !singlePage && (
        <Button
          variant='outline'
          size='sm'
          disabled={props.busy || fetchingStats > 0}
          onClick={props.onCount}
        >
          {t('Show total and page numbers')}
        </Button>
      )}
      <PersonalLogPager
        pageSize={props.table.getState().pagination.pageSize}
        busy={props.busy}
        canGoBack={page.canGoBack}
        canGoNext={page.canGoNext}
        onRefresh={props.onRefresh}
        onPrevious={page.previous}
        onNext={page.next}
        onPageSizeChange={(size) => {
          keepSnapshot()
          props.table.setPageSize(size)
        }}
      />
    </div>
  )
}
