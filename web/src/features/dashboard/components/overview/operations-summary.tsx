import { useQuery } from '@tanstack/react-query'
import { CircleCheck, Download, FileText, Timer, Wallet } from 'lucide-react'
import { useMemo, useState } from 'react'
import { createPortal } from 'react-dom'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import { getUserQuotaDates } from '@/features/dashboard/api'
import { requestPoints } from '@/features/dashboard/lib/request-points'
import { calculateDashboardStats } from '@/features/dashboard/lib/stats'
import { getDashboardPerfMetricsSummary } from '@/features/performance-metrics/api'
import {
  formatLatency,
  formatUptimePct,
} from '@/features/performance-metrics/lib/format'
import { downloadCsv, toCsvLine } from '@/features/usage-logs/lib/export'
import { useIsSidebarModuleVisible } from '@/hooks/use-sidebar-config'
import { toIntlLocale } from '@/i18n/languages'
import { hasPermission } from '@/lib/admin-permissions'
import { formatNumber, formatQuota } from '@/lib/format'
import { requireServerSuccess } from '@/lib/server-error-message'
import { computeTimeRange } from '@/lib/time'
import { useAuthStore } from '@/stores/auth-store'

import { RequestFilters, RequestTrend } from '../ui/request-trend'
import { StatCard } from '../ui/stat-card'
import { ChannelHealth } from './channel-health'
import { PerformanceHealthPanel } from './performance-health-panel'

export function OperationsSummary({
  actions,
}: {
  actions: HTMLDivElement | null
}) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const user = useAuthStore((s) => s.auth.user)
  const owner = user?.id
  const channelsVisible = useIsSidebarModuleVisible('/channels')
  const showChannels =
    channelsVisible &&
    user?.reseller_kind !== 'agent' &&
    hasPermission(user, 'channel', 'read')
  const [days, setDays] = useState(1)
  const [model, setModel] = useState('')
  const granularity = days === 1 ? 'hour' : 'day'
  const series = useQuery({
    queryKey: ['dashboard', 'platform-requests', owner, days, granularity],
    queryFn: async () =>
      requireServerSuccess(
        await getUserQuotaDates(
          { ...computeTimeRange(days), default_time: granularity },
          true
        )
      ),
    staleTime: 60000,
  })
  // Share the query and reporting window with PerformanceHealthPanel.
  const health = useQuery({
    queryKey: ['dashboard-perf-metrics-summary', 24],
    queryFn: async () =>
      requireServerSuccess(await getDashboardPerfMetricsSummary(24)),
    staleTime: 60000,
    retry: false,
  })
  const summary = health.data?.data
  const performance = model
    ? summary?.models?.find((item) => item.model_name === model)
    : summary?.summary
  const { models, points, requests, usage } = useMemo(() => {
    const available = new Set<string>()
    const data = series.data?.data ?? []
    for (const item of data) {
      if (item.model_name) available.add(item.model_name)
    }
    const selected = model
      ? data.filter((item) => item.model_name === model)
      : data
    const stats = calculateDashboardStats(selected)
    return {
      models: [...available].sort(),
      requests: stats.totalCount,
      usage: stats.totalQuota,
      points: requestPoints(selected, granularity),
    }
  }, [series.data, model, granularity])
  const ranges = new Map([
    [1, t('Last 24 hours')],
    [7, t('Last 7 days')],
    [30, t('Last 30 days')],
  ])
  const period = ranges.get(days) ?? ''
  const healthPeriod = t('Last 24 hours')
  const noUsage = series.isError || !points.length
  const cards = [
    {
      title: t('Total requests'),
      value: formatNumber(requests, locale),
      description: period,
      icon: FileText,
      loading: series.isLoading,
      error: noUsage,
    },
    {
      title: t('Success rate'),
      value: formatUptimePct(performance?.success_rate ?? Number.NaN),
      description: healthPeriod,
      icon: CircleCheck,
      loading: health.isLoading,
      error: !performance,
    },
    {
      title: t('Average latency'),
      value: formatLatency(performance?.avg_latency_ms ?? Number.NaN),
      description: healthPeriod,
      icon: Timer,
      loading: health.isLoading,
      error: !performance,
    },
    {
      title: t('Recorded usage'),
      value: formatQuota(usage),
      description: period,
      icon: Wallet,
      loading: series.isLoading,
      error: noUsage,
    },
  ]
  return (
    <div className='operations'>
      {actions &&
        createPortal(
          <Button
            variant='outline'
            disabled={noUsage}
            title={t('Download the displayed request trend as CSV')}
            onClick={() => {
              const lines = [
                toCsvLine([t('Time'), t('Requests')]),
                ...points.map(({ time, count }) =>
                  toCsvLine([time, String(count)])
                ),
              ]
              downloadCsv('request-trend.csv', lines)
            }}
          >
            <Download aria-hidden />
            {t('Export report')}
          </Button>,
          actions
        )}
      <RequestFilters
        days={days}
        onRange={setDays}
        model={model}
        setModel={setModel}
        models={models}
        granularity={granularity}
      />
      <div className='ops-metrics'>
        {cards.map((card) => (
          <article key={card.title}>
            <StatCard {...card} />
          </article>
        ))}
      </div>
      <div className='ops-panels'>
        <RequestTrend
          title={t('Request trend')}
          description={`${period} · ${model || t('All models')}`}
          hourly={days === 1}
          points={points}
          loading={series.isLoading}
          retry={series.isError ? () => void series.refetch() : undefined}
        />
        {showChannels ? <ChannelHealth /> : <PerformanceHealthPanel />}
      </div>
    </div>
  )
}
