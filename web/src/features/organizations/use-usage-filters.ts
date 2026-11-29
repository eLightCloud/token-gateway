import { useMemo, useState } from 'react'

import { useBillingDateRange } from '@/components/billing/use-billing-date-range'
import {
  beijingDateEndExclusiveToUnix,
  beijingDateStartToUnix,
} from '@/lib/beijing-time'

import type { OrganizationUsageParams } from './types'

export function useUsageFilters(initialRange?: {
  startDate: string
  endDate: string
}) {
  const dateRange = useBillingDateRange({ initialRange })
  const { startDate, endDate } = dateRange
  const [userId, setUserId] = useState('')
  const [modelName, setModelName] = useState('')
  const [channelId, setChannelId] = useState('')

  const params = useMemo<OrganizationUsageParams>(
    () => ({
      start_timestamp: beijingDateStartToUnix(startDate),
      end_timestamp: beijingDateEndExclusiveToUnix(endDate),
      user_id: userId ? Number(userId) : undefined,
      model_name: modelName || undefined,
      channel: channelId ? Number(channelId) : undefined,
    }),
    [channelId, endDate, modelName, startDate, userId]
  )

  return {
    ...dateRange,
    userId,
    setUserId,
    modelName,
    setModelName,
    channelId,
    setChannelId,
    params,
  }
}
