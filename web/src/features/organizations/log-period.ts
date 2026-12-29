import {
  beijingDateEndExclusiveToUnix,
  beijingDateStartToUnix,
  formatTimestampInBeijingTime,
  unixTimestampToBeijingDateInput,
} from '@/lib/beijing-time'

import type { OrganizationUsageParams } from './types'

// Model and member options use Beijing calendar days. Splitting a day's logs
// into exports should not create a new usage snapshot for every minute range.
export function usageDirectoryParams(
  params: OrganizationUsageParams
): OrganizationUsageParams {
  const { start_timestamp: start, end_timestamp: end } = params
  return {
    start_timestamp:
      start === undefined
        ? undefined
        : beijingDateStartToUnix(unixTimestampToBeijingDateInput(start)),
    end_timestamp:
      end === undefined
        ? undefined
        : beijingDateEndExclusiveToUnix(
            unixTimestampToBeijingDateInput(end - 1)
          ),
  }
}

export function formatLogPeriod(
  start?: number,
  end?: number,
  includeSeconds = false
): string {
  const length = includeSeconds ? 19 : 16
  const first = start
    ? formatTimestampInBeijingTime(start).slice(0, length)
    : '—'
  const last = end
    ? formatTimestampInBeijingTime(end - 1).slice(0, length)
    : '—'
  return `${first} – ${last}`
}
