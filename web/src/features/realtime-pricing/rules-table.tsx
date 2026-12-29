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
import type { ColumnDef } from '@tanstack/react-table'
import { useMemo } from 'react'
import { useTranslation } from 'react-i18next'

import {
  BadgeListCell,
  DataTableView,
  MobileCardList,
  useDataTable,
} from '@/components/data-table'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { useIsMobile } from '@/hooks/use-mobile'
import { toIntlLocale } from '@/i18n/languages'
import { formatNumber } from '@/lib/format'

import type { PricingRule, PricingWorkspace } from './api'
import { discountChannelIndex } from './lib/discount-channels'
import { familyLabel } from './lib/discounts'
import {
  PersonalPricingChannels,
  PersonalPricingRatio,
} from './personal-rule-editor'
import { PricingRatioLabel } from './ratio-label'
import { PricingRuleSwitch } from './rule-switch'
import type { PersonalRuleEdit } from './use-personal-rule-editor'

function ruleModels(rule: PricingRule, families: PricingWorkspace['families']) {
  return rule.scope === 'family'
    ? (families?.find((family) => family.key === rule.model)?.models ?? [])
    : [rule.model]
}

export function PricingRulesTable(props: {
  rules: PricingRule[]
  candidates: PricingWorkspace['candidates']
  families?: PricingWorkspace['families']
  disabled: boolean
  emptyDescription?: string
  compactEmpty?: boolean
  inlineEdit?: PersonalRuleEdit
  onEdit: (rule: PricingRule) => void
  onDelete: (model: string) => void
  onToggle?: (model: string, enabled: boolean) => void
}) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const mobile = useIsMobile()
  const candidates = props.candidates
  const families = props.families
  const { available: availableModels, organizationBlocks } = useMemo(
    () => discountChannelIndex(families ?? [], candidates),
    [families, candidates]
  )
  const names = useMemo(
    () => new Map(candidates.map((c) => [c.id, c.name])),
    [candidates]
  )
  const disabled = props.disabled
  const inlineEdit = props.inlineEdit
  const onEdit = props.onEdit
  const onDelete = props.onDelete
  const onToggle = props.onToggle
  const columns = useMemo<ColumnDef<PricingRule>[]>(
    () => [
      {
        id: 'model',
        header: t('Model'),
        meta: { mobileTitle: true },
        cell: ({ row }) => (
          <span className='break-all whitespace-normal'>
            {row.original.scope === 'family'
              ? t('{{name}} family', {
                  name: familyLabel(row.original.model, t),
                })
              : row.original.model}
          </span>
        ),
      },
      {
        id: 'channels',
        header: t('Applicable channels'),
        cell: ({ row }) => {
          if (row.original.scope) {
            const excluded = row.original.excluded_channel_ids ?? []
            const regular = row.original.original_price_channel_ids ?? []
            const inherited = ruleModels(row.original, families).flatMap(
              (model) =>
                (organizationBlocks.get(model) ?? []).map((id) => (
                  <Badge key={`${model}:${id}`} variant='outline'>
                    {names.get(id)} #{id}
                    {row.original.scope === 'family' && ` · ${model}`}
                  </Badge>
                ))
            )
            if (!excluded.length && !regular.length && !inherited.length) {
              return <Badge variant='secondary'>{t('All channels')}</Badge>
            }
            return (
              <div className='space-y-1'>
                {[
                  {
                    ids: excluded,
                    label: t('Blocked channels'),
                    status: row.original.disabled
                      ? t('Blocked when this rule is enabled')
                      : t('Blocked for these channels'),
                  },
                  {
                    ids: regular,
                    label: t('Channels excluded from discounts'),
                    status: row.original.disabled
                      ? t('Original price when this rule is enabled')
                      : t('Original price'),
                  },
                ]
                  .filter((group) => group.ids.length)
                  .map((group) => (
                    <div
                      key={group.label}
                      className='flex flex-wrap items-center gap-2'
                    >
                      <Badge variant='secondary'>{group.status}</Badge>
                      <BadgeListCell
                        expandable
                        max={2}
                        expandLabel={group.label}
                        items={group.ids.map((id) => {
                          const name = names.get(id)
                          return (
                            <Badge key={id} variant='outline'>
                              {`${name || ''} #${id}`.trim()}
                            </Badge>
                          )
                        })}
                      />
                    </div>
                  ))}
                {inherited.length > 0 && (
                  <div className='flex flex-wrap items-center gap-2'>
                    <Badge variant='secondary'>
                      {t('Blocked by organization')}
                    </Badge>
                    <BadgeListCell
                      expandable
                      max={2}
                      expandLabel={t('Blocked by organization')}
                      items={inherited}
                    />
                  </div>
                )}
              </div>
            )
          }
          return inlineEdit?.model === row.original.model ? (
            <PersonalPricingChannels
              edit={inlineEdit}
              candidates={candidates}
              disabled={disabled}
            />
          ) : (
            <BadgeListCell
              expandable
              max={2}
              expandLabel={t('Applicable channels')}
              items={row.original.channel_ids.map((id) => {
                let hint = availableModels.get(row.original.model)?.includes(id)
                  ? undefined
                  : t('Unavailable')
                if (organizationBlocks.get(row.original.model)?.includes(id)) {
                  hint = t('Blocked by organization')
                }
                return (
                  <Badge key={id} variant='outline'>
                    {names.get(id) || '#'} #{id}
                    {hint && ` · ${hint}`}
                  </Badge>
                )
              })}
            />
          )
        },
      },
      {
        id: 'ratio',
        header: t('Ratio'),
        meta: { mobileBadge: true },
        cell: ({ row }) =>
          inlineEdit?.model === row.original.model ? (
            <PersonalPricingRatio edit={inlineEdit} disabled={disabled} />
          ) : (
            <PricingRatioLabel ratio={row.original.ratio} />
          ),
      },
      {
        id: 'availability',
        header: t('Status'),
        cell: ({ row }) => {
          const models = ruleModels(row.original, families)
          const excluded = new Set(row.original.excluded_channel_ids)
          const available = row.original.scope
            ? models.filter((model) =>
                availableModels.get(model)?.some((id) => !excluded.has(id))
              ).length
            : row.original.channel_ids.filter((id) =>
                availableModels.get(row.original.model)?.includes(id)
              ).length
          let availability = t('Available')
          if (available === 0) {
            availability =
              excluded.size ||
              models.some((name) => organizationBlocks.has(name))
                ? t('No channels available for requests')
                : t('No available channels')
          } else if (row.original.scope === 'family') {
            availability = t('{{available}} of {{total}} models available', {
              available: formatNumber(available, locale),
              total: formatNumber(models.length, locale),
            })
          } else if (available < row.original.channel_ids.length) {
            availability = t('Some channels unavailable')
          }
          return (
            <div className='space-y-1'>
              {onToggle && (
                <PricingRuleSwitch
                  rule={row.original}
                  disabled={disabled || !!inlineEdit}
                  onToggle={onToggle}
                />
              )}
              {onToggle && row.original.disabled && <p>{t('Inherited')}</p>}
              {!(row.original.scope && row.original.disabled) && (
                <p>{availability}</p>
              )}
            </div>
          )
        },
      },
      {
        id: 'actions',
        header: t('Actions'),
        cell: ({ row }) =>
          inlineEdit?.model === row.original.model ? (
            <Button
              variant='ghost'
              disabled={disabled}
              onClick={inlineEdit.cancel}
            >
              {t('Cancel')}
            </Button>
          ) : (
            <div className='flex gap-2'>
              <Button
                variant='outline'
                disabled={disabled || !!inlineEdit}
                onClick={() => onEdit(row.original)}
              >
                {t('Edit')}
              </Button>
              <Button
                variant='ghost'
                disabled={disabled || !!inlineEdit}
                onClick={() => onDelete(row.original.model)}
              >
                {t('Delete')}
              </Button>
            </div>
          ),
      },
    ],
    [
      candidates,
      disabled,
      inlineEdit,
      onEdit,
      onDelete,
      onToggle,
      t,
      locale,
      families,
      availableModels,
      names,
      organizationBlocks,
    ]
  )
  const { table } = useDataTable({
    data: props.rules,
    columns,
    getRowId: (row) => row.model,
    enableRowSelection: false,
    withPaginationRowModel: false,
    columnVisibilityStorageKey: false,
    columnSizingStorageKey: false,
  })
  if (mobile) {
    return (
      <MobileCardList
        table={table}
        emptyTitle={t('No models configured')}
        emptyDescription={props.emptyDescription}
      />
    )
  }
  return (
    <DataTableView
      table={table}
      emptyTitle={t('No models configured')}
      emptyDescription={props.emptyDescription}
      emptyContent={
        props.compactEmpty ? (
          <p className='text-muted-foreground px-3 py-5 text-center text-sm'>
            {t('No models configured')}
          </p>
        ) : undefined
      }
    />
  )
}
