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
  const savedExceptions = new Map(
    saved
      .filter((rule) => rule.excluded_channel_ids?.length)
      .map((rule) => [rule.model, rule.scope])
  )
  return rules.map((rule) =>
    rule.scope &&
    rule.excluded_channel_ids === undefined &&
    savedExceptions.get(rule.model) === rule.scope
      ? { ...rule, excluded_channel_ids: [] }
      : rule
  )
}

// A batch can span unrelated providers. Never apply a channel exception
// to a different model just because it was selected in the same dialog.
export function discountChannelSelection(
  index: DiscountChannelIndex,
  additions: PricingRule[],
  replacing: PricingRule[],
  excluded: number[],
  editing?: PricingRule
) {
  const candidates = new Set<number>()
  const previous = new Map(replacing.map((rule) => [rule.model, rule]))
  const expanded = new Set<number>()
  const dropped = new Set<number>()
  const inherited = new Map<string, number[]>()
  let retained = false
  if (!editing) {
    const selectedFamilies = new Set(
      additions
        .filter((target) => target.scope === 'family')
        .map((target) => target.model)
    )
    for (const old of replacing) {
      if (old.scope !== 'model' || !old.excluded_channel_ids?.length) continue
      const key = index.familyOf.get(old.model)
      if (!key || !selectedFamilies.has(key)) continue
      for (const id of old.excluded_channel_ids) {
        if (index.family.get(key)?.has(id)) {
          expanded.add(id)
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
    for (const id of allowed ?? []) candidates.add(id)
    const ids = new Set(excluded.filter((id) => editing || allowed?.has(id)))
    const old = previous.get(rule.model)
    // A batch updates the ratio and adds exceptions. Only the individual
    // editor may remove a prior exception, including a retired channel.
    if (!editing) {
      if (old?.scope === rule.scope && old?.excluded_channel_ids?.length) {
        retained = true
        for (const id of old.excluded_channel_ids) ids.add(id)
      }
      if (rule.scope === 'family') {
        for (const id of inherited.get(rule.model) ?? []) ids.add(id)
      }
    }
    if (ids.size || old?.excluded_channel_ids !== undefined) {
      return { ...rule, excluded_channel_ids: [...ids].sort((a, b) => a - b) }
    }
    return rule
  })
  // A single channel can be the last route for only part of a family.
  const blocks = new Map(
    items.map((rule) => [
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
    items,
    blockedModels,
    retained,
    expanded: [...expanded],
    dropped: [...dropped],
  }
}
