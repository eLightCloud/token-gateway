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
import { useContext } from 'react'
import { useTranslation } from 'react-i18next'

import { ErrorState } from '@/components/error-state'
import { LoadingState } from '@/components/loading-state'
import { toIntlLocale } from '@/i18n/languages'
import { api } from '@/lib/api'
import { formatBillQuota } from '@/lib/billing-amount'
import { formatBillingCurrencyFromUSD } from '@/lib/currency'
import {
  formatLogQuota,
  formatNumber,
  formatTimestampToDate,
} from '@/lib/format'
import { ROLE } from '@/lib/roles'
import { requireServerSuccess } from '@/lib/server-error-message'
import { useAuthStore } from '@/stores/auth-store'

import { LOG_TYPE_ENUM } from '../../constants'
import { formatUsageRowQuota, usageSplitReason } from '../../lib/seedance-usage'
import { UsageLogSnapshot } from '../../lib/usage-log-snapshot'
import { DetailRow, DetailSection } from './log-detail-layout'

type VideoBill = {
  task_id: string
  billing_status:
    | 'processing'
    | 'settling'
    | 'settled'
    | 'refunding'
    | 'refunded'
  final_quota: number | null
  confirmed_at?: number
  receipts?: { time: number; type: number; quota: number }[]
  seconds?: number
  resolution?: string
  fps?: number
  unit_price_usd?: number
  avg_unit_price_usd?: number
  group_ratio?: number
  organization_discount?: number
  admin_info?: {
    stage: string
    attempts: number
    error_code?: string
    generation_usage?: Record<string, number>
  }
  root_info?: {
    usage_split?: {
      total_quota: number
      generation_quota?: number
      tokens: number
      pending_reason?: string
    }
    attempts: {
      number: number
      status: string
      error_code: string
      provider_error_code?: string
      request_id?: string
    }[]
  }
}

const statusLabels = {
  processing: 'Processing',
  settling: 'Settlement pending',
  settled: 'Settled',
  refunding: 'Refund processing',
  refunded: 'Fully refunded',
} as const

