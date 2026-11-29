import {
  formatTimestampInBeijingTime,
  unixTimestampToBeijingDateInput,
} from './beijing-time'
import type { OrganizationUsageParams } from './types'

export function organizationReportRange(start: number, end: number) {
  const first = unixTimestampToBeijingDateInput(start)
  const last = unixTimestampToBeijingDateInput(end - 1)
  return first === last ? first : `${first} – ${last}`
}

export function organizationUsageExportScope(
  params: OrganizationUsageParams,
  start: number,
  end: number
) {
  return {
    range: organizationReportRange(start, end),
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
