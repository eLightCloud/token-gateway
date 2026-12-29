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
import { zodResolver } from '@hookform/resolvers/zod'
import { useEffect, useId, useMemo, useState } from 'react'
import { useForm, useWatch } from 'react-hook-form'
import { useTranslation } from 'react-i18next'

import { ConfirmDialog } from '@/components/confirm-dialog'
import { DetailSheet } from '@/components/lighting/detail-sheet'
import { Button } from '@/components/ui/button'
import {
  Field,
  FieldDescription,
  FieldError,
  FieldGroup,
  FieldLabel,
} from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import { toIntlLocale } from '@/i18n/languages'
import { formatNumber } from '@/lib/format'

import type { PricingFamily, PricingRule, PricingWorkspace } from './api'
import { DiscountExclusions } from './discount-exclusions'
import { DiscountTargets } from './discount-targets'
import { discountChannelIndex } from './lib/discount-channels'
import { MAX_CHANNEL_EXCEPTIONS } from './lib/discount-exceptions'
import {
  conflictingModels,
  discountSelection,
  discountsSchema,
  familyLabel,
  type Discounts,
} from './lib/discounts'
import { ruleSchema } from './lib/rule-schema'
import { PricingRatioLabel } from './ratio-label'

function channelNumbers(ids: number[]): string {
  return ids.map((id) => `#${id}`).join(', ')
}

