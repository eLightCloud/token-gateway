import { useTranslation } from 'react-i18next'

import { CopyButton } from '@/components/copy-button'
import {
  StaticDataTable,
  type StaticDataTableColumn,
} from '@/components/data-table'
import { StatusBadge } from '@/components/status-badge'
import type { ChannelBillEntry } from '@/features/reconciliation/channel-bill-api'
import { toIntlLocale } from '@/i18n/languages'
import { formatTimestampInBeijingTime } from '@/lib/beijing-time'
import { formatBillQuota } from '@/lib/billing-amount'
import { formatExactUSD } from '@/lib/currency'
import { formatNumber } from '@/lib/format'

import { formatResponseTime } from '../../lib'
import type { ChannelTestRecord } from './channel-test-logs'

type Entry = ChannelTestRecord | ChannelBillEntry

export function ChannelTestLogTable(props: {
  entries: Entry[]
  showProvider: boolean
}) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const columns: StaticDataTableColumn<Entry>[] = [
    {
      id: 'model',
      header: (
        <>
          <div>{t('Model')}</div>
          <div data-table-text='secondary'>{t('Time (Beijing time)')}</div>
        </>
      ),
      cell: (row) => (
        <div className='max-w-48'>
          <div className='wrap-anywhere whitespace-normal'>
            {row.model || '—'}
          </div>
          <span data-table-text='secondary' className='text-muted-foreground'>
            {formatTimestampInBeijingTime(row.at)}
          </span>
        </div>
      ),
    },
    {
      id: 'status',
      header: t('Status'),
      cell: (row) => {
        if (
          !('success' in row) &&
          row.outcome !== 'test_completed' &&
          row.outcome !== 'test_failed' &&
          row.outcome !== 'upstream_error'
        ) {
          return t('Unknown')
        }
        const success =
          'success' in row ? row.success : row.outcome === 'test_completed'
        return (
          <>
            <StatusBadge
              variant={success ? 'success' : 'danger'}
              label={success ? t('Success') : t('Failed')}
              copyable={false}
            />
            {'responseTime' in row && row.responseTime != null && (
              <div
                data-table-text='secondary'
                className='text-muted-foreground'
              >
                {formatResponseTime(row.responseTime, t)}
              </div>
            )}
          </>
        )
      },
    },
    {
      id: 'tokens',
      header: `${t('Input Tokens')} / ${t('Output Tokens')}`,
      className: 'text-right',
      cell: (row) => {
        if (
          (row.prompt_tokens == null && row.completion_tokens == null) ||
          (!('success' in row) &&
            ((row.attempt_id && row.outcome !== 'test_completed') ||
              (!row.prompt_tokens && !row.completion_tokens)))
        ) {
          return '—'
        }
        return (
          <>
            <div>
              {formatNumber(row.prompt_tokens, locale)} /{' '}
              {formatNumber(row.completion_tokens, locale)}
            </div>
            {'success' in row && (
              <div
                data-table-text='secondary'
                className='text-muted-foreground'
              >
                {row.tokens_estimated && <div>{t('Local estimate')}</div>}
                {row.cache_read_tokens != null && (
                  <div>
                    {t('Cache Read')}{' '}
                    {formatNumber(row.cache_read_tokens, locale)}
                  </div>
                )}
                {row.cache_write_tokens != null && (
                  <div>
                    {t('Cache Write')}{' '}
                    {formatNumber(row.cache_write_tokens, locale)}
                  </div>
                )}
              </div>
            )}
          </>
        )
      },
    },
  ]
  if (props.entries.length && 'charged_quota' in props.entries[0]) {
    columns.push(
      {
        id: 'estimate',
        header: t('Gateway estimate'),
        className: 'text-right',
        cell: (row) =>
          'estimated_quota' in row && row.estimated_quota != null
            ? formatBillQuota(row.estimated_quota, locale)
            : '—',
      },
      {
        id: 'charge',
        header: t('Account charge'),
        className: 'text-right',
        cell: (row) =>
          'charged_quota' in row
            ? formatBillQuota(row.charged_quota, locale)
            : '—',
      }
    )
  }
  if (props.showProvider) {
    const sources = {
      provider: t('Provider reported'),
      reconciled: t('Reconciled'),
      estimate: t('Estimated cost'),
    }
    columns.push({
      id: 'cost',
      header: t('Upstream cost'),
      className: 'text-right',
      cell: (row) => {
        if ('success' in row) {
          return row.provider_cost_usd == null
            ? t('Not reported')
            : formatExactUSD(row.provider_cost_usd, locale)
        }
        if (!row.cost) return t('Not reported')
        return (
          <>
            {row.amount && <div>{formatExactUSD(row.amount, locale)}</div>}
            {row.cost.currency !== 'USD' && (
              <div>
                {row.cost.original_amount} {row.cost.currency}
              </div>
            )}
            <div data-table-text='secondary' className='text-muted-foreground'>
              {sources[row.cost.source]}
            </div>
          </>
        )
      },
    })
  }
  columns.push({
    id: 'request',
    header: t('Request ID'),
    cell: (row) => {
      const upstreamID =
        'upstream_request_id' in row ? row.upstream_request_id : ''
      if (!row.request_id && !upstreamID) return '—'
      return (
        <div className='flex flex-col items-start'>
          {[
            [t('Local request ID'), row.request_id],
            [t('Upstream Request ID'), upstreamID],
          ].map(
            ([label, id]) =>
              id && (
                <CopyButton
                  key={label}
                  value={id}
                  size='sm'
                  className='max-w-44 px-1'
                  aria-label={t('Copy {{field}}', { field: label })}
                >
                  <span
                    title={`${label} · ${id}`}
                    className='truncate'
                    data-table-text='secondary'
                  >
                    {id}
                  </span>
                </CopyButton>
              )
          )}
        </div>
      )
    },
  })
  return (
    <StaticDataTable
      data={props.entries}
      getRowKey={(row) => ('key' in row ? row.key : row.request_id)}
      tableProps={{ 'aria-label': t('Channel tests') }}
      columns={columns}
    />
  )
}
