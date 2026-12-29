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
import { useId, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { ConfirmDialog } from '@/components/confirm-dialog'
import { Field, FieldLabel, FieldTitle } from '@/components/ui/field'
import { RadioGroup, RadioGroupItem } from '@/components/ui/radio-group'

import type { PricingMode } from './api'

export function PricingModeSelector(props: {
  mode: PricingMode
  disabled: boolean
  dirty: boolean
  onChange: (mode: PricingMode) => void
}) {
  const id = useId()
  const { t } = useTranslation()
  const [pending, setPending] = useState<PricingMode | null>(null)
  return (
    <>
      <div className='flex flex-wrap items-center gap-x-5 gap-y-2'>
        <FieldTitle id={id}>{t('Pricing mode')}</FieldTitle>
        <RadioGroup
          aria-labelledby={id}
          className='flex w-auto flex-wrap gap-x-5'
          value={props.mode}
          disabled={props.disabled}
          onValueChange={(value, details) => {
            if (value !== 'channels' && value !== 'discounts') return
            if (value === props.mode) return
            details.cancel()
            setPending(value)
          }}
        >
          <Field orientation='horizontal' className='w-auto'>
            <RadioGroupItem id={`${id}-selected`} value='channels' />
            <FieldLabel htmlFor={`${id}-selected`}>
              {t('Selected channels')}
            </FieldLabel>
          </Field>
          <Field orientation='horizontal' className='w-auto'>
            <RadioGroupItem id={`${id}-all`} value='discounts' />
            <FieldLabel htmlFor={`${id}-all`}>{t('All channels')}</FieldLabel>
          </Field>
        </RadioGroup>
      </div>
      <p className='text-muted-foreground text-sm'>
        {props.mode === 'discounts'
          ? t(
              'All available channels are included by default. A block by the user or organization always takes priority. Personal rules override organization discounts and exclusions. Excluded channels use the original price.'
            )
          : t(
              'Each model can only use the channels selected in its rule. A personal selection cannot override an organization block.'
            )}{' '}
        {t('Only the saved mode is active. Rules in the other mode are kept.')}
      </p>
      <ConfirmDialog
        open={pending !== null}
        onOpenChange={(open) => {
          if (!open) setPending(null)
        }}
        title={
          pending === 'discounts'
            ? t('Switch to all channels?')
            : t('Switch to selected channels?')
        }
        desc={
          <div className='flex flex-col gap-2'>
            <p>
              {t(
                'Only one pricing mode can be active. Billing uses the saved mode. Rules in the other mode are kept but inactive.'
              )}
            </p>
            {props.dirty && (
              <p className='text-destructive'>
                {t('Switching modes discards unsaved changes to these rules.')}
              </p>
            )}
          </div>
        }
        confirmText={t('Confirm switch')}
        disabled={props.disabled}
        handleConfirm={() => {
          if (pending) props.onChange(pending)
          setPending(null)
        }}
      />
    </>
  )
}
