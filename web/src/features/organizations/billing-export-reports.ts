import {
  formatBeijingDateRange,
  formatTimestampInBeijingTime,
} from '@/lib/beijing-time'

import { formatLogPeriod } from './log-period'
import type { OrganizationUsageParams } from './types'

export function organizationUsageExportScope(
  params: OrganizationUsageParams,
  start: number,
  end: number,
  mode: 'billing' | 'logs' = 'billing'
) {
  return {
    range:
      mode === 'logs'
        ? formatLogPeriod(start, end, true)
        : formatBeijingDateRange(start, end),
    cutoff:
      mode === 'billing' ? formatTimestampInBeijingTime(end - 1) : undefined,
    filters: [
      params.user_id && `#${params.user_id}`,
      params.model_name,
      params.channel && `#${params.channel}`,
    ]
      .filter(Boolean)
      .join(' · '),
  }
}
