import { formatChartTime, type TimeGranularity } from '@/lib/time'

import type { QuotaDataItem } from '../types'

export function requestPoints(
  data: QuotaDataItem[],
  granularity: TimeGranularity
) {
  const buckets = new Map<number, number>()
  for (const item of data) {
    const date = new Date(item.created_at * 1000)
    if (granularity === 'hour') date.setMinutes(0, 0, 0)
    else {
      date.setHours(0, 0, 0, 0)
      if (granularity === 'week') {
        date.setDate(date.getDate() - ((date.getDay() + 6) % 7))
      }
    }
    const ts = date.getTime() / 1000
    buckets.set(ts, (buckets.get(ts) ?? 0) + (item.count ?? 0))
  }
  return [...buckets]
    .sort(([a], [b]) => a - b)
    .map(([ts, count]) => ({
      ts,
      time: formatChartTime(ts, granularity),
      count,
    }))
}
