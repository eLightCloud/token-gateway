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

import type { ConfigItem, WorkspaceGrant } from './api'
import { ResellerAuthorizationPanel } from './authorization-panel'
import { formatPersonalRatio } from './format'
import {
  authorizationChannelLabel,
  modelAuthorizationTableLayout,
} from './lib/model-authorization'
import { hasProcurementRatio } from './lib/procurement-grant'

function modelChannelKey(item: ConfigItem): string {
  return `${item.model}:${item.channel_id}`
}

export function ResellerAgentProcurementRatios(props: {
  items: WorkspaceGrant[]
  candidates: WorkspaceGrant[]
  children: ReactNode
}) {
  const available = new Set(props.candidates.map(modelChannelKey))
  const ratios = props.items.filter(
    (item) =>
      item.authorized &&
      !item.unavailable &&
      available.has(modelChannelKey(item))
  )

  return (
    <ResellerAuthorizationPanel
      summary={<ResellerProcurementRatioTable items={ratios} authorization />}
    >
      {props.children}
    </ResellerAuthorizationPanel>
  )
}

export function ResellerProcurementRatioTable(props: {
  items: WorkspaceGrant[]
  authorization?: boolean
  filtered?: boolean
}) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  return (
    <StaticDataTable
      {...(props.authorization &&
        modelAuthorizationTableLayout(t('Model authorization and ratios')))}
      data={props.items}
      getRowKey={modelChannelKey}
      emptyContent={
        props.filtered ? t('No results') : t('No active procurement ratios')
      }
      columns={[
        { id: 'model', header: t('Model'), cell: (row) => row.model },
        {
          id: 'channel',
          header: t('Channel'),
          cell: (row) =>
            props.authorization
              ? authorizationChannelLabel(row.channel_id, row.channel_name)
              : row.channel_id,
        },
        {
          id: 'ratio',
          header: t('Settlement rate'),
          cell: (row) =>
            hasProcurementRatio(row)
              ? `×${formatPersonalRatio(row.ratio, locale)}`
              : t('Default (1×)'),
        },
      ]}
    />
  )
}
