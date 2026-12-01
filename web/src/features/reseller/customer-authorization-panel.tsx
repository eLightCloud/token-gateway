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
import type { ReactNode } from 'react'
import { useTranslation } from 'react-i18next'

import { StaticDataTable } from '@/components/data-table'
import { toIntlLocale } from '@/i18n/languages'

import type { Workspace } from './api'
import { ResellerAuthorizationPanel } from './authorization-panel'
import { formatPersonalRatio } from './format'
import {
  authorizationChannelLabel,
  modelAuthorizationTableLayout,
} from './lib/model-authorization'
import { hasProcurementRatio } from './lib/procurement-grant'

export function CustomerAuthorizationPanel(props: {
  workspace: Workspace
  children: ReactNode
}) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const { config, candidates, pricing_phase, realtime_pricing } =
    props.workspace
  const frozen = pricing_phase === 'frozen'
  const missingPricing = pricing_phase === 'active' && !realtime_pricing
  let notice: string | undefined
  if (frozen) {
    notice = t(
      'Customer pricing and authorization are read-only during the pricing migration.'
    )
  }
  if (missingPricing) notice = t('Failed to load model pricing')
  const offers = new Map(
    candidates.map((offer) => [`${offer.model}:${offer.channel_id}`, offer])
  )
  const authorized = config.items.flatMap((grant) => {
    if (!grant.authorized || grant.unavailable) return []
    const offer = offers.get(`${grant.model}:${grant.channel_id}`)
    return offer ? [{ grant, offer }] : []
  })
  return (
    <ResellerAuthorizationPanel
      readOnly={frozen || missingPricing}
      notice={notice}
      summary={
        <StaticDataTable
          {...modelAuthorizationTableLayout(
            t('Model authorization and discounts')
          )}
          data={authorized}
          getRowKey={({ grant }) => `${grant.model}:${grant.channel_id}`}
          emptyContent={t('No authorized models')}
          columns={[
            {
              id: 'model',
              header: t('Model'),
              cell: ({ grant }) => grant.model,
            },
            {
              id: 'channel',
              header: t('Channel'),
              cell: ({ grant, offer }) =>
                authorizationChannelLabel(
                  grant.channel_id,
                  offer.channel_name ?? grant.channel_name
                ),
            },
            {
              id: 'settlement',
              header: t('Settlement rate'),
              cell: ({ offer }) =>
                offer.outside_procurement_scope
                  ? '—'
                  : `${formatPersonalRatio(offer.ratio, locale)}×`,
            },
            {
              id: 'customer',
              header:
                pricing_phase === 'active'
                  ? t('Customer rate')
                  : t('Configured customer rate'),
              cell: ({ grant, offer }) => {
                if (offer.outside_procurement_scope) {
                  return t('Outside procurement channel scope')
                }
                let rate = grant.effective_customer_ratio
                if (pricing_phase !== 'active' && !rate) {
                  rate = hasProcurementRatio(grant) ? grant.ratio : offer.ratio
                }
                return rate ? `${formatPersonalRatio(rate, locale)}×` : '—'
              },
            },
          ]}
        />
      }
    >
      {missingPricing ? null : props.children}
    </ResellerAuthorizationPanel>
  )
}
