import { useId } from 'react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import {
  beijingDateBoundaryToUnix,
  formatBeijingDateRange,
  getBeijingMonthDateRange,
  getBeijingMonthUnixRange,
  unixTimestampToBeijingDateInput,
} from '@/lib/beijing-time'

export function BillMonthPicker(props: {
  from: number
  until: number
  onChange: (from: number, until: number) => void
}) {
  const { t } = useTranslation()
  const id = useId()
  const current = getBeijingMonthDateRange().effectiveMonth
  const previous = getBeijingMonthDateRange(Date.now(), -1).effectiveMonth
  const selected = unixTimestampToBeijingDateInput(props.from).slice(0, 7)
  const first = unixTimestampToBeijingDateInput(props.from)
    .slice(5)
    .replace('-', '/')
  const last = unixTimestampToBeijingDateInput(props.until - 1)
    .slice(5)
    .replace('-', '/')

  function selectMonth(value: string) {
    if (!/^\d{4}-\d{2}$/.test(value) || value > current) return
    const start = beijingDateBoundaryToUnix(`${value}-01`, false)
    if (start === undefined || start <= 0) return
    const range = getBeijingMonthUnixRange(start * 1000)
    props.onChange(range.startTimestamp, range.endTimestamp + 1)
  }

  return (
    <div className='flex flex-wrap items-center gap-2'>
      <div className='flex items-center gap-2'>
        <Label htmlFor={id}>{t('Billing period')}</Label>
        <Input
          id={id}
          type='month'
          className='w-40'
          max={current}
          value={selected}
          onChange={(event) => selectMonth(event.target.value)}
        />
      </div>
      <div className='flex max-w-full items-center gap-2'>
        <Button
          type='button'
          size='sm'
          variant={selected === current ? 'secondary' : 'outline'}
          aria-pressed={selected === current}
          onClick={() => selectMonth(current)}
        >
          {t('Current month')}
        </Button>
        <Button
          type='button'
          size='sm'
          variant={selected === previous ? 'secondary' : 'outline'}
          aria-pressed={selected === previous}
          onClick={() => selectMonth(previous)}
        >
          {t('Previous month')}
        </Button>
        <span
          className='text-muted-foreground text-xs tabular-nums'
          title={formatBeijingDateRange(props.from, props.until)}
        >
          {first === last ? first : `${first}–${last}`} · {t('Beijing Time')} ·
          USD
        </span>
      </div>
    </div>
  )
}
