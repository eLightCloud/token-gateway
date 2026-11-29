import {
  formatBeijingDateRange,
  formatTimestampInBeijingTime,
} from '@/lib/beijing-time'

import type { OrganizationUsageParams } from './types'

export function organizationUsageExportScope(
  params: OrganizationUsageParams,
  start: number,
  end: number
) {
  return {
    range: formatBeijingDateRange(start, end),
    cutoff: formatTimestampInBeijingTime(end - 1),
    filters: [
      params.user_id && `#${params.user_id}`,
      params.model_name,
      params.channel && `#${params.channel}`,
    ]
      .filter(Boolean)
      .join(' · '),
  }
}
