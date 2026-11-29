import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import { toIntlLocale } from '@/i18n/languages'
import {
  formatTimestampInBeijingTime,
  unixTimestampToBeijingDateInput,
} from '@/lib/beijing-time'
import { formatNumber } from '@/lib/format'

import type {
  ChannelBillEntry,
  ChannelBillGroup,
  ChannelBillMonth,
  ChannelBillTotals,
} from '../channel-bill-api'
import { formatCustomerBillUSD } from '../customer-bill-money'
import { ChannelBillLogDetails } from './channel-bill-log-details'

export function ChannelBillTotalsBar(props: {
  totals: ChannelBillTotals
  limited: boolean
}) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const unknown = props.limited && props.totals.records === 0
  return (
    <dl className='grid grid-cols-2 divide-x rounded-lg border sm:grid-cols-4'>
      {[
        [
          t('Consumption amount'),
          props.totals.amount
            ? formatCustomerBillUSD(props.totals.amount, locale)
            : '—',
        ],
        [t('Records'), formatNumber(props.totals.records, locale)],
        [t('Input Tokens'), formatNumber(props.totals.prompt_tokens, locale)],
        [
          t('Output Tokens'),
          formatNumber(props.totals.completion_tokens, locale),
        ],
      ].map(([label, value]) => (
        <div
          key={label}
          className='min-w-0 px-3 py-2 max-sm:nth-[2n]:border-r-0 max-sm:nth-[n+3]:border-t sm:px-4 sm:py-3'
        >
          <dt className='text-muted-foreground text-xs'>{label}</dt>
          <dd className='font-semibold wrap-anywhere tabular-nums sm:text-lg'>
            {unknown ? '—' : value}
          </dd>
        </div>
      ))}
    </dl>
  )
}

function ChannelBillTotalsHeaders(props: { entries?: boolean }) {
  const { t } = useTranslation()
  return (
    <>
      <TableHead className='text-right'>{t('Consumption amount')}</TableHead>
      {!props.entries && (
        <TableHead className='text-right'>{t('Records')}</TableHead>
      )}
      <TableHead className='text-right'>{t('Input Tokens')}</TableHead>
      <TableHead className='text-right'>{t('Output Tokens')}</TableHead>
    </>
  )
}

