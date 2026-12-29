import { useId } from 'react'
import { useTranslation } from 'react-i18next'

import { Field, FieldLabel } from '@/components/ui/field'
import { Input } from '@/components/ui/input'

import type { BillingMinuteRange } from './use-billing-minute-range'

export function BillingTimeField(props: {
  boundary: 'start' | 'end'
  range: BillingMinuteRange
  disabled: boolean
  errorId?: string
}) {
  const { t } = useTranslation()
  const id = useId()
  const start = props.boundary === 'start'
  const time = start ? props.range.startTime : props.range.endTime
  const setTime = start ? props.range.setStartTime : props.range.setEndTime
  const timestamp = start
    ? props.range.startTimestamp
    : props.range.endTimestamp
  const invalid =
    !props.disabled &&
    Boolean(props.errorId) &&
    (timestamp === undefined ||
      props.range.error === 'reversed' ||
      (start && props.range.error === 'future'))
  return (
    <Field
      className='min-w-0 gap-1'
      data-invalid={invalid}
      data-disabled={props.disabled}
    >
      <FieldLabel htmlFor={id} className='text-muted-foreground text-xs'>
        {start ? t('Start Time') : t('End Time')}
        <span className='sr-only'> ({t('Beijing Time')})</span>
      </FieldLabel>
      <Input
        id={id}
        type='time'
        step={60}
        value={props.disabled ? '' : time}
        disabled={props.disabled}
        aria-invalid={invalid}
        aria-describedby={invalid ? props.errorId : undefined}
        onChange={(event) => setTime(event.target.value)}
      />
    </Field>
  )
}