export function VideoEnhanceBilling(props: {
  taskId: string
  open: boolean
  isAdmin: boolean
  usageView?: boolean
  listedSplitReason?: string
  formatQuota?: (quota: number) => string
  formatUSD?: (amount: number) => string
}) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const userId = useAuthStore((s) => s.auth.user?.id)
  const role = useAuthStore((s) => s.auth.user?.role)
  const asOf = useContext(UsageLogSnapshot)
  const scope = props.isAdmin ? 'all' : 'self'
  const amount = props.usageView
    ? formatBillQuota
    : (props.formatQuota ?? formatLogQuota)
  const query = useQuery({
    queryKey: [
      'video-enhance-task-bill',
      userId,
      role,
      scope,
      props.usageView,
      asOf,
      props.taskId,
    ],
    enabled: props.open && Boolean(props.taskId),
    queryFn: async () => {
      const params = new URLSearchParams({ view: 'usage', scope })
      if (asOf) params.set('as_of', String(asOf))
      const path = `/api/log/task_billing/${encodeURIComponent(props.taskId)}`
      const response = await api.get<{
        success: boolean
        message?: string
        data: VideoBill
      }>(props.usageView ? `${path}?${params}` : path)
      return requireServerSuccess(response.data).data
    },
    refetchInterval: (query) => {
      const status = query.state.data?.billing_status
      return status === 'settled' || status === 'refunded' ? false : 5000
    },
  })
  if (query.isPending) {
    return <LoadingState message={t('Loading billing details...')} />
  }
  if (!query.data) {
    return (
      <ErrorState
        title={t('Failed to load billing details')}
        onRetry={() => void query.refetch()}
      />
    )
  }
  const bill = query.data
  const unitPrice = bill.avg_unit_price_usd ?? bill.unit_price_usd
  const split =
    props.usageView && role === ROLE.SUPER_ADMIN
      ? bill.root_info?.usage_split
      : undefined
  return (
    <DetailSection label={t('Final video billing')}>
      <DetailRow
        label={t('Billing status')}
        value={t(statusLabels[bill.billing_status])}
      />
      {bill.seconds !== undefined && (
        <DetailRow
          label={t('Billable video duration')}
          value={`${new Intl.NumberFormat(locale, { maximumFractionDigits: 3 }).format(bill.seconds)} ${t('seconds')}`}
        />
      )}
      {bill.resolution && (
        <DetailRow label={t('Output resolution')} value={bill.resolution} />
      )}
      {unitPrice !== undefined && (
        <DetailRow
          label={
            bill.avg_unit_price_usd !== undefined
              ? t('Average order price per second')
              : t('Video unit price')
          }
          value={`${props.formatUSD?.(unitPrice) ?? formatBillingCurrencyFromUSD(unitPrice, { digitsLarge: 6, digitsSmall: 8 })} / ${t('second')}`}
        />
      )}
      {bill.group_ratio !== undefined && (
        <DetailRow
          label={t('Group ratio')}
          value={formatNumber(bill.group_ratio, locale)}
        />
      )}
      {bill.organization_discount !== undefined && (
        <DetailRow
          label={t('Organization discount')}
          value={formatNumber(bill.organization_discount, locale)}
        />
      )}
      {bill.final_quota !== null && (
        <DetailRow
          label={t('Final net consumption')}
          value={amount(bill.final_quota)}
        />
      )}
      {split?.generation_quota != null && (
        <>
          <DetailRow
            label={t('Source video generation')}
            value={formatBillQuota(split.generation_quota, locale)}
          />
          <DetailRow
            label={t('Video enhancement')}
            value={formatUsageRowQuota(
              split.total_quota - split.generation_quota,
              {
                seedance_usage_stage: 'enhancement',
                seedance_total_quota: split.total_quota,
                seedance_generation_quota: split.generation_quota,
              },
              locale
            )}
          />
        </>
      )}
      {split && split.tokens > 0 && (
        <DetailRow
          label={t('Source video tokens')}
          value={formatNumber(split.tokens, locale)}
        />
      )}
      {split?.pending_reason &&
        split.pending_reason !== props.listedSplitReason && (
          <DetailRow
            label={t('Charge split pending review')}
            value={t(usageSplitReason(split.pending_reason))}
          />
        )}
      {props.usageView && bill.confirmed_at != null && (
        <DetailRow
          label={t('Settlement time')}
          value={formatTimestampToDate(bill.confirmed_at)}
        />
      )}
      {props.usageView &&
        bill.receipts?.map((receipt, index) => (
          <DetailRow
            // Identical receipts can share time, type and quota. These rows have no local state.
            // oxlint-disable-next-line react/no-array-index-key
            key={index}
            label={`${t(receipt.type === LOG_TYPE_ENUM.REFUND ? 'Refund' : 'Consumption')} · ${formatTimestampToDate(receipt.time)}`}
            value={amount(
              receipt.type === LOG_TYPE_ENUM.REFUND
                ? -Math.abs(receipt.quota)
                : receipt.quota
            )}
          />
        ))}
      <p className='text-muted-foreground text-xs'>
        {t(
          'Linked entries record reservations, adjustments or refunds for the same task. Each entry amount is not the final task total.'
        )}
      </p>
      {props.isAdmin && bill.admin_info && (
        <>
          <DetailRow
            label={t('Enhancement attempts')}
            value={formatNumber(bill.admin_info.attempts, locale)}
          />
          <DetailRow
            label={t('Processing stage')}
            value={bill.admin_info.stage}
          />
          {bill.admin_info.error_code && (
            <DetailRow
              label={t('Last processing error')}
              value={bill.admin_info.error_code}
              mono
            />
          )}
        </>
      )}
      {props.isAdmin &&
        bill.root_info?.attempts?.map((attempt) => (
          <div key={attempt.number} className='space-y-1'>
            <DetailRow
              label={t('Enhancement attempt {{number}}', {
                number: formatNumber(attempt.number, locale),
              })}
              value={attempt.error_code || attempt.status}
              mono
            />
            {attempt.provider_error_code && (
              <DetailRow
                label={t('Upstream error code')}
                value={attempt.provider_error_code}
                mono
              />
            )}
            {attempt.request_id && (
              <DetailRow
                label={t('Request ID')}
                value={attempt.request_id}
                mono
              />
            )}
          </div>
        ))}
    </DetailSection>
  )
}
