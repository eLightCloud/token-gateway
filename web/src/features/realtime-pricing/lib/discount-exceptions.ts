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
import type { PricingRule } from '../api'
import type { DiscountChannelIndex } from './discount-channels'

export const MAX_CHANNEL_EXCEPTIONS = 10_000

// A batch adds exceptions, while editing a single rule replaces its lists.
// Apply blocks first so merging several model rules can never reopen a route.
export function applyDiscountExceptions(
  field: 'excluded_channel_ids' | 'original_price_channel_ids',
  selected: number[],
  index: DiscountChannelIndex,
  additions: PricingRule[],
  replacing: PricingRule[],
  editing?: PricingRule
) {
  const previous = new Map(replacing.map((rule) => [rule.model, rule]))
  const expanded = new Set<number>()
  const dropped = new Set<number>()
  const overridden = new Set<number>()
  const inherited = new Map<string, number[]>()
  let retained = false
  if (!editing) {
    const families = new Set(
      additions
        .filter((rule) => rule.scope === 'family')
        .map((rule) => rule.model)
    )
    for (const old of replacing) {
      if (old.scope !== 'model' || !old[field]?.length) continue
      const key = index.familyOf.get(old.model)
      if (!key || !families.has(key)) continue
      for (const id of old[field]) {
        if (index.family.get(key)?.has(id)) {
          if (!inherited.has(key)) inherited.set(key, [])
          inherited.get(key)?.push(id)
        } else {
          dropped.add(id)
        }
      }
    }
  }
  const items = additions.map((rule) => {
    const allowed = index[rule.scope ?? 'model'].get(rule.model)
    const ids = new Set(selected.filter((id) => editing || allowed?.has(id)))
    const old = previous.get(rule.model)
    const blocked =
      field === 'original_price_channel_ids'
        ? new Set(rule.excluded_channel_ids)
        : undefined
    if (!editing) {
      if (old?.scope === rule.scope && old?.[field]?.length) {
        for (const id of old[field]) {
          if (!blocked?.has(id)) retained = true
          ids.add(id)
        }
      }
      if (rule.scope === 'family') {
        for (const id of inherited.get(rule.model) ?? []) {
          if (!blocked?.has(id)) expanded.add(id)
          ids.add(id)
        }
      }
    }
    if (blocked) {
      for (const id of blocked) {
        if (ids.delete(id)) overridden.add(id)
      }
    }
    if (!ids.size && old?.[field] === undefined) return rule
    return { ...rule, [field]: [...ids].sort((a, b) => a - b) }
  })
  return {
    items,
    retained,
    expanded: [...expanded],
    dropped: [...dropped],
    overridden: [...overridden],
  }
}
