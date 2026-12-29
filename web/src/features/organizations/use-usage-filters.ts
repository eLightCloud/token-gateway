import { useMemo, useState } from 'react'

import { useBillingDateRange } from '@/components/billing/use-billing-date-range'
import { useBillingMinuteRange } from '@/components/billing/use-billing-minute-range'
import {
  beijingDateEndExclusiveToUnix,
  beijingDateStartToUnix,
} from '@/lib/beijing-time'

import type { OrganizationUsageParams } from './types'

export function useUsageFilters(
  initialRange?: { startDate: string; endDate: string },
  mode: 'billing' | 'logs' = 'billing'
) {
  const dateRange = useBillingDateRange({ initialRange })
  const { startDate, endDate } = dateRange
  const timeRange = useBillingMinuteRange(startDate, endDate, mode === 'logs')
  const start = timeRange
    ? timeRange.startTimestamp
    : beijingDateStartToUnix(startDate)
  const end = timeRange
    ? timeRange.endTimestamp
    : beijingDateEndExclusiveToUnix(endDate)
  const [userId, setUserId] = useState('')
  const [modelName, setModelName] = useState('')
  const [channelId, setChannelId] = useState('')

  const params = useMemo<OrganizationUsageParams>(
    () => ({
      start_timestamp: start,
      end_timestamp: end,
      user_id: userId ? Number(userId) : undefined,
      model_name: modelName || undefined,
      channel: channelId ? Number(channelId) : undefined,
    }),
    [channelId, end, modelName, start, userId]
  )

  return {
    ...dateRange,
    timeRange,
    isValid: dateRange.isDateRangeValid && !timeRange?.error,
    userId,
    setUserId,
    modelName,
    setModelName,
    channelId,
    setChannelId,
    params,
  }
}
