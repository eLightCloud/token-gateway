import { BillingAmountBasis } from '@/components/billing/billing-display-amount'
import { useMutation, useQuery } from '@tanstack/react-query'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import {
  BillingDiscountTotal,
  billingDiscountCSVFormat,
} from '@/components/billing/billing-discount'
import { BillingFilterPanel } from '@/components/billing/billing-filter-panel'
import { StaticDataTable } from '@/components/data-table'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { BillingExportButton } from '@/features/billing-export/report-export-button'
import {
  beijingDateBoundaryToUnix,
  formatTimestampInBeijingTime,
  unixTimestampToBeijingDateInput,
} from '@/features/organizations/beijing-time'
import { organizationReportRange } from '@/features/organizations/billing-export-reports'
import { OrganizationReportPeriodControls } from '@/features/organizations/report-period-controls'
import { getBeijingUsageDefaultRange } from '@/features/organizations/usage-default-range'
import { useUsageDateRange } from '@/features/organizations/use-usage-date-range'
import { toIntlLocale } from '@/i18n/languages'
import { api } from '@/lib/api'
import { formatBillQuota } from '@/lib/billing-amount'
import { handleServerError } from '@/lib/handle-server-error'
import { requireServerSuccess } from '@/lib/server-error-message'

import {
  billingDailyPilotAvailabilityKey,
  billingDailyPilotReportKey,
} from './query-keys'

const endpoint = '/api/reconciliation/transactions/daily'
type DailyCell = {
  day_start: number
  customer_id: number
  agent_id: number
  model: string
  channel_id: number
  confirmed: number
  refund: number
  records: number
  discount_quota: number
  markup_quota: number
  verified_pricing_records: number
  eligible_pricing_records: number
}
function dailyDiscount(row: DailyCell) {
  return {
    discount_quota: row.discount_quota,
    markup_quota: row.markup_quota,
    verified: row.verified_pricing_records,
    eligible: row.eligible_pricing_records,
  }
}
type DailyReport = {
  days: {
    date: string
    status: 'ready' | 'missing' | 'queued' | 'stale'
    preview?: boolean
  }[]
  items: DailyCell[]
  total: DailyCell
  as_of: number
  next: boolean
  version?: string
}
type APIResponse<T> = { success: boolean; data: T; message?: string }

export function BillingDailyPilot() {
  const available = useQuery({
    queryKey: billingDailyPilotAvailabilityKey,
    queryFn: async ({ signal }) => {
      const response = await api.get<APIResponse<{ enabled: boolean }>>(
        endpoint,
        { signal, disableDuplicate: true, skipBusinessError: true }
      )
      return requireServerSuccess(response.data).data.enabled
    },
    retry: 1,
    meta: { errorToast: false },
  })
  if (!available.data) return null
  return <BillingDailyReport />
}

