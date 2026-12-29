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
import { ChevronDown } from 'lucide-react'
import type { UseFormReturn } from 'react-hook-form'
import { useTranslation } from 'react-i18next'

import { MultiSelect, type Option } from '@/components/multi-select'
import { Button } from '@/components/ui/button'
import {
  Collapsible,
  CollapsibleContent,
  CollapsibleTrigger,
} from '@/components/ui/collapsible'
import { Field, FieldLabel } from '@/components/ui/field'
import { toIntlLocale } from '@/i18n/languages'
import { formatNumber } from '@/lib/format'

import type { PricingFamily, PricingRule } from './api'
import type { DiscountChannelIndex } from './lib/discount-channels'
import { familyLabel, type Discounts } from './lib/discounts'

function DiscountTargetPicker(props: {
  id: string
  label: string
  description?: string
  placeholder: string
  options: Option[]
  selected: string[]
  onChange: (next: string[]) => void
}) {
  const { t } = useTranslation()
  const options = props.options.map((option) => option.value)
  const selected = new Set(props.selected)
  const empty = options.length === 0
  return (
    <Field aria-label={props.label} data-disabled={empty}>
      <div className='flex flex-wrap items-center justify-between gap-1'>
        <FieldLabel
          htmlFor={props.id}
          className={
            props.description
              ? 'text-muted-foreground text-xs font-normal'
              : undefined
          }
        >
          {props.description ?? props.label}
        </FieldLabel>
        <div className='flex gap-1'>
          <Button
            type='button'
            size='xs'
            variant='link'
            disabled={empty || options.every((value) => selected.has(value))}
            onClick={() => props.onChange(options)}
          >
            {t('Select all')}
          </Button>
          <Button
            type='button'
            size='xs'
            variant='link'
            disabled={empty}
            onClick={() =>
              props.onChange(options.filter((value) => !selected.has(value)))
            }
          >
            {t('Invert selection')}
          </Button>
        </div>
      </div>
      <MultiSelect
        id={props.id}
        placeholder={props.placeholder}
        options={props.options}
        selected={props.selected}
        onChange={props.onChange}
        disabled={empty}
        searchByLabel
        showTrigger
        maxVisibleChips={3}
      />
    </Field>
  )
}

export function DiscountTargets(props: {
  id: string
  families: PricingFamily[]
  models: string[]
  rules: PricingRule[]
  channels: DiscountChannelIndex
  values: Discounts
  form: UseFormReturn<Discounts>
}) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const active = new Set(
    props.rules
      .filter((rule) => rule.scope === 'family' && !rule.disabled)
      .map((rule) => rule.model)
  )
  const selected = props.values
  const covered = (name: string, families: string[]) => {
    const key = props.channels.familyOf.get(name) ?? name
    return families.includes(key) || active.has(key)
  }
  const available = props.models.filter(
    (name) => !covered(name, selected.families)
  )
  const update = (families: string[], models: string[]) => {
    const options = { shouldDirty: true, shouldValidate: true }
    const exact = models.filter((name) => !covered(name, families))
    const applies = (id: number) =>
      families.some((key) => props.channels.family.get(key)?.has(id)) ||
      exact.some((model) => props.channels.model.get(model)?.has(id))
    props.form.setValue('families', families, options)
    props.form.setValue('models', exact, options)
    props.form.setValue(
      'exclusions',
      selected.exclusions.filter(applies),
      options
    )
    props.form.setValue(
      'originalPrice',
      selected.originalPrice.filter(applies),
      options
    )
  }
  return (
    <>
      <DiscountTargetPicker
        id={`${props.id}-families`}
        label={t('Model families')}
        placeholder={t('Select model families')}
        options={props.families.map((family) => ({
          value: family.key,
          label: familyLabel(family.key, t),
          hint: t('Current models: {{count}}', {
            replace: { count: formatNumber(family.models.length, locale) },
          }),
        }))}
        selected={selected.families}
        onChange={(next) => update(next, selected.models)}
      />
      <Collapsible>
        <CollapsibleTrigger
          render={
            <Button type='button' variant='ghost' size='sm' className='group' />
          }
        >
          {t('Individual models')}
          {selected.models.length > 0 && (
            <span className='text-muted-foreground'>
              {t('Selected {{count}}', {
                replace: {
                  count: formatNumber(selected.models.length, locale),
                },
              })}
            </span>
          )}
          <ChevronDown
            data-icon='inline-end'
            aria-hidden='true'
            className='group-aria-expanded:rotate-180'
          />
        </CollapsibleTrigger>
        <CollapsibleContent className='flex flex-col gap-2 pt-2'>
          <DiscountTargetPicker
            id={`${props.id}-models`}
            label={t('Individual models')}
            description={t(
              'Models covered by selected or active families are already included.'
            )}
            placeholder={t('Select models')}
            options={available.map((model) => ({ label: model, value: model }))}
            selected={selected.models}
            onChange={(next) => update(selected.families, next)}
          />
        </CollapsibleContent>
      </Collapsible>
    </>
  )
}
