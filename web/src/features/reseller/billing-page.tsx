/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/
import { useQuery } from '@tanstack/react-query'
import { Link } from '@tanstack/react-router'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import {
  BillingDiscountDetail,
  BillingDiscountTotal,
  BillingProcurementMovement,
} from '@/components/billing/billing-discount'
import { BillingAmountBasis } from '@/components/billing/billing-display-amount'
import { BillingFilterPanel } from '@/components/billing/billing-filter-panel'
import {
  StaticDataTable,
  type StaticDataTableColumn,
} from '@/components/data-table'
import { DatePicker } from '@/components/date-picker'
import { SectionPageLayout } from '@/components/layout'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { NativeSelect } from '@/components/ui/native-select'
import { BillingExportButton } from '@/features/billing-export/report-export-button'
import { BillingStatement } from '@/features/billing-statements/billing-statement'
import { toIntlLocale } from '@/i18n/languages'
import {
  beijingDateBoundaryToUnix,
  formatTimestampInBeijingTime,
} from '@/lib/beijing-time'
import { formatBillQuota } from '@/lib/billing-amount'
import dayjs from '@/lib/dayjs'
import { useAuthStore } from '@/stores/auth-store'

import {
  resellerKey,
  resellerRequest,
  type BillingPage,
  type BillingRow,
} from './api'
import { useResellerFilter } from './search'
import { ProcurementSummary, ResellerQueryStatus } from './shared'
import { ResellerUsageFacts } from './usage-facts'

