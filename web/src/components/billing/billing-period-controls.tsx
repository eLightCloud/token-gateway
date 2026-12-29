import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import {
  beijingDateBoundaryToUnix,
  getBeijingMonthDateRange,
  unixTimestampToBeijingDateInput,
} from '@/lib/beijing-time'
import { cn } from '@/lib/utils'

import { BillingDateRangeFields } from './billing-date-range-fields'
import type { BillingDateRange } from './use-billing-date-range'
import type { BillingMinuteRange } from './use-billing-minute-range'

type PeriodMode = 'month' | 'day' | 'custom'
type Range = { startDate: string; endDate: string }

export function BeijingReportDayFields(props: {
  day: string
  latest: string
  onDay: (day: string) => void
}) {
  const { t } = useTranslation()
  const shift = (day: string, delta: number) => {
    const start = beijingDateBoundaryToUnix(day, false)
    return start === undefined
      ? ''
      : unixTimestampToBeijingDateInput(start + delta * 86400)
  }
  return (
    <div className='flex flex-wrap items-center gap-2'>
      <Button
        variant='outline'
        size='sm'
        onClick={() => props.onDay(shift(props.day, -1))}
      >
        {t('Previous day')}
      </Button>
      <Input
        type='date'
        className='w-36'
        aria-label={t('Billing date (Beijing time)')}
        value={props.day}
        max={props.latest}
        onChange={(event) => props.onDay(event.target.value)}
      />
      <Button
        variant='outline'
        size='sm'
        disabled={!props.day || props.day >= props.latest}
        onClick={() => props.onDay(shift(props.day, 1))}
      >
        {t('Next day')}
      </Button>
      <Button
        variant='outline'
        size='sm'
        onClick={() => props.onDay(shift(props.latest, -1))}
      >
        {t('Yesterday')}
      </Button>
    </div>
  )
}

export function BillingPeriodControls(props: {
  range: BillingDateRange
  timeRange?: BillingMinuteRange
  currentMonth: Range
  compact?: boolean
}) {
  const { t } = useTranslation()
  const [mode, setMode] = useState<PeriodMode>(() => {
    if (props.timeRange && !props.timeRange.fullDays) return 'custom'
    if (
      props.range.startDate === props.currentMonth.startDate &&
      props.range.endDate === props.currentMonth.endDate
    ) {
      return 'month'
    }
    const start = beijingDateBoundaryToUnix(props.range.startDate, false)
    if (start === undefined) return 'custom'
    const month = getBeijingMonthDateRange(start * 1000)
    return props.range.startDate === month.startDate &&
      props.range.endDate === month.endDate
      ? 'month'
      : 'custom'
  })
  const [selectedDay, setSelectedDay] = useState('')
  function select(range: Range) {
    props.timeRange?.reset()
    props.range.setStartDate(range.startDate)
    props.range.setEndDate(range.endDate)
  }
  function day(date: string) {
    setSelectedDay(date)
    select({ startDate: date, endDate: date })
  }
  function choose(next: PeriodMode) {
    setMode(next)
    if (next === 'month') select(props.currentMonth)
    if (next === 'day') {
      day(
        selectedDay ||
          unixTimestampToBeijingDateInput(Date.now() / 1000 - 86400)
      )
    }
  }
  let customLayout = props.compact
    ? 'grid w-full grid-cols-1 gap-2 min-[360px]:grid-cols-2 sm:flex sm:w-auto sm:flex-wrap'
    : 'grid w-full grid-cols-1 gap-2 min-[360px]:grid-cols-2 sm:w-auto sm:grid-cols-[repeat(2,minmax(0,12rem))]'
  if (props.timeRange) {
    customLayout =
      'grid w-full max-w-80 min-w-0 grid-cols-1 gap-2 @min-[19rem]/period:grid-cols-[1.25fr_1fr] @min-[40rem]/period:max-w-[40rem] @min-[40rem]/period:grid-cols-[repeat(2,1.25fr_1fr)]'
  }
  return (
    <div
      className={cn(
        'col-span-full flex w-full flex-wrap items-center gap-2',
        props.timeRange && '@container/period'
      )}
    >
      <div
        className='inline-flex max-w-full flex-wrap rounded-lg border p-0.5'
        role='group'
        aria-label={t('Period mode')}
      >
        {(
          [
            ['month', t('By month')],
            ['day', t('By day')],
            ['custom', t('Custom')],
          ] as const
        ).map(([key, text]) => (
          <Button
            key={key}
            size='sm'
            variant={mode === key ? 'secondary' : 'ghost'}
            aria-pressed={mode === key}
            onClick={() => choose(key)}
          >
            {text}
          </Button>
        ))}
      </div>
      {mode === 'day' && (
        <BeijingReportDayFields
          day={props.range.startDate}
          latest={props.range.latestDate}
          onDay={day}
        />
      )}
      {mode === 'custom' && (
        <BillingDateRangeFields
          compact={props.compact}
          range={props.range}
          timeRange={props.timeRange}
          className={customLayout}
        />
      )}
      {mode === 'month' && (
        <div className='flex flex-wrap gap-2'>
          <Input
            type='month'
            className='h-8 w-40'
            aria-label={t('Month (Beijing time)')}
            max={props.range.latestDate.slice(0, 7)}
            value={props.range.startDate.slice(0, 7)}
            onChange={(event) => {
              const month = event.target.value
              if (
                !/^\d{4}-\d{2}$/.test(month) ||
                month > props.range.latestDate.slice(0, 7)
              ) {
                return
              }
              const start = beijingDateBoundaryToUnix(`${month}-01`, false)
              if (start === undefined) return
              select(
                month === props.range.latestDate.slice(0, 7)
                  ? props.currentMonth
                  : getBeijingMonthDateRange(start * 1000)
              )
            }}
          />

          <Button
            size='sm'
            variant='outline'
            onClick={() => select(props.currentMonth)}
          >
            {t('Current month')}
          </Button>
          <Button
            size='sm'
            variant='outline'
            onClick={() => select(getBeijingMonthDateRange(Date.now(), -1))}
          >
            {t('Previous month')}
          </Button>
        </div>
      )}
    </div>
  )
}
