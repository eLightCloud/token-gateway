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
import type { PricingFamily, PricingRule, PricingWorkspace } from '../api'
import {
  applyDiscountExceptions,
  MAX_CHANNEL_EXCEPTIONS,
} from './discount-exceptions'

export function discountChannelIndex(
  families: PricingFamily[],
  candidates: PricingWorkspace['candidates']
) {
  const familyOf = new Map<string, string>()
  for (const family of families) {
    for (const name of [...family.models, ...(family.retired_models ?? [])]) {
      familyOf.set(name, family.key)
    }
  }
  const model = new Map<string, Set<number>>()
  const family = new Map<string, Set<number>>()
  const available = new Map<string, number[]>()
  const organizationBlocks = new Map<string, number[]>()
  for (const channel of candidates) {
    const blocked = new Set(channel.organization_blocked_models)
    for (const name of channel.models.split(',')) {
      if (!model.has(name)) model.set(name, new Set())
      model.get(name)?.add(channel.id)
      // Keep organization blocks out of the personal draft. An empty list
      // means the model has enabled routes, all blocked by the organization.
      if (blocked.has(name)) {
        if (!organizationBlocks.has(name)) organizationBlocks.set(name, [])
        organizationBlocks.get(name)?.push(channel.id)
      }
      if (channel.status === 1) {
        if (!available.has(name)) available.set(name, [])
        if (!blocked.has(name)) available.get(name)?.push(channel.id)
      }
      const key = familyOf.get(name)
      if (!key) continue
      if (!family.has(key)) family.set(key, new Set())
      family.get(key)?.add(channel.id)
    }
  }
  return { model, family, familyOf, available, organizationBlocks }
}

export type DiscountChannelIndex = ReturnType<typeof discountChannelIndex>

// Missing exclusions are preserved by the server for compatibility with
// older editors. Recreating a deleted rule must explicitly clear them.
export function discountDraft(
  rules: PricingRule[],
  saved: PricingRule[]
): PricingRule[] {
  const previous = new Map(saved.map((rule) => [rule.model, rule]))
  return rules.map((rule) => {
    const old = previous.get(rule.model)
    if (!rule.scope || old?.scope !== rule.scope) return rule
    const draft = { ...rule }
    if (old.excluded_channel_ids?.length && !rule.excluded_channel_ids) {
      draft.excluded_channel_ids = []
    }
    if (
      old.original_price_channel_ids?.length &&
      !rule.original_price_channel_ids
    ) {
      draft.original_price_channel_ids = []
    }
    return draft
  })
}

// A batch can span unrelated providers. Never apply a channel exception
// to a different model just because it was selected in the same dialog.
export function discountChannelSelection(
  index: DiscountChannelIndex,
  additions: PricingRule[],
  replacing: PricingRule[],
  excluded: number[],
  originalPrice: number[],
  editing?: PricingRule
) {
  const candidates = new Set<number>()
  for (const rule of additions) {
    const allowed = index[rule.scope ?? 'model'].get(rule.model)
    for (const id of allowed ?? []) candidates.add(id)
  }
  const channelBlocks = applyDiscountExceptions(
    'excluded_channel_ids',
    excluded,
    index,
    additions,
    replacing,
    editing
  )
  const originalPrices = applyDiscountExceptions(
    'original_price_channel_ids',
    originalPrice,
    index,
    channelBlocks.items,
    replacing,
    editing
  )
  // A single channel can be the last route for only part of a family.
  const blocks = new Map(
    channelBlocks.items.map((rule) => [
      `${rule.scope}/${rule.model}`,
      new Set(rule.excluded_channel_ids),
    ])
  )
  const blockedModels: string[] = []
  if (blocks.size) {
    for (const [name, routes] of index.available) {
      const blocked =
        blocks.get(`model/${name}`) ??
        blocks.get(`family/${index.familyOf.get(name)}`)
      if (blocked && routes.every((id) => blocked.has(id))) {
        blockedModels.push(name)
      }
    }
  }
  return {
    candidates,
    items: originalPrices.items,
    blockedModels,
    channelBlocks,
    originalPrices,
    exceedsLimit: originalPrices.items.some(
      (rule) =>
        (rule.excluded_channel_ids?.length ?? 0) +
          (rule.original_price_channel_ids?.length ?? 0) >
        MAX_CHANNEL_EXCEPTIONS
    ),
  }
}
