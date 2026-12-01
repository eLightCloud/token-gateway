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
import type { PricingRule } from '@/features/realtime-pricing/api'

import type { ConfigItem } from '../api'

export function editCustomerModelRate(
  rules: PricingRule[],
  row: ConfigItem,
  ratio: string,
  authorizedChannels: number[]
): PricingRule[] {
  const previous = rules.find((rule) => rule.model === row.model)
  if (!previous) {
    return [
      ...rules,
      { model: row.model, ratio, channel_ids: authorizedChannels },
    ]
  }

  // Keep an existing scope through intermediate edits, including clearing the input before typing.
  const next: PricingRule = { ...previous, ratio }
  if (next.disabled) next.disabled = false
  if (!next.channel_ids.includes(row.channel_id)) {
    next.channel_ids = [...next.channel_ids, row.channel_id]
  }
  return rules.map((rule) => (rule === previous ? next : rule))
}

export function revokeDraftPricingChannel(
  rules: PricingRule[],
  saved: PricingRule[],
  row: ConfigItem
): PricingRule[] {
  if (
    saved.some(
      (rule) =>
        rule.model === row.model && rule.channel_ids.includes(row.channel_id)
    )
  ) {
    return rules
  }
  return rules.flatMap((rule) => {
    if (
      rule.model !== row.model ||
      !rule.channel_ids.includes(row.channel_id)
    ) {
      return [rule]
    }
    const remaining = rule.channel_ids.filter((id) => id !== row.channel_id)
    return remaining.length ? [{ ...rule, channel_ids: remaining }] : []
  })
}