function ChannelBillTotalsCells(props: {
  row: ChannelBillTotals
  entries?: boolean
  limited?: boolean
}) {
  const { i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const unknown = props.limited && props.row.records === 0
  return (
    <>
      <TableCell className='text-right tabular-nums'>
        {unknown || !props.row.amount
          ? '—'
          : formatCustomerBillUSD(props.row.amount, locale)}
      </TableCell>
      {!props.entries && (
        <TableCell className='text-right tabular-nums'>
          {unknown ? '—' : formatNumber(props.row.records, locale)}
        </TableCell>
      )}
      <TableCell className='text-right tabular-nums'>
        {unknown ? '—' : formatNumber(props.row.prompt_tokens, locale)}
      </TableCell>
      <TableCell className='text-right tabular-nums'>
        {unknown ? '—' : formatNumber(props.row.completion_tokens, locale)}
      </TableCell>
    </>
  )
}

export function ChannelBillGroups(props: {
  rows: ChannelBillGroup[]
  byModel: boolean
  onOpen: (row: ChannelBillGroup) => void
}) {
  const { t } = useTranslation()
  if (props.byModel && !props.rows.length) return <ChannelBillEmpty />
  return (
    <Table>
      <TableHeader>
        <TableRow>
          <TableHead>{props.byModel ? t('Model') : t('Channel')}</TableHead>
          <ChannelBillTotalsHeaders />
        </TableRow>
      </TableHeader>
      <TableBody>
        {props.rows.length === 0 && (
          <TableRow>
            <TableCell colSpan={5}>
              <ChannelBillEmpty />
            </TableCell>
          </TableRow>
        )}
        {props.rows.map((row) => {
          const channel =
            row.channel_id === 0
              ? t('Unassigned channel')
              : [row.channel, `#${row.channel_id}`].filter(Boolean).join(' · ')
          return (
            <TableRow key={JSON.stringify([row.channel_id, row.model])}>
              <TableCell>
                <Button
                  type='button'
                  variant='link'
                  size='sm'
                  className='px-0'
                  onClick={() => props.onOpen(row)}
                >
                  {props.byModel ? row.model || '—' : channel}
                </Button>
              </TableCell>
              <ChannelBillTotalsCells row={row} />
            </TableRow>
          )
        })}
      </TableBody>
    </Table>
  )
}

export function ChannelBillEntries(props: {
  rows: ChannelBillEntry[]
  filtered: boolean
}) {
  const { t } = useTranslation()
  if (!props.rows.length) return <ChannelBillEmpty filtered={props.filtered} />
  return (
    <Table>
      <TableHeader>
        <TableRow>
          <TableHead className='w-0'>{t('Actions')}</TableHead>
          <TableHead>{t('Time (Beijing time)')}</TableHead>
          <TableHead>{t('Channel')}</TableHead>
          <TableHead>{t('Model')}</TableHead>
          <ChannelBillTotalsHeaders entries />
          <TableHead>{t('Request ID')}</TableHead>
          <TableHead>{t('Upstream Request ID')}</TableHead>
        </TableRow>
      </TableHeader>
      <TableBody>
        {props.rows.map((row) => (
          <TableRow key={row.key}>
            <TableCell>
              <ChannelBillLogDetails row={row} />
            </TableCell>
            <TableCell className='tabular-nums'>
              {formatTimestampInBeijingTime(row.at)}
            </TableCell>
            <TableCell>
              {row.channel_id === 0
                ? t('Unassigned channel')
                : [row.channel, `#${row.channel_id}`]
                    .filter(Boolean)
                    .join(' · ')}
            </TableCell>
            <TableCell>{row.model || '—'}</TableCell>
            <ChannelBillTotalsCells row={row} entries />
            <TableCell className='font-mono text-xs'>
              {row.request_id || '—'}
            </TableCell>
            <TableCell className='font-mono text-xs'>
              {row.upstream_request_id || '—'}
            </TableCell>
          </TableRow>
        ))}
      </TableBody>
    </Table>
  )
}

export function ChannelBillHistory(props: {
  rows: ChannelBillMonth[]
  onOpen: (month: ChannelBillMonth) => void
}) {
  const { t } = useTranslation()
  if (!props.rows.length) {
    return (
      <p className='text-muted-foreground p-4 text-sm'>{t('No past bills')}</p>
    )
  }
  return (
    <Table>
      <TableHeader>
        <TableRow>
          <TableHead>{t('Billing period')}</TableHead>
          <ChannelBillTotalsHeaders />
          <TableHead>{t('Status')}</TableHead>
        </TableRow>
      </TableHeader>
      <TableBody>
        {props.rows.map((row) => (
          <TableRow key={row.from}>
            <TableCell>
              <Button
                type='button'
                size='sm'
                variant='link'
                className='px-0'
                onClick={() => props.onOpen(row)}
              >
                {unixTimestampToBeijingDateInput(row.from).slice(0, 7)}
              </Button>
            </TableCell>
            <ChannelBillTotalsCells
              row={row.totals}
              limited={row.limited || row.pending}
            />
            <TableCell className='text-muted-foreground'>
              {row.pending && t('Channel bill is being prepared')}
              {!row.pending &&
                (row.limited
                  ? t('Records may be incomplete')
                  : t('Available logs'))}
            </TableCell>
          </TableRow>
        ))}
      </TableBody>
    </Table>
  )
}

export function ChannelBillPagination(props: {
  page: number
  more: boolean
  busy?: boolean
  onPage: (page: number) => void
}) {
  const { t } = useTranslation()
  if (props.page === 1 && !props.more) return null
  return (
    <nav aria-label={t('Page')} className='flex justify-end gap-2 p-2'>
      <Button
        size='sm'
        variant='outline'
        disabled={props.busy || props.page === 1}
        onClick={() => props.onPage(props.page - 1)}
      >
        {t('Previous page')}
      </Button>
      <Button
        size='sm'
        variant='outline'
        disabled={props.busy || !props.more}
        onClick={() => props.onPage(props.page + 1)}
      >
        {t('Next page')}
      </Button>
    </nav>
  )
}

function ChannelBillEmpty(props: { filtered?: boolean }) {
  const { t } = useTranslation()
  return (
    <p className='text-muted-foreground p-4 text-sm'>
      {props.filtered
        ? t('No matching results')
        : t('No bill records in this period')}
    </p>
  )
}
