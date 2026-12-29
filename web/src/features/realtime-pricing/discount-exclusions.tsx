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
import { Controller, type Control } from 'react-hook-form'
import { useTranslation } from 'react-i18next'

import { MultiSelect, type Option } from '@/components/multi-select'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Field, FieldDescription, FieldLabel } from '@/components/ui/field'

import type { PricingWorkspace } from './api'
import type { Discounts } from './lib/discounts'

export function DiscountExclusions(props: {
  id: string
  name: 'exclusions' | 'originalPrice'
  otherSelection: number[]
  control: Control<Discounts>
  candidates: PricingWorkspace['candidates']
  applicable: Set<number>
  models: string[]
  blockedModels?: string[]
  previous?: number[]
}) {
  const { t } = useTranslation()
  const originalPrice = props.name === 'originalPrice'
  const options: Option[] = []
  const models = new Set(props.models)
  const stale = new Set(props.previous)
  const other = new Set(props.otherSelection)
  for (const channel of props.candidates) {
    const applies = props.applicable.has(channel.id)
    if (!applies && !stale.has(channel.id)) continue
    stale.delete(channel.id)
    if (other.has(channel.id)) continue
    const blocked = channel.organization_blocked_models?.filter((name) =>
      models.has(name)
    )
    let hint = applies && channel.status === 1 ? undefined : t('Unavailable')
    if (blocked?.length) {
      hint = t('Blocked by organization for {{models}}', {
        models: blocked.join(', '),
      })
    }
    options.push({
      value: String(channel.id),
      label: `${channel.name} #${channel.id}`.trim(),
      hint,
    })
  }
  for (const id of stale) {
    options.push({ value: String(id), label: `#${id}`, hint: t('Unavailable') })
  }
  return (
    <Field data-disabled={!options.length}>
      <FieldLabel htmlFor={props.id}>
        {originalPrice
          ? t('Channels excluded from discounts')
          : t('Blocked channels')}
      </FieldLabel>
      <Controller
        control={props.control}
        name={props.name}
        render={({ field }) => (
          <MultiSelect
            id={props.id}
            placeholder={
              originalPrice
                ? t('Select channels to exclude')
                : t('Select channels to block')
            }
            aria-describedby={
              props.blockedModels?.length
                ? `${props.id}-hint ${props.id}-warning`
                : `${props.id}-hint`
            }
            options={options}
            selected={field.value.map(String)}
            onChange={(ids) => field.onChange(ids.map(Number))}
            disabled={!options.length}
            searchByLabel
            showTrigger
            maxVisibleChips={3}
          />
        )}
      />
      <FieldDescription id={`${props.id}-hint`}>
        {originalPrice
          ? t(
              'These channels remain available at the original price when this rule applies. Channel blocks always take priority.'
            )
          : t(
              'Leave empty to add no channel blocks. Requests cannot use the blocked channels from either personal or organization rules, even on retries.'
            )}
      </FieldDescription>
      {!!props.blockedModels?.length && (
        <Alert variant='destructive' id={`${props.id}-warning`}>
          <AlertDescription className='max-h-32 overflow-auto break-all'>
            {t(
              'No channels remain for {{models}} after applying the channel blocks. Requests for these models will fail.',
              { models: props.blockedModels.join(', ') }
            )}
          </AlertDescription>
        </Alert>
      )}
    </Field>
  )
}
