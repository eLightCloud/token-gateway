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
import { useMutation } from '@tanstack/react-query'
import { useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { ConfirmDialog } from '@/components/confirm-dialog'
import { StaticDataTable } from '@/components/data-table'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import {
  pricingRulesKey,
  type PricingConfig,
} from '@/features/realtime-pricing/api'
import { ruleSchema } from '@/features/realtime-pricing/lib/rule-schema'
import { FormNavigationGuard } from '@/features/system-settings/components/form-navigation-guard'
import { toIntlLocale } from '@/i18n/languages'
import { formatNumber } from '@/lib/format'

import {
  resellerPath,
  resellerRequest,
  type Config,
  type ConfigItem,
  type WorkspaceGrant,
} from './api'
import { ResellerConfigError } from './config-error'
import { ResellerRatioField } from './config-ratio-field'
import { CustomerPromotionHelp } from './customer-promotion'
import { CustomerRealtimeRateField } from './customer-rate-field'
import { formatPersonalRatio } from './format'
import {
  editCustomerModelRate,
  revokeDraftPricingChannel,
} from './lib/customer-pricing-draft'
import {
  authorizationChannelLabel,
  modelAuthorizationSetting,
  modelAuthorizationTableLayout,
} from './lib/model-authorization'
import {
  hasProcurementRatio,
  normalizeProcurementItem,
  procurementGrantKey,
} from './lib/procurement-grant'

const configItemKey = (item: ConfigItem) => `${item.model}:${item.channel_id}`

function isValidResellerRatio(value: string, maxRatio: number): boolean {
  return (
    value === '' ||
    (/^[0-9](\.[0-9]{1,6})?$/.test(value) &&
      Number(value) > 0 &&
      Number(value) <= maxRatio)
  )
}

export function ResellerConfigEditor({
  userID,
  admin,
  config,
  candidates,
  onSuccess,
  onReload,
  authorization = true,
  realtimePricing,
  procurement = false,
  onDirtyChange,
}: {
  userID: number
  admin: boolean
  onDirtyChange?: (dirty: boolean) => void
  authorization?: boolean
  realtimePricing?: PricingConfig
  procurement?: boolean
  config: Config
  candidates: WorkspaceGrant[]
  onSuccess: () => void
  onReload: () => Promise<void>
}) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const storedItems = config.items.map(modelAuthorizationSetting)
  const [items, setItems] = useState(storedItems)
  const [rules, setRules] = useState(realtimePricing?.items ?? [])
  const rulesByModel = new Map(rules.map((rule) => [rule.model, rule]))
  const submittedRules = rules.filter((rule) => rule.ratio !== '')
  const pricingChanged =
    !!realtimePricing &&
    pricingRulesKey(submittedRules) !== pricingRulesKey(realtimePricing.items)
  const invalidRules = submittedRules.some(
    (rule) => !ruleSchema.shape.ratio.safeParse(rule.ratio).success
  )
  const [filter, setFilter] = useState('')
  const [saved, setSaved] = useState(false)
  const hasInheritedRate = procurement || !admin
  const normalizedItems = hasInheritedRate
    ? items.map(normalizeProcurementItem)
    : items.map((item) => ({ ...item, ratio: item.ratio || '1' }))
  const dirty =
    !saved &&
    (pricingChanged ||
      (hasInheritedRate
        ? JSON.stringify(normalizedItems) !==
          JSON.stringify(storedItems.map(normalizeProcurementItem))
        : JSON.stringify(items) !== JSON.stringify(storedItems)))
  useEffect(() => {
    onDirtyChange?.(dirty)
  }, [dirty, onDirtyChange])
  const maxRatio = hasInheritedRate ? 5 : 2
  let rateHeading = t('Customer rate')
  if (admin) {
    rateHeading = procurement ? t('Settlement rate') : t('Personal ratio')
  }
  let inheritedPlaceholder: string | undefined
  if (procurement) inheritedPlaceholder = t('Default (1×)')
  if (!admin) inheritedPlaceholder = t('Use settlement rate')
  const invalidItems = items.filter(
    (item) => !isValidResellerRatio(item.ratio, maxRatio)
  )
  const preview = useMutation({
    meta: { errorToast: false },
    mutationFn: () =>
      resellerRequest<{
        affected_customers: number
        newly_blocked_customers?: number
      }>(`${resellerPath(admin)}/${userID}/config/preview`, 'post', {
        expected_revision: config.revision,
        items: normalizedItems,
      }),
  })
  const mutation = useMutation({
    meta: { errorToast: false },
    mutationFn: () =>
      resellerRequest(`${resellerPath(admin)}/${userID}/config`, 'put', {
        expected_revision: config.revision,
        items: normalizedItems,
        ...(realtimePricing && {
          realtime_pricing: {
            expected_revision: realtimePricing.revision,
            items: submittedRules,
          },
        }),
      }),
    onSuccess: () => {
      setSaved(true)
      onSuccess()
    },
  })
  const affectedCustomers = preview.data?.affected_customers ?? 0
  const blockedCustomers = preview.data?.newly_blocked_customers ?? 0
  const originalGrants = new Set(
    config.items
      .filter(
        (item) => item.authorized || (procurement && hasProcurementRatio(item))
      )
      .map((item) =>
        procurement ? procurementGrantKey(item) : configItemKey(item)
      )
  )
  const currentGrants = new Set(
    items
      .filter(
        (item) => item.authorized || (procurement && hasProcurementRatio(item))
      )
      .map((item) =>
        procurement ? procurementGrantKey(item) : configItemKey(item)
      )
  )
  const grantsChanged =
    originalGrants.size !== currentGrants.size ||
    [...originalGrants].some((key) => !currentGrants.has(key))
  const scopedProcurementModels = new Set(
    procurement
      ? items.filter(hasProcurementRatio).map((item) => item.model)
      : []
  )
  const available = new Map(
    candidates.map((item) => [configItemKey(item), item])
  )
  const priceChannels = new Set(
    candidates
      .filter((item) => !item.outside_procurement_scope)
      .map(configItemKey)
  )
  const configured = new Map(
    config.items.map((item) => [configItemKey(item), item])
  )
  const drafts = new Map(items.map((item) => [configItemKey(item), item]))
  const busy = mutation.isPending || preview.isPending || preview.isSuccess
  const rows = [
    ...config.items
      .filter((item) => !authorization || !item.unavailable)
      .map(
        (item) =>
          drafts.get(configItemKey(item)) ?? modelAuthorizationSetting(item)
      ),
    ...candidates
      .filter((candidate) => !configured.has(configItemKey(candidate)))
      .map(
        (candidate) =>
          drafts.get(configItemKey(candidate)) ?? {
            model: candidate.model,
            channel_id: candidate.channel_id,
            authorized: false,
            ratio: '1',
          }
      ),
  ]
  function update(row: ConfigItem, changed: Partial<ConfigItem>) {
    setSaved(false)
    if (realtimePricing && changed.authorized === false) {
      setRules((draft) =>
        revokeDraftPricingChannel(draft, realtimePricing.items, row)
      )
    }
    const key = configItemKey(row)
    setItems((previous) => [
      ...previous.filter((item) => configItemKey(item) !== key),
      { ...row, ...changed },
    ])
  }
  return (
    <div className='space-y-4'>
      <FormNavigationGuard when={dirty} />
      {!admin && <CustomerPromotionHelp />}
      {realtimePricing && (
        <p className='text-muted-foreground text-sm'>
          {t(
            'A model shares one customer rate across its pricing channels. Clear the rate to restore settlement pricing for the model.'
          )}
        </p>
      )}
      {admin && (
        <p className='text-muted-foreground text-sm'>
          {t(
            'Ratios must be greater than 0 and at most {{max}}, with up to six decimal places. Missing ratios use 1.',
            { max: maxRatio }
          )}
        </p>
      )}
      {procurement && (
        <p className='text-muted-foreground text-sm'>
          {t(
            'A model with configured procurement ratios can only use authorized channels with a ratio set. Enter 1 for an explicit base rate, or clear the field to use the default.'
          )}
        </p>
      )}
      <div className='max-w-md space-y-2'>
        <Label htmlFor='config-model-search'>{t('Search models')}</Label>
        <Input
          id='config-model-search'
          value={filter}
          onChange={(event) => setFilter(event.target.value)}
        />
      </div>
      <StaticDataTable
        {...(authorization &&
          modelAuthorizationTableLayout(
            admin
              ? t('Model authorization and ratios')
              : t('Model authorization and discounts')
          ))}
        data={rows.filter((row) => row.model.includes(filter))}
        getRowKey={configItemKey}
        emptyContent={t('No models available')}
        columns={[
          { id: 'model', header: t('Model'), cell: (row) => row.model },
          {
            id: 'channel',
            header: t('Channel'),
            cell: (row) => {
              if (!authorization) return String(row.channel_id)
              const key = configItemKey(row)
              return authorizationChannelLabel(
                row.channel_id,
                available.get(key)?.channel_name ??
                  configured.get(key)?.channel_name
              )
            },
          },
          {
            id: 'authorized',
            header: t('Authorized'),
            cell: (row) =>
              authorization ? (
                <Checkbox
                  aria-label={t('Authorize {{model}} channel {{channel}}', {
                    model: row.model,
                    channel: row.channel_id,
                  })}
                  checked={row.authorized}
                  disabled={
                    busy ||
                    (!row.authorized && !available.has(configItemKey(row)))
                  }
                  onCheckedChange={(checked) =>
                    update(row, { authorized: checked })
                  }
                />
              ) : (
                '—'
              ),
          },
          {
            id: 'ratio',
            header: rateHeading,
            cell: (row) =>
              realtimePricing ? (
                <CustomerRealtimeRateField
                  row={row}
                  offer={available.get(configItemKey(row))}
                  rule={rulesByModel.get(row.model)}
                  disabled={busy}
                  onChange={(ratio) => {
                    setSaved(false)
                    const authorizedChannels = items
                      .filter(
                        (item) =>
                          item.model === row.model &&
                          item.authorized &&
                          priceChannels.has(configItemKey(item))
                      )
                      .map((item) => item.channel_id)
                    setRules((draft) =>
                      editCustomerModelRate(
                        draft,
                        row,
                        ratio,
                        authorizedChannels
                      )
                    )
                  }}
                />
              ) : (
                <ResellerRatioField
                  item={row}
                  invalid={!isValidResellerRatio(row.ratio, maxRatio)}
                  maxRatio={maxRatio}
                  inheritedPlaceholder={inheritedPlaceholder}
                  disabled={
                    busy || (!admin && !priceChannels.has(configItemKey(row)))
                  }
                  onChange={(ratio) =>
                    update(
                      row,
                      hasInheritedRate
                        ? { ratio, ratio_configured: ratio !== '' }
                        : { ratio }
                    )
                  }
                />
              ),
          },
          ...(!admin
            ? [
                {
                  id: 'settlementRate',
                  header: t('Settlement rate'),
                  cell: (row: ConfigItem) => {
                    const grant = available.get(configItemKey(row))
                    return grant && !grant.outside_procurement_scope
                      ? `${formatPersonalRatio(grant.ratio, locale)}×`
                      : '—'
                  },
                },
              ]
            : []),
          {
            id: 'effective',
            header: t('Effective status'),
            cell: (row) => {
              if (!authorization) return '—'
              if (!available.has(configItemKey(row))) {
                if (admin) {
                  return t(
                    'Model removed from channel. Configuration retained.'
                  )
                }
                return t('Parent authorization revoked; configuration retained')
              }
              if (
                !realtimePricing &&
                !isValidResellerRatio(row.ratio, maxRatio)
              ) {
                return '—'
              }
              if (
                row.authorized &&
                (available.get(configItemKey(row))?.outside_procurement_scope ||
                  (scopedProcurementModels.has(row.model) &&
                    !hasProcurementRatio(row)))
              ) {
                return t('Outside procurement channel scope')
              }
              const rule = rulesByModel.get(row.model)
              if (
                row.authorized &&
                rule &&
                rule.ratio &&
                !rule.disabled &&
                !rule.channel_ids.includes(row.channel_id)
              ) {
                return t('Outside pricing rule')
              }
              return row.authorized ? t('Effective') : t('Not authorized')
            },
          },
        ]}
      />
      {invalidItems.some((item) => !item.model.includes(filter)) && (
        <p role='alert'>{t('Clear the search to see invalid ratios.')}</p>
      )}
      <ResellerConfigError
        error={mutation.error ?? preview.error}
        onReload={onReload}
      />
      <ConfirmDialog
        open={preview.isSuccess}
        onOpenChange={(open) => {
          if (!open) preview.reset()
        }}
        title={t('Confirm authorization changes')}
        desc={t(
          '{{count}} customers will be affected. Revoked configurations are retained and become effective again when authorization is restored.',
          {
            count: affectedCustomers,
            replace: { count: formatNumber(affectedCustomers, locale) },
          }
        )}
        isLoading={mutation.isPending}
        handleConfirm={() => {
          preview.reset()
          mutation.mutate()
        }}
      >
        {blockedCustomers > 0 && (
          <p role='alert' className='text-sm'>
            {t(
              '{{count}} customers will lose all eligible procurement channels for at least one model.',
              {
                count: blockedCustomers,
                replace: { count: formatNumber(blockedCustomers, locale) },
              }
            )}
          </p>
        )}
      </ConfirmDialog>
      <Button
        disabled={!dirty || invalidItems.length > 0 || invalidRules || busy}
        onClick={() =>
          admin && authorization && grantsChanged
            ? preview.mutate()
            : mutation.mutate()
        }
      >
        {t('Save changes')}
      </Button>
    </div>
  )
}
