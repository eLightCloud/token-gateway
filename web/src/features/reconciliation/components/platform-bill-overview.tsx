import { useQuery } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
import { Skeleton } from '@/components/ui/skeleton'
import { toIntlLocale } from '@/i18n/languages'
import { api } from '@/lib/api'
import { formatNumber } from '@/lib/format'
import { requireServerSuccess } from '@/lib/server-error-message'

import { formatCustomerBillUSD } from '../customer-bill-money'

type BillOverview = {
  customers: number
  agents: number
  organizations: number
  channels: number
  consumption?: string
  records?: number
  consumption_limited?: boolean
}

export function PlatformBillOverview(props: {
  customerPeriod: { from: number; until: number }
}) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const overview = useQuery({
    queryKey: ['platform-bill-overview', props.customerPeriod],
    queryFn: async ({ signal }) => {
      const response = await api.get<{
        success: boolean
        message: string
        data: BillOverview
      }>('/api/reconciliation/transactions/overview', {
        params: props.customerPeriod,
        signal,
        disableDuplicate: true,
      })
      return requireServerSuccess(response.data).data
    },
    staleTime: 30_000,
  })
  const data = overview.data
  const count = (value?: number) =>
    value === undefined ? '—' : formatNumber(value, locale)
  const metrics = [
    {
      label: t('Total consumption'),
      value: formatCustomerBillUSD(data?.consumption, locale),
    },
    {
      label: t('Total records'),
      value: count(data?.records),
    },
    {
      label: t('Total customers'),
      value: count(data?.customers),
    },
    {
      label: t('Total agents'),
      value: count(data?.agents),
    },
    {
      label: t('Total organizations'),
      value: count(data?.organizations),
    },
    {
      label: t('Total channels'),
      value: count(data?.channels),
    },
  ]

  return (
    <div className='w-full space-y-2'>
      <dl className='grid grid-cols-2 gap-2 sm:grid-cols-3 xl:grid-cols-6'>
        {metrics.map((metric) => (
          <Card key={metric.label} size='sm' className='min-w-0 gap-0 py-2'>
            <CardContent>
              <dt className='text-muted-foreground text-xs'>{metric.label}</dt>
              <dd
                aria-busy={overview.isPending}
                className='mt-0.5 min-h-6 text-base font-semibold wrap-anywhere tabular-nums'
              >
                {overview.isPending ? (
                  <Skeleton className='mt-1 h-4 w-14' />
                ) : (
                  metric.value
                )}
              </dd>
            </CardContent>
          </Card>
        ))}
      </dl>
      {data?.consumption_limited && (
        <p role='status' className='text-muted-foreground text-sm'>
          {t('Consumption totals exceed the read limit for this period.')}
        </p>
      )}
      {overview.isError && (
        <div role='status' className='flex items-center gap-2 text-sm'>
          <span>{t('Unable to load bill overview')}</span>
          <Button
            size='sm'
            variant='outline'
            onClick={() => void overview.refetch()}
          >
            {t('Retry')}
          </Button>
        </div>
      )}
    </div>
  )
}
