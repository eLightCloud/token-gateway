import { Download } from 'lucide-react'
import { useMemo, useState, type ReactNode } from 'react'
import { createPortal } from 'react-dom'
import { useTranslation } from 'react-i18next'

import { EmptyState } from '@/components/empty-state'
import { Button } from '@/components/ui/button'
import { Progress } from '@/components/ui/progress'
import {
  Table,
  TableBody,
  TableHead,
  TableHeader,
  TableCell,
  TableRow,
} from '@/components/ui/table'
import { DEFAULT_TIME_GRANULARITY } from '@/features/dashboard/constants'
import { requestPoints } from '@/features/dashboard/lib/request-points'
import { calculateDashboardStats } from '@/features/dashboard/lib/stats'
import type {
  DashboardFilters,
  QuotaDataItem,
} from '@/features/dashboard/types'
import { downloadCsv, toCsvLine } from '@/features/usage-logs/lib/export'
import { toIntlLocale } from '@/i18n/languages'
import { formatNumber, formatQuota, formatPercent } from '@/lib/format'
import { getRollingDateRange } from '@/lib/time'

import { RequestFilters, RequestTrend } from '../ui/request-trend'

export function ModelReport({
  data,
  loading,
  filters,
  onFilterChange,
  actions,
  children,
}: {
  data: QuotaDataItem[]
  loading: boolean
  filters: DashboardFilters
  onFilterChange: (filters: DashboardFilters) => void
  actions: HTMLDivElement | null
  children: ReactNode
}) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const [model, setModel] = useState('')
  const granularity = filters.time_granularity ?? DEFAULT_TIME_GRANULARITY
  const days =
    filters.start_timestamp && filters.end_timestamp
      ? (filters.end_timestamp.getTime() - filters.start_timestamp.getTime()) /
        86400000
      : 0
  const groups = useMemo(() => {
    const grouped = new Map<string, QuotaDataItem[]>()
    for (const item of data) {
      const name = item.model_name || ''
      const rows = grouped.get(name) ?? []
      rows.push(item)
      grouped.set(name, rows)
    }
    return grouped
  }, [data])
  const selected = groups.has(model) ? model : ''
  const filtered = selected ? (groups.get(selected) ?? data) : data
  const points = useMemo(
    () => requestPoints(filtered, granularity),
    [filtered, granularity]
  )
  const rows = useMemo(
    () =>
      Array.from(groups, ([name, items]) => ({
        name,
        ...calculateDashboardStats(items),
      }))
        .filter((row) => !selected || row.name === selected)
        .sort((a, b) => b.totalQuota - a.totalQuota),
    [groups, selected]
  )
  const total = rows.reduce((sum, row) => sum + row.totalQuota, 0)
  const headers = [t('Model'), t('Requests'), t('Tokens'), t('Recorded usage')]
  return (
    <>
      {actions &&
        createPortal(
          <Button
            variant='outline'
            disabled={loading || !rows.length}
            onClick={() => {
              downloadCsv('model-usage.csv', [
                toCsvLine(headers),
                ...rows.map((row) =>
                  toCsvLine([
                    row.name,
                    String(row.totalCount),
                    String(row.totalTokens),
                    formatQuota(row.totalQuota),
                  ])
                ),
              ])
            }}
          >
            <Download aria-hidden />
            {t('Export analysis')}
          </Button>,
          actions
        )}
      <RequestFilters
        days={days}
        model={selected}
        models={[...groups.keys()].filter(Boolean).sort()}
        setModel={setModel}
        granularity={granularity}
        onRange={(size) => {
          const { start, end } = getRollingDateRange(size)
          onFilterChange({
            ...filters,
            start_timestamp: start,
            end_timestamp: end,
            time_granularity: size === 1 ? 'hour' : 'day',
          })
        }}
      >
        <div className='ms-auto flex gap-2'>{children}</div>
      </RequestFilters>
      <div className='ops-panels'>
        <RequestTrend
          title={t('Model request trend')}
          description={selected || t('All models')}
          hourly={granularity === 'hour' && days <= 1}
          points={points}
          loading={loading}
        />
        <section className='ops-trend'>
          <header>
            <div>
              <h2>{t('Spend breakdown')}</h2>
              <p>{t('Ranked by recorded usage')}</p>
            </div>
          </header>
          {!loading && !rows.length && (
            <EmptyState title={t('No data available')} />
          )}
          <ul className='divide-y px-4'>
            {rows.slice(0, 5).map((row) => {
              const share = total > 0 ? (100 * row.totalQuota) / total : 0
              return (
                <li
                  key={row.name}
                  className='space-y-1.5 py-2 text-xs tabular-nums'
                >
                  <div className='flex justify-between gap-2'>
                    <span className='truncate' title={row.name}>
                      {row.name || '—'}
                    </span>
                    <strong>{formatQuota(row.totalQuota)}</strong>
                  </div>
                  <Progress
                    aria-label={row.name || t('Model')}
                    value={share}
                    className='h-1.5'
                  />
                  <div className='text-muted-foreground flex justify-between text-[11px]'>
                    <span>
                      {formatNumber(row.totalCount, locale)} {t('Requests')}
                    </span>
                    {formatPercent(share)}
                  </div>
                </li>
              )
            })}
          </ul>
        </section>
      </div>
      {rows.length > 0 && (
        <section className='settings-panel overflow-hidden'>
          <header>
            <h2>{t('Model request details')}</h2>
          </header>
          <div className='max-h-80 overflow-auto'>
            <Table withContainer={false}>
              <TableHeader>
                <TableRow>
                  {headers.map((label) => (
                    <TableHead key={label}>{label}</TableHead>
                  ))}
                </TableRow>
              </TableHeader>
              <TableBody>
                {rows.map((row) => (
                  <TableRow key={row.name}>
                    <TableCell>{row.name || '—'}</TableCell>
                    <TableCell>
                      {formatNumber(row.totalCount, locale)}
                    </TableCell>
                    <TableCell>
                      {formatNumber(row.totalTokens, locale)}
                    </TableCell>
                    <TableCell>{formatQuota(row.totalQuota)}</TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          </div>
        </section>
      )}
      <h2 className='mt-6 text-sm font-semibold'>{t('All models')}</h2>
    </>
  )
}
