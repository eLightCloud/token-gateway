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
import { resellerRequest } from '@/features/reseller/api'

export type PricingMode = 'channels' | 'discounts'
export type PricingFamily = {
  key: string
  models: string[]
  retired_models?: string[]
}
export type PricingRule = {
  model: string
  scope?: 'family' | 'model'
  ratio: string
  channel_ids: number[]
  excluded_channel_ids?: number[]
  original_price_channel_ids?: number[]
  disabled?: boolean
}
export type PricingConfig = {
  revision: number
  mode?: PricingMode
  items: PricingRule[]
  inactive_items?: PricingRule[]
}
export type PricingWorkspace = {
  phase: 'legacy' | 'frozen' | 'active'
  config: PricingConfig
  families?: PricingFamily[]
  candidates: {
    id: number
    name: string
    status: number
    models: string
    organization_blocked_models?: string[]
  }[]
  history: {
    id: number
    revision: number
    operator_id: number
    operator_name?: string
    mode?: PricingMode
    previous_mode?: PricingMode
    previous_items?: PricingRule[] | null
    created_at: number
    items: PricingRule[]
  }[]
}
export type PricingPreview = {
  rows: {
    model: string
    channel_id: number
    ratio: string
    source: string
    excluded?: boolean
    unavailable?: boolean
  }[]
  unavailable_models?: string[]
  group_status?: { model: string; group: string; available: boolean }[]
  user_revision: number
  organization_revision: number
  generated_at: number
  user_id: number
  organization_id: number
}
export type PricingMigration = {
  phase: string
  conflicts: {
    user_id: number
    model: string
    channel_id: number
    ratio: string
    reason: string
  }[]
}
export const pricingPath = (subject: string, id: number) =>
  `/api/realtime-pricing/${subject}/${id}`
export const getPricing = (subject: string, id: number) =>
  resellerRequest<PricingWorkspace>(pricingPath(subject, id))
export const savePricing = (
  subject: string,
  id: number,
  expected_revision: number,
  items: PricingRule[],
  mode?: PricingMode
) =>
  resellerRequest<PricingConfig>(pricingPath(subject, id), 'put', {
    expected_revision,
    mode,
    items,
  })
export const previewPricing = (
  subject: string,
  id: number,
  items: PricingRule[],
  mode?: PricingMode
) =>
  resellerRequest<PricingPreview>(
    `${pricingPath(subject, id)}/preview`,
    'post',
    { mode, items }
  )
export const migratePricing = (action: string) =>
  resellerRequest<PricingMigration>('/api/realtime-pricing-migration', 'post', {
    action,
  })

export function pricingRulesKey(rules: PricingRule[]): string {
  return JSON.stringify(
    rules
      .map((rule) => ({
        model: rule.model,
        scope: rule.scope,
        ratio: Number(rule.ratio),
        disabled: rule.disabled === true,
        channel_ids: [...rule.channel_ids].sort((a, b) => a - b),
        excluded_channel_ids: [...(rule.excluded_channel_ids ?? [])].sort(
          (a, b) => a - b
        ),
        original_price_channel_ids: [
          ...(rule.original_price_channel_ids ?? []),
        ].sort((a, b) => a - b),
      }))
      .sort((a, b) => a.model.localeCompare(b.model))
  )
}
