import { useQuery } from '@tanstack/react-query'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { ErrorState } from '@/components/error-state'
import { Tabs, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { getPerfMetrics } from '@/features/performance-metrics/api'
import {
  formatLatency,
  formatThroughput,
  formatUptimePct,
} from '@/features/performance-metrics/lib/format'
import { requireServerSuccess } from '@/lib/server-error-message'
import { useAuthStore } from '@/stores/auth-store'

import { LatencyTrendChart, UptimeTrendChart } from './model-details-charts'

export function CatalogPerformance({ name }: { name: string }) {
  const { t } = useTranslation()
  const [hours, setHours] = useState(24)
  const viewer = useAuthStore((s) => s.auth.user?.id)
  const query = useQuery({
    queryKey: ['catalog-performance', viewer, name, hours],
    queryFn: async () =>
      requireServerSuccess(await getPerfMetrics(name, hours)).data,
    staleTime: 60000,
    retry: false,
  })
  const summary = query.data?.summary
  const groups = query.data?.groups
  const series = (query.data?.series ?? []).filter((p) => Number.isFinite(p.ts))
  const latency = series
    .filter((p) => p.avg_ttft_ms > 0)
    .map((p) => ({
      timestamp: new Date(p.ts * 1000).toISOString(),
      group: t('Time to first token'),
      ttft_ms: p.avg_ttft_ms,
    }))
  const success = series
    .filter((p) => Number.isFinite(p.success_rate))
    .map((p) => ({
      date: new Date(p.ts * 1000).toISOString(),
      uptime_pct: p.success_rate,
    }))
  const metrics = summary
    ? [
        [t('Success rate'), formatUptimePct(summary.success_rate)],
        [t('Average latency'), formatLatency(summary.avg_latency_ms)],
        [
          t('Time to first token'),
          formatLatency(
            groups?.length === 1 ? groups[0].avg_ttft_ms : Number.NaN
          ),
        ],
        [t('Throughput'), formatThroughput(summary.avg_tps)],
      ]
    : []
  return (
    <section className='space-y-5 text-sm'>
      <Tabs value={String(hours)} onValueChange={(v) => setHours(Number(v))}>
        <TabsList>
          <TabsTrigger value='24'>{t('Last 24 hours')}</TabsTrigger>
          <TabsTrigger value='168'>{t('Last 7 days')}</TabsTrigger>
        </TabsList>
      </Tabs>
      {query.isPending && <p role='status'>{t('Loading...')}</p>}
      {query.isError && (
        <ErrorState
          title={t('Failed to load performance data')}
          onRetry={() => void query.refetch()}
        />
      )}
      {query.isSuccess && !summary && !series.length && (
        <p className='text-muted-foreground rounded-lg border border-dashed p-8 text-center'>
          {t('Performance data is not yet available for this model.')}
        </p>
      )}
      {query.isSuccess && (
        <>
          {summary && (
            <dl className='grid grid-cols-2 gap-2 sm:grid-cols-4'>
              {metrics.map(([label, value]) => (
                <div className='bg-muted/60 rounded-xl p-3' key={label}>
                  <dt className='text-muted-foreground text-xs'>{label}</dt>
                  <dd className='mt-2 text-lg font-semibold tabular-nums'>
                    {value}
                  </dd>
                </div>
              ))}
            </dl>
          )}
          {latency.length > 1 && (
            <div className='rounded-xl border p-4'>
              <h3 className='mb-2 font-semibold'>{t('Time to first token')}</h3>
              <LatencyTrendChart series={latency} showDate={hours > 24} />
            </div>
          )}
          {success.length > 1 && (
            <div className='rounded-xl border p-4'>
              <h3 className='mb-2 font-semibold'>{t('Success rate')}</h3>
              <UptimeTrendChart series={success} />
            </div>
          )}
          {(summary || series.length > 0) && (
            <p className='text-muted-foreground'>
              {t('Hourly samples only. Hours without requests are omitted.')}
            </p>
          )}
        </>
      )}
    </section>
  )
}
