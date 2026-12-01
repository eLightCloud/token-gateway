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
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import type { PricingRule } from '@/features/realtime-pricing/api'
import { ruleSchema } from '@/features/realtime-pricing/lib/rule-schema'
import { toIntlLocale } from '@/i18n/languages'

import type { ConfigItem, WorkspaceGrant } from './api'
import { ResellerRatioField } from './config-ratio-field'
import { formatPersonalRatio } from './format'

export function CustomerRealtimeRateField(props: {
  row: ConfigItem
  offer?: WorkspaceGrant
  rule?: PricingRule
  disabled: boolean
  onChange: (value: string) => void
}) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const rule = props.rule
  if (props.offer?.outside_procurement_scope) return '—'
  const disabled = props.disabled || !props.offer || !props.row.authorized
  if (
    rule &&
    !rule.disabled &&
    rule.ratio &&
    !rule.channel_ids.includes(props.row.channel_id)
  ) {
    return (
      <Button
        size='sm'
        variant='outline'
        disabled={disabled}
        onClick={() => props.onChange(rule.ratio)}
      >
        {t('Include in pricing rule')}
      </Button>
    )
  }
  const ratio = rule && !rule.disabled ? rule.ratio : ''
  return (
    <ResellerRatioField
      item={{ ...props.row, ratio, ratio_configured: ratio !== '' }}
      maxRatio={5}
      realtime
      invalid={ratio !== '' && !ruleSchema.shape.ratio.safeParse(ratio).success}
      disabled={disabled}
      inheritedPlaceholder={
        props.offer ? `${formatPersonalRatio(props.offer.ratio, locale)}×` : '—'
      }
      onChange={props.onChange}
    />
  )
}