export function DiscountDialog(props: {
  rule?: PricingRule
  rules: PricingRule[]
  families: PricingFamily[]
  models: string[]
  candidates: PricingWorkspace['candidates']
  onClose: () => void
  onApply: (rules: PricingRule[]) => void
  onDirtyChange: (dirty: boolean) => void
}) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const id = useId()
  const form = useForm<Discounts>({
    defaultValues: {
      families: props.rule?.scope === 'family' ? [props.rule.model] : [],
      models: props.rule?.scope === 'model' ? [props.rule.model] : [],
      exclusions: props.rule?.excluded_channel_ids ?? [],
      originalPrice: props.rule?.original_price_channel_ids ?? [],
      ratio: props.rule?.ratio ?? '',
    },
    resolver: zodResolver(discountsSchema),
    mode: 'onChange',
  })
  const dirty = form.formState.isDirty
  const onDirtyChange = props.onDirtyChange
  useEffect(() => {
    onDirtyChange(dirty)
  }, [dirty, onDirtyChange])

  const [discard, setDiscard] = useState(false)
  const [replace, setReplace] = useState(false)
  const values = useWatch({
    control: form.control,
    compute: (current) => current,
  })
  const channels = useMemo(
    () => discountChannelIndex(props.families, props.candidates),
    [props.families, props.candidates]
  )
  const selection = discountSelection(
    values,
    props.families,
    props.rules,
    channels,
    props.rule
  )
  const conflict =
    selection.overlap ||
    conflictingModels(selection.items, props.families).length > 0
  const validRatio = ruleSchema.shape.ratio.safeParse(values.ratio).success
  const invalidRatio = !!form.formState.errors.ratio
  const close = () => {
    if (dirty) setDiscard(true)
    else props.onClose()
  }
  const apply = form.handleSubmit(() => {
    if (conflict || selection.exceedsLimit) return
    if (!props.rule && selection.replacing.length) setReplace(true)
    else props.onApply(selection.items)
  })
  return (
    <>
      <DetailSheet
        open
        descriptionVisible
        onOpenChange={(open) => {
          if (!open) close()
        }}
        title={props.rule ? t('Edit discount') : t('Batch discounts')}
        description={t(
          'New models in selected families automatically inherit the rate, channel blocks and discount exclusions.'
        )}
        footer={
          <>
            <Button variant='outline' onClick={close}>
              {t('Cancel')}
            </Button>
            <Button
              type='submit'
              form={id}
              disabled={
                !form.formState.isValid || conflict || selection.exceedsLimit
              }
            >
              {t('Apply to draft')}
            </Button>
          </>
        }
      >
        <form id={id} onSubmit={apply}>
          <FieldGroup>
            {props.rule ? (
              <p className='font-medium break-all'>
                {props.rule.scope === 'family'
                  ? t('{{name}} family', {
                      name: familyLabel(props.rule.model, t),
                    })
                  : props.rule.model}
              </p>
            ) : (
              <>
                <DiscountTargets
                  id={id}
                  form={form}
                  values={values}
                  channels={channels}
                  families={props.families}
                  models={props.models}
                  rules={props.rules}
                />
                {conflict && (
                  <FieldError>
                    {t(
                      'A model cannot have both a family discount and an individual discount. Remove one of the selections or rules first.'
                    )}
                  </FieldError>
                )}
              </>
            )}
            {values.families.length > 0 && (
              <div aria-live='polite' className='flex flex-col gap-2 text-sm'>
                {values.families.includes('gpt') && (
                  <p>
                    {t(
                      'GPT covers gpt-* and chatgpt-* names, including image, audio and namespaced models such as openai/gpt-5. It excludes the o-series.'
                    )}
                  </p>
                )}
                <span>
                  {t('Current models: {{count}}', {
                    replace: {
                      count: formatNumber(selection.matches.length, locale),
                    },
                  })}
                </span>
                <p className='text-muted-foreground max-h-32 overflow-auto break-all'>
                  {selection.matches.join(', ')}
                </p>
              </div>
            )}
            <DiscountExclusions
              id={`${id}-excluded`}
              name='exclusions'
              otherSelection={values.originalPrice}
              candidates={props.candidates}
              applicable={selection.candidates}
              models={selection.matches}
              previous={props.rule?.excluded_channel_ids}
              blockedModels={selection.blockedModels}
              control={form.control}
            />
            <DiscountExclusions
              id={`${id}-original-price`}
              name='originalPrice'
              otherSelection={values.exclusions}
              candidates={props.candidates}
              applicable={selection.candidates}
              models={selection.matches}
              previous={props.rule?.original_price_channel_ids}
              control={form.control}
            />
            {selection.exceedsLimit && (
              <FieldError>
                {t(
                  'Each rule supports up to {{limit}} blocked and original-price channels combined.',
                  {
                    limit: formatNumber(MAX_CHANNEL_EXCEPTIONS, locale),
                  }
                )}
              </FieldError>
            )}
            <Field data-invalid={invalidRatio}>
              <FieldLabel htmlFor={`${id}-ratio`}>{t('Ratio')}</FieldLabel>
              <Input
                id={`${id}-ratio`}
                inputMode='decimal'
                aria-invalid={invalidRatio}
                aria-describedby={`${id}-hint`}
                {...form.register('ratio')}
              />
              {invalidRatio ? (
                <FieldError id={`${id}-hint`}>
                  {t(
                    'Enter a ratio above 0 and at most 5 with up to two decimal places.'
                  )}
                </FieldError>
              ) : (
                <FieldDescription id={`${id}-hint`} aria-live='polite'>
                  {validRatio ? (
                    <PricingRatioLabel ratio={values.ratio} />
                  ) : (
                    t('Enter 0.8 for a 20% discount.')
                  )}
                </FieldDescription>
              )}
            </Field>
          </FieldGroup>
        </form>
      </DetailSheet>
      <ConfirmDialog
        open={discard}
        onOpenChange={setDiscard}
        title={t('Unsaved changes')}
        desc={t('Discard this rule edit?')}
        handleConfirm={props.onClose}
      />
      <ConfirmDialog
        open={replace}
        onOpenChange={setReplace}
        title={t('Replace matching rules?')}
        desc={
          <div className='flex flex-col gap-2'>
            {t(
              'These rules will be replaced in the draft. Changes take effect after saving.'
            )}
            <p className='max-h-36 overflow-auto break-all'>
              {selection.replacing.map((rule) => rule.model).join(', ')}
            </p>
            {selection.channelBlocks.retained && (
              <p>
                {t(
                  'Existing channel blocks are kept. Edit a rule to unblock channels.'
                )}
              </p>
            )}
            {selection.originalPrices.retained && (
              <p>
                {t(
                  'Existing discount exclusions are kept. Edit a rule to remove them.'
                )}
              </p>
            )}
            {selection.channelBlocks.expanded.length > 0 && (
              <p>
                {t(
                  'Channels {{channels}} will be blocked for the whole family.',
                  { channels: channelNumbers(selection.channelBlocks.expanded) }
                )}
              </p>
            )}
            {selection.originalPrices.expanded.length > 0 && (
              <p>
                {t(
                  'Channels {{channels}} will use the original price for the whole family.',
                  {
                    channels: channelNumbers(selection.originalPrices.expanded),
                  }
                )}
              </p>
            )}
            {selection.originalPrices.overridden.length > 0 && (
              <p>
                {t(
                  'Channel blocks take priority over the original price for {{channels}} wherever both apply.',
                  {
                    channels: channelNumbers(
                      selection.originalPrices.overridden
                    ),
                  }
                )}
              </p>
            )}
            {selection.channelBlocks.dropped.length > 0 && (
              <p className='text-destructive'>
                {t(
                  'Channels {{channels}} no longer serve this family. Their blocks will be removed.',
                  { channels: channelNumbers(selection.channelBlocks.dropped) }
                )}
              </p>
            )}
            {selection.originalPrices.dropped.length > 0 && (
              <p className='text-destructive'>
                {t(
                  'Channels {{channels}} no longer serve this family. Their discount exclusions will be removed.',
                  { channels: channelNumbers(selection.originalPrices.dropped) }
                )}
              </p>
            )}
          </div>
        }
        handleConfirm={() => props.onApply(selection.items)}
      />
    </>
  )
}
