import { ArrowLeft01Icon, ArrowRight01Icon } from '@hugeicons/core-free-icons'
import { HugeiconsIcon } from '@hugeicons/react'
import { useTranslation } from 'react-i18next'

import { BillingDiscountTotal } from '@/components/billing/billing-discount'
import { Button } from '@/components/ui/button'
import { Empty, EmptyHeader, EmptyTitle } from '@/components/ui/empty'
import { Skeleton } from '@/components/ui/skeleton'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import { toIntlLocale } from '@/i18n/languages'
import { formatBillQuota } from '@/lib/billing-amount'

import { formatPlatformBillUSD } from '../customer-bill-money'
import type { BillDimension, BillGroupRow, BillGroupsPage } from '../types'

const numberFormatter = new Intl.NumberFormat()

function breakdownLabel(row: BillGroupRow, dimension: BillDimension): string {
  if (dimension === 'user_channel') {
    return row.channel_name || (row.channel_id ? `#${row.channel_id}` : '-')
  }
  return row.model_name || '-'
}

export function BillDetailBreakdown(props: {
  dimension: BillDimension
  customer?: boolean
  page?: BillGroupsPage
  isLoading: boolean
  onPageChange: (page: number) => void
}) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const money = (quota: number) =>
    props.customer
      ? formatBillQuota(quota, locale)
      : formatPlatformBillUSD(quota, locale)
  if (props.isLoading) {
    return <Skeleton className='m-4 h-40 w-auto' />
  }
  if (!props.page?.items.length) {
    return (
      <Empty className='py-8'>
        <EmptyHeader>
          <EmptyTitle>{t('No bill records in this period')}</EmptyTitle>
        </EmptyHeader>
      </Empty>
    )
  }

  const currentPage = props.page
  const pageCount = Math.max(
    1,
    Math.ceil(currentPage.total / currentPage.page_size)
  )
  const customer =
    props.dimension === 'user_model' || props.dimension === 'user_channel'
  const heading = props.dimension === 'user_channel' ? t('Channel') : t('Model')

  return (
    <section className='border-border border-b'>
      <Table className='border-t'>
        <TableHeader className='bg-muted/40'>
          <TableRow>
            <TableHead className='pl-3 sm:pl-5'>{heading}</TableHead>
            <TableHead className='text-right whitespace-normal'>
              {customer
                ? t('Recorded net expense')
                : t('Platform recorded consumption')}
            </TableHead>
            {customer ? (
              <TableHead className='text-right'>
                {t('Customer discount')}
              </TableHead>
            ) : null}
            <TableHead className='text-right whitespace-normal'>
              {t('Records')}
            </TableHead>
            <TableHead className='pr-3 text-right whitespace-normal sm:pr-5'>
              {t('Total tokens')}
            </TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          {currentPage.items.map((row) => (
            <TableRow key={`${props.dimension}:${row.key}`}>
              <TableCell className='max-w-64 pl-3 wrap-anywhere whitespace-normal sm:pl-5'>
                {breakdownLabel(row, props.dimension)}
              </TableCell>
              <TableCell className='text-right font-medium tabular-nums'>
                {money(row.quota)}
              </TableCell>
              {customer ? (
                <TableCell className='text-right'>
                  <BillingDiscountTotal
                    coverage={row.customer_discount}
                    format={money}
                  />
                </TableCell>
              ) : null}
              <TableCell className='text-right tabular-nums'>
                {numberFormatter.format(row.record_count)}
              </TableCell>
              <TableCell className='pr-3 text-right tabular-nums sm:pr-5'>
                {numberFormatter.format(
                  row.prompt_tokens + row.completion_tokens
                )}
              </TableCell>
            </TableRow>
          ))}
        </TableBody>
      </Table>
      {pageCount > 1 && (
        <div className='flex justify-end gap-2 border-t px-3 py-2'>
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
          <span className='text-muted-foreground text-xs tabular-nums'>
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
        </div>
      )}
    </section>
  )
}
