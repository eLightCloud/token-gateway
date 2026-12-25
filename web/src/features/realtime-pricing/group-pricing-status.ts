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
import type { PricingPreview, PricingRule } from './api'

export function blockedPersonalSelections(
  preview: PricingPreview,
  rules: PricingRule[]
) {
  const selected = new Map(
    rules
      .filter((rule) => !rule.disabled)
      .map((rule) => [rule.model, new Set(rule.channel_ids)])
  )
  return preview.rows.filter(
    (row) => row.excluded && selected.get(row.model)?.has(row.channel_id)
  )
}

export function unavailablePricingScopes(preview?: PricingPreview): string[] {
  const models = preview?.unavailable_models ?? []
  const groups = (preview?.group_status ?? [])
    .filter((entry) => !entry.available && !models.includes(entry.model))
    .map((entry) => `${entry.model} (${entry.group})`)
  return [...models, ...groups]
}
