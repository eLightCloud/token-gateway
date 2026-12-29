/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/
import { useId } from 'react'
import { useTranslation } from 'react-i18next'

import {
  Field,
  FieldError,
  FieldGroup,
  FieldLabel,
} from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import { cn } from '@/lib/utils'

import { BillingTimeField } from './billing-time-field'
import type { BillingDateRange } from './use-billing-date-range'
import type { BillingMinuteRange } from './use-billing-minute-range'

export function BillingDateRangeFields(props: {
  range: BillingDateRange
  timeRange?: BillingMinuteRange
  onChange?: () => void
  className?: string
  compact?: boolean
}) {
  const { t } = useTranslation()
  const id = useId()
  const errorId = `${id}-error`
  let error: string | undefined
  if (props.range.dateRangeError === 'invalid') {
    error = t('Please enter a valid date')
  } else if (props.range.dateRangeError === 'reversed') {
    error = t('Start date cannot be after end date')
  } else if (props.range.dateRangeError === 'future') {
    error = t('Dates cannot be in the future')
  } else if (props.timeRange?.error === 'invalid') {
    error = t('Please enter a valid time')
  } else if (props.timeRange?.error === 'reversed') {
    error = t('Start time cannot be after end time')
  } else if (props.timeRange?.error === 'future') {
    error = t('Start time cannot be in the future')
  }
  const timeErrorId = !props.range.dateRangeError && error ? errorId : undefined
  const startMax =
    props.range.endDate && props.range.endDate < props.range.latestDate
      ? props.range.endDate
      : props.range.latestDate
  const orientation = props.compact ? 'horizontal' : 'vertical'
  const fieldClassName = cn(
    'gap-1',
    props.compact &&
      'min-w-0 max-sm:flex-col max-sm:items-start sm:w-auto sm:gap-2'
  )
  const labelClassName = cn(
    'text-muted-foreground text-xs',
    props.compact && 'whitespace-nowrap'
  )
  const inputClassName = props.compact ? 'sm:w-36 sm:shrink-0' : undefined
  const timezone = props.compact ? '' : ` (${t('Beijing Time')})`

  return (
    <FieldGroup
      className={cn(
        'contents',
        (props.compact || props.timeRange) && '[container-type:normal]',
        props.className
      )}
    >
      <Field
        orientation={orientation}
        className={fieldClassName}
        data-invalid={!props.range.isDateRangeValid}
      >
        <FieldLabel htmlFor={`${id}-start`} className={labelClassName}>
          {t('Start date')}
          {timezone}
        </FieldLabel>
        <Input
          id={`${id}-start`}
          className={inputClassName}
          type='date'
          value={props.range.startDate}
          max={startMax}
          aria-invalid={!props.range.isDateRangeValid}
          aria-describedby={props.range.dateRangeError ? errorId : undefined}
          onChange={(event) => {
            props.range.setStartDate(event.target.value)
            if (!event.target.value) props.timeRange?.setStartTime('00:00')
            props.onChange?.()
          }}
        />
      </Field>
      {props.timeRange && (
        <BillingTimeField
          boundary='start'
          range={props.timeRange}
          disabled={!props.range.startDate}
          errorId={timeErrorId}
        />
      )}
      <Field
        orientation={orientation}
        className={fieldClassName}
        data-invalid={!props.range.isDateRangeValid}
      >
        <FieldLabel htmlFor={`${id}-end`} className={labelClassName}>
          {t('End date')}
          {timezone}
        </FieldLabel>
        <Input
          id={`${id}-end`}
          className={inputClassName}
          type='date'
          value={props.range.endDate}
          min={props.range.startDate || undefined}
          max={props.range.latestDate}
          aria-invalid={!props.range.isDateRangeValid}
          aria-describedby={props.range.dateRangeError ? errorId : undefined}
          onChange={(event) => {
            props.range.setEndDate(event.target.value)
            if (!event.target.value) props.timeRange?.setEndTime('23:59')
            props.onChange?.()
          }}
        />
      </Field>
      {props.timeRange && (
        <BillingTimeField
          boundary='end'
          range={props.timeRange}
          disabled={!props.range.endDate}
          errorId={timeErrorId}
        />
      )}
      <FieldError id={errorId} className='order-last col-span-full basis-full'>
        {error}
      </FieldError>
    </FieldGroup>
  )
}