export function ResellerBillingTable({
  procurement = false,
}: {
  procurement?: boolean
}) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const refundActivityLabel = `${t('Post-settlement refunds')} / ${t('Reservation released')}`
  const userID = useAuthStore((s) => s.auth.user?.id)
  const endpoint = procurement
    ? '/api/reseller/self/procurement/events'
    : '/api/reseller/self/billing'
  const [requestID, setRequestID] = useResellerFilter<string>('request_id', '')
  const [model, setModel] = useResellerFilter<string>('model', '')
  const [kind, setKind] = useResellerFilter<string>('kind', '')
  const [posting, setPosting] = useResellerFilter<string>('posting', '')
  const [customer, setCustomer] = useResellerFilter<string>('customer', '')
  const [startDay, setStartDay] = useResellerFilter<string>('start_date', '')
  const [endDay, setEndDay] = useResellerFilter<string>('end_date', '')
  const [after, setAfter] = useResellerFilter<number>('after', 0)
  const [projectionRevision, setProjectionRevision] = useResellerFilter<
    number | undefined
  >('projection_revision', undefined)
  const [cutoff, setCutoff] = useResellerFilter(
    'cutoff',
    Math.floor(Date.now() / 1000) + 1
  )
  const params = new URLSearchParams({
    customer_id: String(Number(customer) || 0),
    posting,
    from: String(
      startDay ? (beijingDateBoundaryToUnix(startDay, false) ?? 0) : 0
    ),
    model,
    request_id: requestID,
    kind,
    after: String(after),
    until: String(
      endDay
        ? Math.min(
            cutoff,
            (beijingDateBoundaryToUnix(endDay, true) ?? cutoff) + 1
          )
        : cutoff
    ),
  })
  if (projectionRevision !== undefined) {
    params.set('projection_revision', String(projectionRevision))
  }
  const query = useQuery({
    meta: { errorToast: false },
    queryKey: resellerKey(userID, 'billing', procurement, params.toString()),
    refetchInterval:
      after === 0 && !endDay && projectionRevision === undefined ? 5000 : false,
    refetchIntervalInBackground: false,
    queryFn: () => {
      const liveParams = new URLSearchParams(params)
      if (after === 0 && !endDay && projectionRevision === undefined) {
        liveParams.set('until', String(Math.floor(Date.now() / 1000) + 1))
      }
      return resellerRequest<BillingPage>(`${endpoint}?${liveParams}`)
    },
  })
  const exportParams = new URLSearchParams(params)
  exportParams.set('after', '0')
  if (query.data) {
    exportParams.set(
      'projection_revision',
      String(query.data.projection_revision)
    )
    exportParams.set('until', String(query.data.until))
  }
  const summary = query.data?.discount_summary
  const money = (value: number) => formatBillQuota(value, locale)
  const totals: [string, number][] = []
  if (summary && !summary.customer_discount.unknown_scope) {
    if (procurement) {
      totals.push(
        [t('Settlement amount'), summary.procurement_spend ?? 0],
        [t('Settlement refund amount'), summary.procurement_return ?? 0],
        [t('Net settlement amount'), summary.procurement]
      )
    }
    totals.push(
      [t('Confirmed consumption'), summary.confirmed],
      [t('Post-settlement refunds'), summary.refund],
      [t('Net consumption'), summary.net]
    )
  }
  const procurementColumns: StaticDataTableColumn<BillingRow>[] = [
    {
      id: 'procurement',
      header: t('Settlement amount'),
      cell: (row) => (
        <BillingProcurementMovement
          kind={row.activity_kind}
          value={row.spend_delta}
          format={money}
        />
      ),
    },
    {
      id: 'procurement-discount',
      header: t('Settlement discount amount'),
      cell: (row) => (
        <BillingDiscountDetail
          procurement
          kind={row.activity_kind}
          status={row.pricing_status}
          price={row.procurement_pricing}
          format={(value) => formatBillQuota(value, locale)}
        />
      ),
    },
    {
      id: 'margin',
      header: t('Billing difference'),
      cell: (row) =>
        row.activity_kind === 'reserve' ||
        row.activity_kind === 'release' ||
        row.margin == null
          ? '—'
          : money(row.margin),
    },
  ]
  return (
    <div className='space-y-2'>
      <p className='text-muted-foreground text-xs'>
        <BillingAmountBasis />
      </p>
      {procurement && query.data && (
        <ProcurementSummary account={query.data.account} compact />
      )}
      {summary ? (
        <dl className='grid grid-cols-2 gap-2 rounded-lg border px-3 py-2 text-sm md:grid-cols-4'>
          {totals.map(([label, value]) => (
            <div key={label}>
              <dt className='text-muted-foreground'>{label}</dt>
              <dd className='font-semibold tabular-nums'>{money(value)}</dd>
            </div>
          ))}
          {procurement ? (
            <div>
              <dt className='text-muted-foreground'>
                {t('Settlement discount amount')}
              </dt>
              <dd>
                <BillingDiscountTotal
                  procurement
                  coverage={summary.procurement_discount}
                  format={money}
                />
              </dd>
            </div>
          ) : null}
          {procurement && totals.length > 0 ? (
            <div>
              <dt className='text-muted-foreground'>
                {t('Billing difference')}
              </dt>
              <dd className='font-semibold tabular-nums'>
                {money(summary.net - summary.procurement)}
              </dd>
            </div>
          ) : null}
          <div>
            <dt className='text-muted-foreground'>
              {t('Customer discount amount')}
            </dt>
            <dd>
              <BillingDiscountTotal
                coverage={summary.customer_discount}
                format={money}
              />
            </dd>
          </div>
        </dl>
      ) : null}
      <BillingFilterPanel
        dateRange={
          startDay || endDay
            ? `${startDay || '—'} – ${endDay || '—'}`
            : undefined
        }
        activeCount={
          [customer, posting, requestID, model, kind].filter(Boolean).length
        }
        actions={
          <>
            <Button
              variant='outline'
              onClick={() => {
                setAfter(0)
                setProjectionRevision(undefined)
                setCutoff(Math.floor(Date.now() / 1000) + 1)
              }}
            >
              {t('Refresh')}
            </Button>
            <BillingExportButton
              disabled={query.isPending || query.isError}
              report={
                query.data
                  ? {
                      title: t('Export bill'),
                      pinned: true,
                      file: procurement
                        ? t('Settlement details')
                        : t('Transaction details'),
                      range: startDay
                        ? `${startDay} – ${endDay || formatTimestampInBeijingTime(query.data.until - 1)}`
                        : t('All activity through {{cutoff}}', {
                            cutoff: formatTimestampInBeijingTime(
                              query.data.until - 1
                            ),
                          }),
                      cutoff: formatTimestampInBeijingTime(
                        query.data.until - 1
                      ),
                      filters: [
                        customer && `#${customer}`,
                        model,
                        requestID,
                        {
                          reserve: t('Processing'),
                          settle: t('Settled'),
                          refund: refundActivityLabel,
                        }[kind],
                        posting &&
                          (posting === 'posted'
                            ? t('Posted')
                            : t('Pending posting')),
                      ]
                        .filter(Boolean)
                        .join(' · '),
                      url: `${endpoint}/export?${exportParams}`,
                      files: [
                        {
                          file: procurement
                            ? t('Settlement details')
                            : t('Transaction details'),
                          url: `${endpoint}/export?${exportParams}`,
                        },
                        {
                          file: procurement
                            ? t('Settlement summary')
                            : t('Customer bill summary'),
                          url: `${endpoint}/export?${exportParams}&file=summary`,
                        },
                      ],
                      refresh: () => {
                        void query.refetch()
                      },
                    }
                  : undefined
              }
            />
          </>
        }
      >
        <div className='grid items-end gap-2 sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-4'>
          <div className='min-w-0 space-y-1'>
            <Label htmlFor='billing-customer'>{t('Customer ID')}</Label>
            <Input
              id='billing-customer'
              type='number'
              min='1'
              value={customer}
              onChange={(event) => {
                setCustomer(event.target.value)
                setAfter(0)
                setProjectionRevision(undefined)
              }}
            />
          </div>
          <div className='min-w-0 space-y-1'>
            <Label>{t('Start date (Beijing)')}</Label>
            <DatePicker
              placeholder={t('Start date (Beijing)')}
              selected={startDay ? dayjs(startDay).toDate() : undefined}
              onSelect={(date) => {
                setStartDay(date ? dayjs(date).format('YYYY-MM-DD') : '')
                setAfter(0)
                setProjectionRevision(undefined)
              }}
            />
          </div>
          <div className='min-w-0 space-y-1'>
            <Label>{t('End date (Beijing)')}</Label>
            <DatePicker
              placeholder={t('End date (Beijing)')}
              selected={endDay ? dayjs(endDay).toDate() : undefined}
              onSelect={(date) => {
                setEndDay(date ? dayjs(date).format('YYYY-MM-DD') : '')
                setAfter(0)
                setProjectionRevision(undefined)
              }}
            />
          </div>
          <div className='min-w-0 space-y-1'>
            <Label htmlFor='billing-posting'>{t('Posting status')}</Label>
            <NativeSelect
              className='w-full'
              id='billing-posting'
              value={posting}
              onChange={(event) => {
                setPosting(event.target.value)
                setAfter(0)
                setProjectionRevision(undefined)
              }}
            >
              <option value=''>{t('All')}</option>
              <option value='pending'>{t('Pending posting')}</option>
              <option value='posted'>{t('Posted')}</option>
            </NativeSelect>
          </div>
          <div className='min-w-0 space-y-1'>
            <Label htmlFor='billing-request'>{t('Request ID')}</Label>
            <Input
              id='billing-request'
              value={requestID}
              maxLength={64}
              onChange={(event) => {
                setRequestID(event.target.value)
                setAfter(0)
                setProjectionRevision(undefined)
              }}
            />
          </div>
          <div className='min-w-0 space-y-1'>
            <Label htmlFor='billing-model'>{t('Model')}</Label>
            <Input
              id='billing-model'
              value={model}
              onChange={(event) => {
                setModel(event.target.value)
                setAfter(0)
                setProjectionRevision(undefined)
              }}
            />
          </div>
          <div className='min-w-0 space-y-1'>
            <Label htmlFor='billing-kind'>{t('Business status')}</Label>
            <NativeSelect
              className='w-full'
              id='billing-kind'
              value={kind}
              onChange={(event) => {
                setKind(event.target.value)
                setAfter(0)
                setProjectionRevision(undefined)
              }}
            >
              <option value=''>{t('All')}</option>
              <option value='reserve'>{t('Processing')}</option>
              <option value='settle'>{t('Settled')}</option>
              <option value='refund'>{refundActivityLabel}</option>
            </NativeSelect>
          </div>
        </div>
      </BillingFilterPanel>
      <ResellerQueryStatus
        pending={query.isPending}
        error={query.isError}
        retry={() => void query.refetch()}
      />
      {query.data && (
        <StaticDataTable
          data={query.data.items}
          getRowKey={(row) => row.id}
          emptyContent={t('No results')}
          columns={[
            {
              id: 'customer',
              header: t('Customer'),
              cell: (row) =>
                procurement ? (
                  String(row.customer_id)
                ) : (
                  <Link
                    className='text-primary underline-offset-4 hover:underline'
                    to='/reseller/customers/$id'
                    params={{ id: String(row.customer_id) }}
                  >
                    {row.customer_id}
                  </Link>
                ),
            },
            {
              id: 'model',
              header: t('Model'),
              cell: (row) => (
                <span className='block max-w-44 min-w-28 wrap-anywhere whitespace-normal'>
                  {row.model}
                </span>
              ),
            },
            ...(procurement ? procurementColumns : []),
            {
              id: 'usage',
              header: t('Usage'),
              cell: (row) => <ResellerUsageFacts usage={row.usage} />,
            },
            {
              id: 'customer-discount',
              header: t('Customer discount amount'),
              cell: (row) => (
                <BillingDiscountDetail
                  kind={row.activity_kind}
                  status={row.pricing_status}
                  price={row.pricing}
                  format={(value) => formatBillQuota(value, locale)}
                />
              ),
            },
            {
              id: 'customer-charge',
              header: t('Customer amount'),
              cell: (row) => {
                if (row.activity_kind === 'reserve') {
                  return t('Pending settlement')
                }
                if (row.activity_kind === 'release') {
                  return '—'
                }
                return money(row.customer_delta)
              },
            },
            ...(!procurement ? procurementColumns : []),
            {
              id: 'channel',
              header: t('Channel ID'),
              cell: (row) => String(row.channel_id),
            },
            {
              id: 'business',
              header: t('Transaction type'),
              cell: (row) =>
                ({
                  reserve: t('Pending settlement'),
                  settle: t('Consumption'),
                  refund: t('Refund'),
                  release: t('Reservation released'),
                })[row.activity_kind],
            },
            {
              id: 'posting',
              header: t('Posting status'),
              cell: (row) =>
                row.processed_at ? t('Posted') : t('Pending posting'),
            },
            ...(procurement
              ? [
                  {
                    id: 'reservation',
                    header: t('Reservation change'),
                    cell: (row: BillingRow) => money(row.reserve_delta),
                  },
                ]
              : []),
            {
              id: 'request',
              header: t('Request ID'),
              cell: (row) => (
                <span className='block max-w-44 min-w-28 wrap-anywhere whitespace-normal'>
                  {row.request_id}
                </span>
              ),
            },
            {
              id: 'operation',
              header: t('Operation ID'),
              cell: (row) => (
                <span className='block max-w-44 min-w-28 wrap-anywhere whitespace-normal'>
                  {row.operation_id || '—'}
                </span>
              ),
            },
            {
              id: 'refund',
              header: t('Refund number'),
              cell: (row) => row.refund_number || '—',
            },
            {
              id: 'original',
              header: t('Original operation'),
              cell: (row) => (
                <span className='block max-w-44 min-w-28 wrap-anywhere whitespace-normal'>
                  {row.original_operation_id || '—'}
                </span>
              ),
            },
            {
              id: 'time',
              header: t('Business time (Beijing time)'),
              cell: (row) => formatTimestampInBeijingTime(row.occurred_at),
            },
            {
              id: 'posting-time',
              header: t('Posting time (Beijing time)'),
              cell: (row) =>
                row.processed_at
                  ? formatTimestampInBeijingTime(row.processed_at)
                  : '—',
            },
          ]}
        />
      )}
      <div className='flex gap-2'>
        <Button
          variant='outline'
          disabled={after === 0}
          onClick={() => {
            setAfter(0)
            setProjectionRevision(undefined)
          }}
        >
          {t('First page')}
        </Button>
        <Button
          variant='outline'
          disabled={!query.data?.next_cursor}
          onClick={() => {
            setProjectionRevision(query.data?.projection_revision)
            setCutoff(query.data?.until ?? cutoff)
            setAfter(query.data?.next_cursor ?? 0)
          }}
        >
          {t('Next page')}
        </Button>
      </div>
    </div>
  )
}

export function ResellerBillingPage() {
  const { t } = useTranslation()
  const [confirmed, setConfirmed] = useState(false)
  return (
    <SectionPageLayout>
      <SectionPageLayout.Title>{t('Customer billing')}</SectionPageLayout.Title>
      <SectionPageLayout.Actions>
        <Button variant='outline' onClick={() => setConfirmed(!confirmed)}>
          {confirmed
            ? t('Recorded transaction activity')
            : t('Confirmed billing statement')}
        </Button>
      </SectionPageLayout.Actions>
      <SectionPageLayout.Content>
        {confirmed ? (
          <BillingStatement view='agent' />
        ) : (
          <ResellerBillingTable />
        )}
      </SectionPageLayout.Content>
    </SectionPageLayout>
  )
}
