import { useQuery } from '@tanstack/react-query'
import { useState, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'

import {
  BillingDiscountDetail,
  BillingDiscountTotal,
  type BillingDiscountCoverage,
  type BillingPricing,
  BillingProcurementMovement,
} from '@/components/billing/billing-discount'
import { BillingAmountBasis } from '@/components/billing/billing-display-amount'
import { BillingFilterPanel } from '@/components/billing/billing-filter-panel'
import { BillingPeriodControls } from '@/components/billing/billing-period-controls'
import { formatHistoricalCNY } from '@/components/billing/historical-billing'
import { useBillingDateRange } from '@/components/billing/use-billing-date-range'
import { StaticDataTable } from '@/components/data-table'
import { ErrorState } from '@/components/error-state'
import { CursorPagination } from '@/components/lighting/cursor-pagination'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { NativeSelect } from '@/components/ui/native-select'
import { BillingExportButton } from '@/features/billing-export/report-export-button'
import { formatPlatformBillUSD } from '@/features/reconciliation/customer-bill-money'
import { ResellerUsageFacts } from '@/features/reseller/usage-facts'
import { useIsMobile } from '@/hooks/use-mobile'
import { toIntlLocale } from '@/i18n/languages'
import { api } from '@/lib/api'
import {
  beijingDateEndExclusiveToUnix,
  beijingDateStartToUnix,
  formatBeijingDateRange,
  formatTimestampInBeijingTime,
  getBeijingMonthToDateRange,
} from '@/lib/beijing-time'
import { formatBillQuota } from '@/lib/billing-amount'
import { formatNumber } from '@/lib/format'
import { requireServerSuccess } from '@/lib/server-error-message'
import { cn } from '@/lib/utils'
import { useAuthStore } from '@/stores/auth-store'

import {
  BillingCustomerDiscountSummary,
  type CustomerDiscountSummary,
} from './customer-discount-summary'
import { MobileStatementOverview } from './mobile-statement-overview'
import { PlatformWalletRefund } from './platform-wallet-refund'

type View = 'platform' | 'agent' | 'procurement' | 'self' | 'wallet'
const reservationKinds = new Set(['reserve', 'wallet_reserve', 'release'])
const paths: Record<View, string> = {
  platform: '/api/reconciliation/transactions',
  agent: '/api/reseller/self/statements/customers',
  procurement: '/api/reseller/self/statements/procurement',
  self: '/api/billing/self/transactions',
  wallet: '/api/billing/self/wallet',
}

type Row = {
  at: number
  operation?: string
  request_id?: string
  refund_number?: string
  customer_id?: number
  agent_id?: number
  model?: string
  channel_id?: number
  ownership?: string
  kind: string
  account?: string
  quota?: number
  wallet_delta?: number
  procurement?: number
  reservation?: number
  posted_at?: number
  pricing?: BillingPricing
  procurement_pricing?: BillingPricing
  pricing_status?: string
  usage?: Record<string, number>
  historical_cny?: string
}

type Totals = {
  confirmed: number
  refund: number
  net: number
  records: number
  review: number
  pending: number
  pending_posting: number
  recorded_net_only: number
  procurement: number
  procurement_spend?: number
  procurement_return?: number
  customer_discount?: BillingDiscountCoverage
  procurement_discount?: BillingDiscountCoverage
  wallet_in: number
  wallet_out: number
}

type Statement = {
  usage?: Record<string, number>
  items: Row[]
  customers?: CustomerDiscountSummary[]
  totals: Totals
  as_of: number
  version?: string
  recorded_until: number
  balance?: number
  reserved?: number
  balance_observed_at?: number
  projection_revision?: number
  next: boolean
  logging_enabled: boolean
}

type Filters = {
  start: string
  end: string
  customer: string
  agent: string
  ownership: string
  request: string
  model: string
}
const empty = {
  customer: '',
  agent: '',
  ownership: '',
  request: '',
  model: '',
}

function statementParams(filters: Filters, page: number): URLSearchParams {
  const params = new URLSearchParams({
    from: String(beijingDateStartToUnix(filters.start)),
    until: String(beijingDateEndExclusiveToUnix(filters.end)),
  })
  if (page > 1) params.set('page', String(page))
  const values = {
    customer_id: filters.customer,
    agent_id: filters.agent,
    ownership: filters.ownership,
    request_id: filters.request,
    model: filters.model,
  }
  for (const [key, value] of Object.entries(values)) {
    if (value.trim()) params.set(key, value.trim())
  }
  return params
}

export function BillingStatement(props: {
  view: View
  initial?: Partial<Filters>
  platformAgentId?: number
}) {
  const { t, i18n } = useTranslation()
  const isMobile = useIsMobile()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const userId = useAuthStore((s) => s.auth.user?.id)
  const currentMonth = getBeijingMonthToDateRange()
  const { start, end, ...initial } = {
    start: currentMonth.startDate,
    end: currentMonth.endDate,
    ...empty,
    ...props.initial,
  }
  const range = useBillingDateRange({
    initialRange: { startDate: start, endDate: end },
    required: true,
  })
  const [fields, setFields] = useState(initial)
  const [applied, setApplied] = useState<Filters>({ start, end, ...initial })
  const [page, setPage] = useState(1)
  const draft = { start: range.startDate, end: range.endDate, ...fields }
  const dirty = JSON.stringify(draft) !== JSON.stringify(applied)
  const from = beijingDateStartToUnix(draft.start)
  const until = beijingDateEndExclusiveToUnix(draft.end)
  const validPeriod =
    range.isDateRangeValid &&
    from !== undefined &&
    until !== undefined &&
    until - from <= 92 * 86400
  const wallet = props.view === 'wallet'
  const procurement = props.view === 'procurement'
  const platform = props.view === 'platform'
  const agent = props.view === 'agent' || procurement
  let title = t('Confirmed billing statement')
  let detailsLabel = t('Transaction details')
  if (wallet) {
    title = t('Wallet activity')
    detailsLabel = title
  } else if (procurement) {
    title = t('Settlement reconciliation')
    detailsLabel = t('Settlement details')
  }
  const summaryLabels: Record<View, string> = {
    wallet: t('Wallet summary'),
    procurement: t('Settlement summary'),
    platform: t('Customer bill summary'),
    agent: t('Customer bill summary'),
    self: t('Customer bill summary'),
  }
  const amountLabel = procurement ? t('Customer amount') : t('Amount')
  const endpoint = props.platformAgentId
    ? '/api/reconciliation/transactions/agent-settlement'
    : paths[props.view]
  const params = statementParams(applied, page)
  if (props.platformAgentId) {
    params.set('agent_id', String(props.platformAgentId))
  }
  const query = useQuery({
    queryKey: [
      'billing-statement',
      userId,
      endpoint,
      props.platformAgentId,
      applied,
      page,
    ],
    queryFn: async ({ signal }) => {
      const result = await api.get<{
        success: boolean
        data: Statement
        message?: string
      }>(`${endpoint}?${params}`, {
        signal,
        disableDuplicate: true,
        skipBusinessError: true,
      })
      return requireServerSuccess(result.data).data
    },
    enabled: Boolean(userId),
    retry: false,
    meta: { errorToast: false },
  })
  const statement = query.data
  const fileParams = statementParams(applied, 1)
  if (props.platformAgentId) {
    fileParams.set('agent_id', String(props.platformAgentId))
  }
  if (statement) fileParams.set('as_of', String(statement.as_of))
  if (statement?.version) fileParams.set('version', statement.version)
  const detailFile = `${endpoint}/export?${fileParams}`
  const summaryFile = `${detailFile}&file=summary`
  const report = statement
    ? {
        title: wallet ? t('Export wallet activity') : t('Export bill'),
        file: detailsLabel,
        range: formatBeijingDateRange(
          beijingDateStartToUnix(applied.start) ?? 0,
          statement.recorded_until
        ),
        cutoff: formatTimestampInBeijingTime(statement.as_of),
        filters: [
          applied.customer && `${t('Customer ID')} #${applied.customer}`,
          (props.platformAgentId || applied.agent) &&
            `${t('Agent ID')} #${props.platformAgentId || applied.agent}`,
          applied.request,
          applied.model,
          applied.ownership === 'direct' && t('Verified direct'),
          applied.ownership === 'agent' && t('Verified agent ownership'),
          applied.ownership === 'review' && t('Ownership needs review'),
        ]
          .filter(Boolean)
          .join(' · '),
        url: detailFile,
        files: [
          { file: detailsLabel, url: detailFile },
          {
            file: summaryLabels[props.view],
            url: summaryFile,
          },
        ],
        refresh: () => {
          void query.refetch()
        },
      }
    : undefined
  const number = (value?: number) =>
    value === undefined ? '—' : formatNumber(value, locale)
  const money = (value?: number) => {
    if (value === undefined) return '—'
    return props.platformAgentId
      ? formatPlatformBillUSD(value, locale)
      : formatBillQuota(value, locale)
  }
  const total = statement?.totals
  const stats: Array<[string, ReactNode]> = wallet
    ? [
        [t('Opening balance'), t('Unavailable')],
        [t('Verified wallet inflow'), money(total?.wallet_in)],
        [t('Verified wallet outflow'), money(total?.wallet_out)],
        [t('Closing balance'), t('Unavailable')],
        [t('Current balance'), money(statement?.balance)],
      ]
    : [
        [t('Confirmed consumption'), money(total?.confirmed)],
        [
          procurement ? t('Customer discount amount') : t('Customer discount'),
          <BillingDiscountTotal
            amountOnly={Boolean(props.platformAgentId)}
            key='customer-discount-total'
            coverage={total?.customer_discount}
            format={money}
          />,
        ],
        [t('Post-settlement refunds'), money(total?.refund)],
        [t('Net consumption'), money(total?.net)],
        [t('Pending settlement at cutoff'), total?.pending],
      ]
  if (!wallet && !agent && total?.recorded_net_only) {
    stats.push([t('Recorded net expense'), money(total.recorded_net_only)])
  }
  if (procurement) {
    stats.unshift(
      [t('Settlement amount'), money(total?.procurement_spend ?? 0)],
      [t('Settlement refund amount'), money(total?.procurement_return ?? 0)],
      [t('Net settlement amount'), money(total?.procurement)],
      [
        t('Settlement discount amount'),
        <BillingDiscountTotal
          amountOnly={Boolean(props.platformAgentId)}
          key='procurement-discount-total'
          procurement
          coverage={total?.procurement_discount}
          format={money}
        />,
      ],
      [
        t('Billing difference'),
        money(total ? total.net - total.procurement : undefined),
      ]
    )
    stats.push(
      [t('Published balance'), money(statement?.balance)],
      [t('Reserved'), money(statement?.reserved)],
      [t('Pending posting'), total?.pending_posting]
    )
  }
  if (!wallet) {
    stats.push([t('Billing records'), total?.records])
    if (statement?.usage) {
      stats.push([
        t('Recorded usage'),
        <ResellerUsageFacts key='recorded-usage' usage={statement.usage} />,
      ])
    }
  }
  stats.push([t('Needs review'), total?.review])
  const label = (kind: string) =>
    ({
      settle: t('Consumption'),
      refund: t('Refund'),
      reserve: t('Pending settlement'),
      release: t('Reservation released'),
      net: t('Recorded net expense'),
      review: t('Needs review'),
      usage: t('Funding deduction'),
      wallet_reserve: t('Wallet reservation'),
      movement_return: t('Funding return'),
      topup: t('Top-up'),
      redemption: t('Redemption Code'),
      checkin: t('Check-in Rewards'),
      adjustment: t('Quota adjustment'),
      subscription_purchase: t('Subscription purchased with balance'),
    })[kind] ?? kind
  const ownership = (kind?: string) =>
    ({
      direct: t('Verified direct'),
      agent: t('Verified agent ownership'),
      review: t('Ownership needs review'),
    })[kind ?? ''] ?? '—'
  const change = (key: keyof typeof empty, value: string) =>
    setFields({ ...fields, [key]: value })
  const displayedRange =
    applied.start === applied.end
      ? applied.start
      : `${applied.start} – ${applied.end}`
  const recordedRange = statement
    ? formatBeijingDateRange(
        beijingDateStartToUnix(applied.start) ?? 0,
        statement.recorded_until
      )
    : undefined
  return (
    <Card size='sm' className='data-[size=sm]:gap-2'>
      <CardHeader>
        <CardTitle>{title}</CardTitle>
      </CardHeader>
      <CardContent className='space-y-2'>
        <BillingFilterPanel
          dateRange={displayedRange}
          activeCount={
            [
              applied.customer,
              applied.agent,
              applied.ownership,
              applied.request,
              applied.model,
            ].filter(Boolean).length
          }
          status={
            dirty ? (
              <p role='status' className='text-muted-foreground mt-1 text-xs'>
                {validPeriod
                  ? t('Apply filters before exporting')
                  : t('The date range cannot exceed 92 days.')}
              </p>
            ) : null
          }
          actions={
            <>
              <Button
                type='button'
                variant='outline'
                disabled={!validPeriod}
                onClick={() => {
                  if (!dirty && page === 1) {
                    void query.refetch()
                    return
                  }
                  setApplied(draft)
                  setPage(1)
                }}
              >
                {t('Query')}
              </Button>
              {platform ? (
                <PlatformWalletRefund
                  onApproved={() => {
                    void query.refetch()
                  }}
                />
              ) : null}
              <BillingExportButton
                report={report}
                disabled={dirty || query.isFetching || query.isError}
              />
            </>
          }
        >
          <BillingPeriodControls
            compact
            range={range}
            currentMonth={currentMonth}
          />
          {!wallet && (
            <div className='mt-2 flex flex-wrap gap-2 border-t pt-2'>
              {platform || agent ? (
                <Input
                  className='w-36'
                  aria-label={t('Customer ID')}
                  placeholder={t('Customer ID')}
                  type='number'
                  min='1'
                  value={fields.customer}
                  onChange={(e) => change('customer', e.target.value)}
                />
              ) : null}
              {platform ? (
                <>
                  <NativeSelect
                    aria-label={t('Billing ownership')}
                    value={fields.ownership}
                    onChange={(e) => change('ownership', e.target.value)}
                  >
                    <option value=''>{t('All ownership')}</option>
                    <option value='direct'>{t('Verified direct')}</option>
                    <option value='agent'>
                      {t('Verified agent ownership')}
                    </option>
                    <option value='review'>
                      {t('Ownership needs review')}
                    </option>
                  </NativeSelect>
                  <Input
                    className='w-36'
                    aria-label={t('Agent ID')}
                    placeholder={t('Agent ID')}
                    type='number'
                    min='1'
                    value={fields.agent}
                    onChange={(e) => change('agent', e.target.value)}
                  />
                </>
              ) : null}
              <Input
                className='w-40'
                aria-label={t('Request ID')}
                placeholder={t('Request ID')}
                value={fields.request}
                onChange={(e) => change('request', e.target.value)}
              />
              <Input
                className='w-40'
                aria-label={t('Model')}
                placeholder={t('Model')}
                value={fields.model}
                onChange={(e) => change('model', e.target.value)}
              />
            </div>
          )}
        </BillingFilterPanel>
        {query.isPending ? <p role='status'>{t('Loading...')}</p> : null}
        {query.isError ? (
          <ErrorState
            className='min-h-32'
            description={t(
              query.error.message || 'Unable to load billing statement'
            )}
            onRetry={() => void query.refetch()}
          />
        ) : null}
        {statement && total ? (
          <>
            <div className='text-muted-foreground flex flex-wrap gap-x-3 gap-y-1 text-xs'>
              {recordedRange !== displayedRange && (
                <span>
                  {recordedRange} · {t('Beijing Time')}
                </span>
              )}
              <span>
                {props.platformAgentId ? 'USD' : <BillingAmountBasis />}
              </span>
              <span>
                {t('Data as of')}{' '}
                {formatTimestampInBeijingTime(statement.as_of)}
              </span>
              {statement.balance_observed_at ? (
                <span>
                  {t('Current balance observed at')}{' '}
                  {formatTimestampInBeijingTime(statement.balance_observed_at)}
                </span>
              ) : null}
            </div>
            {!statement.logging_enabled &&
            (wallet || platform || props.view === 'self') ? (
              <p className='text-muted-foreground text-sm'>
                {t('Consumption logging is disabled. Bills may be incomplete.')}
              </p>
            ) : null}
            <dl
              className={cn(
                'grid grid-cols-2 gap-x-3 gap-y-2 rounded-lg border px-3 py-2 sm:grid-cols-3',
                stats.length === 5 ? 'lg:grid-cols-6' : 'lg:grid-cols-5'
              )}
            >
              {stats.map(([name, value]) => (
                <div key={name}>
                  <dt className='text-muted-foreground text-xs'>{name}</dt>
                  <dd className='font-semibold wrap-anywhere tabular-nums'>
                    {typeof value === 'number' || value === undefined
                      ? number(value)
                      : value}
                  </dd>
                </div>
              ))}
            </dl>
            {(platform || props.view === 'agent') &&
            statement.customers?.length ? (
              <BillingCustomerDiscountSummary
                customers={statement.customers}
                format={money}
              />
            ) : null}
            <StaticDataTable
              data={statement.items}
              getRowKey={(row, index) =>
                row.operation ||
                `${row.at}-${row.request_id}-${row.kind}-${index}`
              }
              emptyContent={t('No results')}
              columns={[
                isMobile && !wallet
                  ? {
                      id: 'overview',
                      header: t('Transaction details'),
                      cell: (row: Row) => (
                        <MobileStatementOverview
                          model={row.model}
                          transaction={
                            row.refund_number
                              ? t('Platform approved wallet refund')
                              : label(row.kind)
                          }
                          amountLabel={
                            procurement ? t('Settlement amount') : t('Amount')
                          }
                          amount={
                            procurement ? (
                              <BillingProcurementMovement
                                kind={row.kind}
                                value={row.procurement}
                                format={money}
                              />
                            ) : (
                              money(row.quota)
                            )
                          }
                          usageLabel={t('Usage')}
                          usage={<ResellerUsageFacts usage={row.usage} />}
                          discountLabel={
                            procurement
                              ? t('Settlement discount amount')
                              : t('Customer discount')
                          }
                          discount={
                            <BillingDiscountDetail
                              amountOnly={Boolean(props.platformAgentId)}
                              procurement={procurement}
                              format={money}
                              kind={row.kind}
                              price={
                                procurement
                                  ? row.procurement_pricing
                                  : row.pricing
                              }
                              status={row.pricing_status}
                            />
                          }
                        />
                      ),
                    }
                  : {
                      id: 'model',
                      header: t('Model'),
                      cell: (row: Row) => row.model || '—',
                    },
                ...(procurement
                  ? [
                      {
                        id: 'procurement',
                        className: isMobile ? 'hidden' : undefined,
                        cellClassName: isMobile ? 'hidden' : undefined,
                        header: t('Settlement amount'),
                        cell: (row: Row) => (
                          <BillingProcurementMovement
                            kind={row.kind}
                            value={row.procurement}
                            format={money}
                          />
                        ),
                      },
                      {
                        id: 'procurement-discount',
                        className: isMobile ? 'hidden' : undefined,
                        cellClassName: isMobile ? 'hidden' : undefined,
                        header: t('Settlement discount amount'),
                        cell: (row: Row) => (
                          <BillingDiscountDetail
                            amountOnly={Boolean(props.platformAgentId)}
                            procurement
                            format={money}
                            kind={row.kind}
                            price={row.procurement_pricing}
                            status={row.pricing_status}
                          />
                        ),
                      },
                      {
                        id: 'billing-difference',
                        header: t('Billing difference'),
                        cell: (row: Row) =>
                          row.quota === undefined ||
                          row.procurement === undefined ||
                          reservationKinds.has(row.kind)
                            ? '—'
                            : money(row.quota - row.procurement),
                      },
                    ]
                  : []),
                ...(wallet
                  ? []
                  : [
                      {
                        id: 'usage',
                        className: isMobile ? 'hidden' : undefined,
                        cellClassName: isMobile ? 'hidden' : undefined,
                        header: t('Usage'),
                        cell: (row: Row) => (
                          <ResellerUsageFacts usage={row.usage} />
                        ),
                      },
                      {
                        id: 'pricing',
                        className:
                          isMobile && !procurement ? 'hidden' : undefined,
                        cellClassName:
                          isMobile && !procurement ? 'hidden' : undefined,
                        header: procurement
                          ? t('Customer discount amount')
                          : t('Customer discount'),
                        cell: (row: Row) => (
                          <BillingDiscountDetail
                            amountOnly={Boolean(props.platformAgentId)}
                            format={money}
                            kind={row.kind}
                            price={row.pricing}
                            status={row.pricing_status}
                          />
                        ),
                      },
                    ]),
                {
                  id: 'quota',
                  className:
                    isMobile && !wallet && !procurement ? 'hidden' : undefined,
                  cellClassName:
                    isMobile && !wallet && !procurement ? 'hidden' : undefined,
                  header: wallet ? t('Wallet movement amount') : amountLabel,
                  cell: (row) => money(row.quota),
                },
                {
                  id: 'at',
                  header: t('Business time'),
                  cell: (row) => formatTimestampInBeijingTime(row.at),
                },
                {
                  id: 'order',
                  header: wallet
                    ? t('Reference number')
                    : t('Original Request ID'),
                  cell: (row) => row.request_id || '—',
                },
                {
                  id: 'refund-number',
                  header: t('Refund number'),
                  cell: (row) => row.refund_number || '—',
                },
                ...(platform || agent
                  ? [
                      {
                        id: 'customer',
                        header: t('Customer ID'),
                        cell: (row: Row) => row.customer_id || '—',
                      },
                    ]
                  : []),
                ...(platform
                  ? [
                      {
                        id: 'ownership',
                        header: t('Billing ownership'),
                        cell: (row: Row) => ownership(row.ownership),
                      },
                      {
                        id: 'agent',
                        header: t('Agent ID'),
                        cell: (row: Row) => row.agent_id || '—',
                      },
                    ]
                  : []),
                ...(!wallet && props.view !== 'self'
                  ? [
                      {
                        id: 'channel',
                        header: t('Channel ID'),
                        cell: (row: Row) => row.channel_id || '—',
                      },
                      {
                        id: 'operation',
                        header: t('Operation ID'),
                        cell: (row: Row) => row.operation || '—',
                      },
                    ]
                  : []),
                {
                  id: 'kind',
                  header: t('Transaction type'),
                  cell: (row) =>
                    row.refund_number
                      ? t('Platform approved wallet refund')
                      : label(row.kind),
                },
                ...(wallet
                  ? [
                      {
                        id: 'account',
                        header: t('Funding account'),
                        cell: (row: Row) =>
                          ({
                            wallet: t('Wallet'),
                            subscription: t('Subscription'),
                          })[row.account ?? ''] ?? t('Needs review'),
                      },
                    ]
                  : []),
                ...(platform && applied.request.trim()
                  ? [
                      {
                        id: 'wallet-delta',
                        header: t('Wallet movement amount'),
                        cell: (row: Row) => money(row.wallet_delta),
                      },
                    ]
                  : []),
                ...(wallet || props.platformAgentId
                  ? []
                  : [
                      {
                        id: 'historical-amount',
                        header: t('Historical CNY amount'),
                        cell: (row: Row) => {
                          if (row.historical_cny) {
                            return formatHistoricalCNY(row.historical_cny)
                          }
                          if (
                            (row.kind === 'settle' &&
                              row.pricing_status !== 'not_applicable') ||
                            (row.kind === 'refund' && row.quota != null)
                          ) {
                            return t('Historical exchange rate unavailable')
                          }
                          return '—'
                        },
                      },
                    ]),
                ...(procurement
                  ? [
                      {
                        id: 'reservation',
                        header: t('Reservation change'),
                        cell: (row: Row) => money(row.reservation),
                      },
                      {
                        id: 'posted',
                        header: t('Posting time'),
                        cell: (row: Row) =>
                          row.posted_at
                            ? formatTimestampInBeijingTime(row.posted_at)
                            : t('Pending posting'),
                      },
                    ]
                  : []),
              ]}
            />
            <CursorPagination
              canGoBack={page > 1}
              canGoNext={statement.next}
              busy={query.isFetching}
              onPrevious={() => setPage(page - 1)}
              onNext={() => setPage(page + 1)}
              previousLabel={t('Previous page')}
              nextLabel={t('Next page')}
            />
          </>
        ) : null}
      </CardContent>
    </Card>
  )
}
