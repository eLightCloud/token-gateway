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

import { ResellerTimestamp } from '@/features/reseller/shared'

import type { PricingWorkspace } from './api'
import { familyLabel } from './lib/discounts'
import { PricingRatioLabel } from './ratio-label'

export function PricingHistory(props: {
  entries: PricingWorkspace['history']
  candidates: PricingWorkspace['candidates']
}) {
  const { t } = useTranslation()
  return (
    <div className='space-y-3'>
      {props.entries.map((entry, index) => {
        const prior = props.entries[index + 1]
        const discounts = entry.mode === 'discounts'
        const switched =
          (entry.mode ?? 'channels') !==
          (entry.previous_mode ?? prior?.mode ?? 'channels')
        const addedLabel = switched
          ? t('Applicable channels')
          : t('Channels added')
        const previous = switched
          ? []
          : (entry.previous_items ?? prior?.items ?? [])
        const names = [
          ...new Set([...entry.items, ...previous].map((r) => r.model)),
        ].sort()
        const changes = names
          .map((model) => {
            const before = previous.find((r) => r.model === model)
            const after = entry.items.find((r) => r.model === model)
            const field = discounts ? 'excluded_channel_ids' : 'channel_ids'
            const priorIDs = before?.[field] ?? []
            const nextIDs = after?.[field] ?? []
            const added = nextIDs.filter((id) => !priorIDs.includes(id))
            const removed = priorIDs.filter((id) => !nextIDs.includes(id))
            const priorRegular = new Set(before?.original_price_channel_ids)
            const nextRegular = new Set(after?.original_price_channel_ids)
            const excluded = [...nextRegular].filter(
              (id) => !priorRegular.has(id)
            )
            const restored = [...priorRegular].filter(
              (id) => !nextRegular.has(id)
            )
            return { model, before, after, added, removed, excluded, restored }
          })
          .filter(
            (c) =>
              c.before?.scope !== c.after?.scope ||
              c.before?.ratio !== c.after?.ratio ||
              Boolean(c.before?.disabled) !== Boolean(c.after?.disabled) ||
              c.added.length ||
              c.removed.length ||
              c.excluded.length ||
              c.restored.length
          )
        return (
          <article key={entry.id} className='space-y-2 rounded border p-3'>
            <p>
              #{entry.revision} ·{' '}
              {entry.operator_name || `#${entry.operator_id}`} ·{' '}
              <ResellerTimestamp value={entry.created_at} />
            </p>
            {switched && (
              <p>
                {t('Pricing mode')} ·{' '}
                {discounts ? t('Selected channels') : t('All channels')} →{' '}
                {discounts ? t('All channels') : t('Selected channels')}
              </p>
            )}
            {!switched && changes.length === 0 && (
              <p>{t('No pricing changes')}</p>
            )}
            {changes.map((change) => (
              <div key={change.model} className='space-y-1 border-t pt-2'>
                <p className='font-medium break-all'>
                  {(change.after ?? change.before)?.scope === 'family'
                    ? t('{{name}} family', {
                        name: familyLabel(change.model, t),
                      })
                    : change.model}
                  {discounts && ` · ${t('All channels')}`}
                </p>
                <p>
                  {t('Ratio')}:{' '}
                  {!switched && (
                    <>
                      {change.before ? (
                        <PricingRatioLabel ratio={change.before.ratio} />
                      ) : (
                        t('Inherited')
                      )}{' '}
                      →{' '}
                    </>
                  )}
                  {change.after ? (
                    <PricingRatioLabel ratio={change.after.ratio} />
                  ) : (
                    t('Inherited')
                  )}
                </p>
                {change.after &&
                  Boolean(change.before?.disabled) !==
                    Boolean(change.after.disabled) && (
                    <p>
                      {t('Status')}:{' '}
                      {change.after.disabled ? t('Disabled') : t('Enabled')}
                    </p>
                  )}
                {[
                  {
                    label: discounts ? t('Blocked channels') : addedLabel,
                    ids: change.added,
                  },
                  {
                    label: discounts
                      ? t('Unblocked channels')
                      : t('Channels removed'),
                    ids: change.removed,
                  },
                  {
                    label: t('Channels excluded from discounts'),
                    ids: change.excluded,
                  },
                  {
                    label: t('Discount exclusions removed'),
                    ids: change.restored,
                  },
                ]
                  .filter((group) => group.ids.length > 0)
                  .map((group) => (
                    <p key={group.label} className='break-all'>
                      {group.label}:{' '}
                      {group.ids
                        .map(
                          (id) =>
                            `${props.candidates.find((c) => c.id === id)?.name || ''} #${id}`
                        )
                        .join(', ')}
                    </p>
                  ))}
              </div>
            ))}
          </article>
        )
      })}
    </div>
  )
}