function BillingDailyReport() {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const money = (n: number) => formatBillQuota(n, locale)
  const currentMonth = getBeijingUsageDefaultRange()
  const range = useUsageDateRange({
    initialRange: currentMonth,
    required: true,
  })
  const [applied, setApplied] = useState<{ from: string; until: string }>()
  const [page, setPage] = useState(1)
  const params = applied ? new URLSearchParams(applied) : undefined
  const dirty =
    applied?.from !== range.startDate || applied.until !== range.endDate
  const from = beijingDateBoundaryToUnix(range.startDate, false)
  const until = beijingDateBoundaryToUnix(range.endDate, true)
  const valid =
    range.isDateRangeValid &&
    from !== undefined &&
    until !== undefined &&
    until - from < 31 * 86400
  const report = useQuery({
    queryKey: [...billingDailyPilotReportKey, applied, page],
    enabled: Boolean(params),
    queryFn: async ({ signal }) => {
      const response = await api.get<APIResponse<{ report: DailyReport }>>(
        `${endpoint}?${params}&page=${page}`,
        { signal, disableDuplicate: true, skipBusinessError: true }
      )
      return requireServerSuccess(response.data).data.report
    },
    retry: false,
    meta: { errorToast: false },
  })
  const data = report.data
  const missing = data?.days.filter((day) => day.status !== 'ready') ?? []
  const requestable = missing.filter((day) => day.status === 'missing')
  const build = useMutation({
    mutationFn: async (dates: string[]) => {
      for (const day of dates) {
        const response = await api.post<APIResponse<null>>(
          endpoint,
          { day },
          { skipBusinessError: true }
        )
        requireServerSuccess(response.data)
      }
    },
    onSettled: () => {
      void report.refetch()
    },
    onError: (error) => handleServerError(error),
  })
  const reportRange = applied
    ? organizationReportRange(
        beijingDateBoundaryToUnix(applied.from, false) ?? 0,
        (beijingDateBoundaryToUnix(applied.until, true) ?? 0) + 1
      )
    : ''
  const exportReport =
    data?.version && params
      ? {
          title: t('Export daily billing summary'),
          file: t('Daily billing summary'),
          range: reportRange,
          cutoff: formatTimestampInBeijingTime(data.as_of),
          url: `${endpoint}/export?${params}&version=${data.version}&format=${billingDiscountCSVFormat}`,
          refresh: () => {
            void report.refetch()
          },
        }
      : undefined
  return (
    <Card size='sm' className='data-[size=sm]:gap-2'>
      <CardHeader>
        <CardTitle>{t('Daily billing summary pilot')}</CardTitle>
      </CardHeader>
      <CardContent className='space-y-2'>
        <BillingFilterPanel
          dateRange={
            reportRange || `${currentMonth.startDate} – ${currentMonth.endDate}`
          }
          status={
            applied && dirty ? (
              <p role='status' className='text-muted-foreground mt-1 text-xs'>
                {t('Filters changed. Click Query to apply.')}
              </p>
            ) : null
          }
          actions={
            <>
              <Button
                type='button'
                variant='outline'
                disabled={!valid || build.isPending}
                onClick={() => {
                  setPage(1)
                  if (dirty) {
                    setApplied({ from: range.startDate, until: range.endDate })
                  } else {
                    void report.refetch()
                  }
                }}
              >
                {t('Query')}
              </Button>
              {requestable.length > 0 && !dirty ? (
                <Button
                  type='button'
                  variant='outline'
                  disabled={build.isPending || report.isFetching}
                  onClick={() =>
                    build.mutate(requestable.map((day) => day.date))
                  }
                >
                  {build.isPending
                    ? t('Generating…')
                    : t('Build missing or changed days')}
                </Button>
              ) : null}
              <BillingExportButton
                report={exportReport}
                disabled={
                  dirty ||
                  report.isFetching ||
                  report.isError ||
                  build.isPending
                }
              />
            </>
          }
        >
          <OrganizationReportPeriodControls
            compact
            range={range}
            currentMonth={currentMonth}
          />
          <p className='text-muted-foreground mt-2 text-xs'>
            {t(
              'Verified agent customer billing events only. Usage and historical currency amounts are outside this pilot.'
            )}
          </p>
        </BillingFilterPanel>
        {report.isFetching ? <p role='status'>{t('Loading...')}</p> : null}
        {report.isError ? <p role='alert'>{t(report.error.message)}</p> : null}
        {!dirty &&
        !report.isFetching &&
        !report.isError &&
        missing.length > 0 ? (
          <Alert role='status'>
            <AlertTitle>
              {t('{{count}} days need a snapshot before export.', {
                count: missing.length,
              })}
            </AlertTitle>
            <AlertDescription>
              <ul className='flex flex-wrap gap-x-3 gap-y-1'>
                {missing.map((day) => (
                  <li key={day.date}>
                    {day.date} (
                    {
                      {
                        stale: t('Data changed'),
                        queued: t('Queued'),
                        missing: t('Missing snapshot'),
                        ready: '',
                      }[day.status]
                    }
                    )
                  </li>
                ))}
              </ul>
            </AlertDescription>
          </Alert>
        ) : null}
        {data?.version && !dirty && !report.isFetching && !report.isError ? (
          <>
            <p className='text-muted-foreground text-xs'>
              {data.days.some((day) => day.preview)
                ? `${t('Today')} · ${t('Preview')} · `
                : ''}
              {t('Data as of')} {formatTimestampInBeijingTime(data.as_of)}
            </p>
            <p className='text-muted-foreground text-xs'><BillingAmountBasis /></p>
            <dl className='grid grid-cols-2 gap-x-3 gap-y-2 rounded-lg border px-3 py-2 sm:grid-cols-4'>
              {[
                [t('Confirmed consumption'), data.total.confirmed],
                [t('Post-settlement refunds'), data.total.refund],
                [
                  t('Net consumption'),
                  data.total.confirmed - data.total.refund,
                ],
              ].map(([label, value]) => (
                <div key={label}>
                  <dt className='text-muted-foreground text-sm'>{label}</dt>
                  <dd className='font-medium tabular-nums'>
                    {money(Number(value))}
                  </dd>
                </div>
              ))}
            </dl>
            <div className='border-b px-3 pb-2 text-sm'>
              <p className='text-muted-foreground'>{t('Customer discount')}</p>
              <BillingDiscountTotal
                coverage={dailyDiscount(data.total)}
                format={money}
              />
            </div>
            <StaticDataTable
              data={data.items}
              getRowKey={(row) =>
                `${row.day_start}-${row.customer_id}-${row.agent_id}-${row.channel_id}-${row.model}`
              }
              emptyContent={t('No results')}
              columns={[
                {
                  id: 'day',
                  header: t('Billing date (Beijing time)'),
                  cell: (row) => unixTimestampToBeijingDateInput(row.day_start),
                },
                {
                  id: 'customer',
                  header: t('Customer ID'),
                  cell: (row) => row.customer_id,
                },
                {
                  id: 'agent',
                  header: t('Agent ID'),
                  cell: (row) => row.agent_id,
                },
                { id: 'model', header: t('Model'), cell: (row) => row.model },
                {
                  id: 'channel',
                  header: t('Channel ID'),
                  cell: (row) => row.channel_id,
                },
                {
                  id: 'confirmed',
                  header: t('Confirmed consumption'),
                  cell: (row) => money(row.confirmed),
                },
                {
                  id: 'refund',
                  header: t('Post-settlement refunds'),
                  cell: (row) => money(row.refund),
                },
                {
                  id: 'net',
                  header: t('Net consumption'),
                  cell: (row) => money(row.confirmed - row.refund),
                },
                {
                  id: 'coverage',
                  header: t('Customer discount'),
                  cell: (row) => (
                    <BillingDiscountTotal
                      coverage={dailyDiscount(row)}
                      format={money}
                    />
                  ),
                },
              ]}
            />
            {page > 1 || data.next ? (
              <div className='flex gap-2'>
                <Button
                  variant='outline'
                  disabled={page <= 1}
                  onClick={() => setPage(page - 1)}
                >
                  {t('Previous')}
                </Button>
                <Button
                  variant='outline'
                  disabled={!data.next}
                  onClick={() => setPage(page + 1)}
                >
                  {t('Next')}
                </Button>
              </div>
            ) : null}
          </>
        ) : null}
      </CardContent>
    </Card>
  )
}
