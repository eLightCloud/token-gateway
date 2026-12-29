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
import type { TFunction } from 'i18next'
import { z } from 'zod'

import type { PricingFamily, PricingPreview, PricingRule } from '../api'
import {
  discountChannelSelection,
  type DiscountChannelIndex,
} from './discount-channels'
import { ruleSchema } from './rule-schema'

export const discountsSchema = z
  .object({
    families: z.array(z.string().min(1)),
    models: z.array(z.string().min(1)),
    exclusions: z.array(z.number().int().positive()),
    originalPrice: z.array(z.number().int().positive()),
    ratio: ruleSchema.shape.ratio,
  })
  .refine((values) => values.families.length + values.models.length > 0)

export type Discounts = z.infer<typeof discountsSchema>

export function familyLabel(key: string, t: TFunction): string {
  if (key === 'vector') return t('Vector')
  if (key === 'gpt' || key === 'glm') return key.toUpperCase()
  if (key === 'minimax') return 'MiniMax'
  if (key === 'deepseek') return 'DeepSeek'
  return key.charAt(0).toUpperCase() + key.slice(1)
}

// Reuse the server's family membership, including saved models no longer
// offered on any channel. Never infer billing matches from a display name.
export function discountSelection(
  selection: Discounts,
  families: PricingFamily[],
  rules: PricingRule[],
  channels: DiscountChannelIndex,
  editing?: PricingRule
) {
  const selected = new Set([...selection.families, ...selection.models])
  const covered = new Set<string>()
  const matches = new Set(selection.models)
  for (const family of families) {
    if (!selection.families.includes(family.key)) continue
    for (const model of family.models) {
      matches.add(model)
      covered.add(model)
    }
    for (const model of family.retired_models ?? []) covered.add(model)
  }
  const replacing: PricingRule[] = []
  const keep: PricingRule[] = []
  for (const rule of rules) {
    if (
      selected.has(rule.model) ||
      (!editing &&
        !rule.disabled &&
        rule.scope === 'model' &&
        covered.has(rule.model))
    ) {
      replacing.push(rule)
    } else {
      keep.push(rule)
    }
  }
  const additions: PricingRule[] = [...selected].map((model) => ({
    model,
    ratio: selection.ratio,
    scope: selection.families.includes(model) ? 'family' : 'model',
    channel_ids: [],
    ...(editing?.disabled && { disabled: true }),
  }))
  const channelSelection = discountChannelSelection(
    channels,
    additions,
    replacing,
    selection.exclusions,
    selection.originalPrice,
    editing
  )
  return {
    ...channelSelection,
    matches: [...matches].sort(),
    replacing,
    overlap: selection.models.some(
      (model) => covered.has(model) || selection.families.includes(model)
    ),
    items: [...channelSelection.items, ...keep],
  }
}

export function conflictingModels(
  rules: PricingRule[],
  families: PricingFamily[]
): string[] {
  const active = new Set(
    rules.filter((r) => r.scope === 'family' && !r.disabled).map((r) => r.model)
  )
  const covered = new Set(
    families.flatMap((f) =>
      active.has(f.key) ? [...f.models, ...(f.retired_models ?? [])] : []
    )
  )
  return rules
    .filter((r) => r.scope === 'model' && !r.disabled && covered.has(r.model))
    .map((r) => r.model)
}

// One available route makes the all-channel rate effective for the model.
export function discountPreview(rows: PricingPreview['rows']) {
  const models = new Map<string, PricingPreview['rows'][number]>()
  for (const row of rows) {
    if (!models.has(row.model) || !row.unavailable) models.set(row.model, row)
  }
  return [...models.values()]
}
