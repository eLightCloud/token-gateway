import { useId, useState, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'
import { Area, AreaChart, CartesianGrid, XAxis, YAxis } from 'recharts'

import { EmptyState } from '@/components/empty-state'
import { ErrorState } from '@/components/error-state'
import { LoadingState } from '@/components/loading-state'
import { Button } from '@/components/ui/button'
import {
  ChartContainer,
  ChartTooltip,
  ChartTooltipContent,
} from '@/components/ui/chart'
import { NativeSelect, NativeSelectOption } from '@/components/ui/native-select'
import {
  Table,
  TableHeader,
  TableHead,
  TableBody,
  TableRow,
  TableCell,
} from '@/components/ui/table'
import type { requestPoints } from '@/features/dashboard/lib/request-points'
import { toIntlLocale } from '@/i18n/languages'
import { formatNumber } from '@/lib/format'
import type { TimeGranularity } from '@/lib/time'

export function RequestFilters({
  days,
  onRange,
  model,
  setModel,
  models,
  granularity,
  children,
}: {
  days: number
  onRange: (days: number) => void
  model: string
  setModel: (model: string) => void
  models: string[]
  granularity: TimeGranularity
  children?: ReactNode
}) {
  const { t } = useTranslation()
  const ranges = new Map([
    [1, t('Last 24 hours')],
    [7, t('Last 7 days')],
    [30, t('Last 30 days')],
  ])
  return (
    <div className='ops-filters' data-slot='table-filters'>
      <div role='group' aria-label={t('Time range')}>
        {[...ranges].map(([size, label]) => (
          <Button
            key={size}
            variant='ghost'
            aria-pressed={days === size}
            onClick={() => {
              onRange(size)
              setModel('')
            }}
          >
            {label}
          </Button>
        ))}
      </div>
      <NativeSelect
        aria-label={t('Model')}
        value={model}
        onChange={(e) => setModel(e.target.value)}
      >
        <NativeSelectOption value=''>{t('All models')}</NativeSelectOption>
        {models.map((name) => (
          <NativeSelectOption key={name} value={name}>
            {name}
          </NativeSelectOption>
        ))}
      </NativeSelect>
      <small>
        {{ hour: t('Hourly'), day: t('Daily'), week: t('Weekly') }[granularity]}{' '}
        · {Intl.DateTimeFormat().resolvedOptions().timeZone}
      </small>
      {children}
    </div>
  )
}

export function RequestTrend({
  points,
  title,
  description,
  hourly,
  loading,
  retry,
}: {
  points: ReturnType<typeof requestPoints>
  title: string
  description: string
  hourly: boolean
  loading: boolean
  retry?: () => void
}) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const [showRows, setShowRows] = useState(false)
  const gradient = useId()
  return (
    <section className='ops-trend'>
      <header>
        <div>
          <h2>{title}</h2>
          <p>{description}</p>
        </div>
        <span className='ops-legend'>{t('Requests')}</span>
      </header>
      {loading && <LoadingState />}
      {retry && (
        <ErrorState
          title={t('Unable to load request volume')}
          onRetry={retry}
        />
      )}
      {!loading && !retry && !points.length && (
        <EmptyState title={t('No data available')} />
      )}
      {!loading && !retry && points.length > 0 && (
        <>
          <ChartContainer
            config={{ count: { label: t('Requests'), color: '#257de0' } }}
            className='ops-chart'
          >
            <AreaChart
              data={points}
              accessibilityLayer
              margin={{ left: 0, right: 16, top: 18 }}
            >
              <defs>
                <linearGradient id={gradient} x1='0' x2='0' y1='0' y2='1'>
                  <stop
                    offset='0%'
                    stopColor='var(--color-count)'
                    stopOpacity={0.28}
                  />
                  <stop
                    offset='100%'
                    stopColor='var(--color-count)'
                    stopOpacity={0.015}
                  />
                </linearGradient>
              </defs>
              <CartesianGrid vertical={false} />
              <XAxis
                dataKey='time'
                axisLine={false}
                tickLine={false}
                minTickGap={24}
                tickFormatter={(value: string) =>
                  hourly ? value.slice(-5) : value
                }
              />
              <YAxis
                axisLine={false}
                tickLine={false}
                allowDecimals={false}
                tickFormatter={(n: number) => formatNumber(n, locale)}
              />
              <ChartTooltip content={<ChartTooltipContent />} />
              <Area
                dataKey='count'
                stroke='var(--color-count)'
                fill={`url(#${gradient})`}
                isAnimationActive={false}
                dot={points.length === 1}
              />
            </AreaChart>
          </ChartContainer>
          <Button
            variant='outline'
            size='sm'
            className='mx-4 mb-4'
            aria-expanded={showRows}
            onClick={() => setShowRows(!showRows)}
          >
            {showRows ? t('Hide data table') : t('View data table')}
          </Button>
          {showRows && (
            <div className='ops-data'>
              <Table aria-label={title} withContainer={false}>
                <TableHeader>
                  <TableRow>
                    <TableHead>{t('Time')}</TableHead>
                    <TableHead className='text-right'>
                      {t('Requests')}
                    </TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {points.map(({ ts, time, count }) => (
                    <TableRow key={ts}>
                      <TableCell>{time}</TableCell>
                      <TableCell className='text-right'>
                        {formatNumber(count, locale)}
                      </TableCell>
                    </TableRow>
                  ))}
                </TableBody>
              </Table>
            </div>
          )}
        </>
      )}
    </section>
  )
}
