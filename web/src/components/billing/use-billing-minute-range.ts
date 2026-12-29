import { useState } from 'react'

import { beijingDateStartToUnix } from '@/lib/beijing-time'

function beijingMinuteStart(date: string, time: string): number | undefined {
  const midnight = beijingDateStartToUnix(date)
  if (midnight === undefined || !/^([01]\d|2[0-3]):[0-5]\d$/.test(time)) {
    return undefined
  }
  const [hours, minutes] = time.split(':').map(Number)
  return midnight + (hours * 60 + minutes) * 60
}

export function useBillingMinuteRange(
  startDate: string,
  endDate: string,
  enabled: boolean
) {
  const [startTime, setStartTime] = useState('00:00')
  const [endTime, setEndTime] = useState('23:59')
  if (!enabled) return undefined

  const start = beijingMinuteStart(startDate, startTime)
  const end = beijingMinuteStart(endDate, endTime)
  let error: 'invalid' | 'reversed' | 'future' | undefined
  if ((startDate && start === undefined) || (endDate && end === undefined)) {
    error = 'invalid'
  } else if (start !== undefined && end !== undefined && start > end) {
    error = 'reversed'
  } else if (start !== undefined && start > Date.now() / 1000) {
    error = 'future'
  }

  return {
    startTime,
    endTime,
    setStartTime,
    setEndTime,
    startTimestamp: start,
    // The range includes the selected end minute. The API excludes its upper bound.
    endTimestamp: end === undefined ? undefined : end + 60,
    error,
    fullDays: startTime === '00:00' && endTime === '23:59',
    reset() {
      setStartTime('00:00')
      setEndTime('23:59')
    },
  }
}

export type BillingMinuteRange = NonNullable<
  ReturnType<typeof useBillingMinuteRange>
>
