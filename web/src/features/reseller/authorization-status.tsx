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
import { useId } from 'react'
import { useTranslation } from 'react-i18next'

import type { PricingRule } from '@/features/realtime-pricing/api'

import type { ConfigItem, WorkspaceGrant } from './api'
import { hasProcurementRatio } from './lib/procurement-grant'

export const configItemKey = (item: ConfigItem) =>
  `${item.model}:${item.channel_id}`

export function useAuthorizationStatus(props: {
  admin: boolean
  procurement: boolean
  realtime: boolean
  drafts: ReadonlyMap<string, ConfigItem>
  offers: ReadonlyMap<string, WorkspaceGrant>
  invalidItems: ConfigItem[]
  rules: ReadonlyMap<string, PricingRule>
}) {
  const { t } = useTranslation()
  const warningPrefix = useId()
  const invalidKeys = new Set(props.invalidItems.map(configItemKey))
  const scopedModels = new Set<string>()
  if (props.procurement || (!props.admin && !props.realtime)) {
    for (const item of props.drafts.values()) {
      if ((props.procurement || item.authorized) && hasProcurementRatio(item)) {
        scopedModels.add(item.model)
      }
    }
  }

  function status(row: ConfigItem) {
    const key = configItemKey(row)
    const offer = props.offers.get(key)
    if (!offer || offer.unavailable) return 'unavailable'
    if (!props.realtime && invalidKeys.has(key)) return 'invalid'
    if (!row.authorized) return 'unauthorized'
    if (offer.outside_procurement_scope) return 'outsideProcurement'
    if (scopedModels.has(row.model) && !hasProcurementRatio(row)) {
      return props.procurement ? 'outsideProcurement' : 'outsidePricing'
    }
    const rule = props.rules.get(row.model)
    if (
      rule?.ratio &&
      !rule.disabled &&
      !rule.channel_ids.includes(row.channel_id)
    ) {
      return 'outsidePricing'
    }
    return 'effective'
  }

  const warnings = new Map<string, { model: string; id: string }>()
  for (const [key, offer] of props.offers) {
    const base = offer.required_base_model
    if (!base || !props.drafts.get(key)?.authorized) continue
    const source = props.drafts.get(`${base}:${offer.channel_id}`)
    if (!source || status(source) !== 'effective') {
      warnings.set(key, {
        model: base,
        id: `${warningPrefix}-${warnings.size}`,
      })
    }
  }
  const labels = {
    unavailable: props.admin
      ? t('Model removed from channel. Configuration retained.')
      : t('Parent authorization revoked; configuration retained'),
    invalid: '—',
    unauthorized: t('Not authorized'),
    outsideProcurement: t('Outside procurement channel scope'),
    outsidePricing: t('Outside pricing rule'),
    effective: t('Effective'),
  }
  return {
    warningID: (row: ConfigItem) => warnings.get(configItemKey(row))?.id,
    cell: (row: ConfigItem) => {
      const current = status(row)
      const warning = warnings.get(configItemKey(row))
      if (!warning) return labels[current]
      return (
        <>
          {current !== 'effective' && labels[current]}
          <span
            id={warning.id}
            role='status'
            className='text-warning block max-w-80 whitespace-normal'
          >
            {t(
              'Enhanced calls require an effective grant for {{model}} on this channel.',
              { model: warning.model }
            )}
          </span>
        </>
      )
    },
  }
}
