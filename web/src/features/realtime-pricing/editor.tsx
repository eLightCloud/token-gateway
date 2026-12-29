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
import {
  useMutation,
  useQuery,
  useQueryClient,
  type QueryKey,
} from '@tanstack/react-query'
import { ChevronDown } from 'lucide-react'
import { useCallback, useEffect, useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { ConfirmDialog } from '@/components/confirm-dialog'
import { StaticDataTable } from '@/components/data-table'
import { Button } from '@/components/ui/button'
import {
  Collapsible,
  CollapsibleContent,
  CollapsibleTrigger,
} from '@/components/ui/collapsible'
import { Input } from '@/components/ui/input'
import { ResellerConfigError } from '@/features/reseller/config-error'
import {
  ResellerQueryStatus,
  ResellerTimestamp,
} from '@/features/reseller/shared'
import { FormNavigationGuard } from '@/features/system-settings/components/form-navigation-guard'
import { toIntlLocale } from '@/i18n/languages'
import { formatNumber } from '@/lib/format'
import { ROLE } from '@/lib/roles'
import {
  getServerErrorSources,
  getServerErrorStatus,
} from '@/lib/server-error-message'
import { useAuthStore } from '@/stores/auth-store'

import {
  getPricing,
  pricingRulesKey,
  migratePricing,
  previewPricing,
  savePricing,
  type PricingMode,
  type PricingRule,
  type PricingWorkspace,
} from './api'
import { DiscountDialog } from './discount-dialog'
import { GroupPricingPreview } from './group-pricing-preview'
import {
  blockedPersonalSelections,
  unavailablePricingScopes,
} from './group-pricing-status'
import { PricingHistory } from './history'
import { discountDraft } from './lib/discount-channels'
import { conflictingModels, discountPreview } from './lib/discounts'
import { PersonalPricingModelPicker } from './personal-rule-editor'
import { PricingModeSelector } from './pricing-mode'
import { PricingRuleDialog } from './rule-dialog'
import { PricingRulesTable } from './rules-table'
import { pricingSourceLabel, pricingMigrationReason } from './source'
import { usePersonalRuleEditor } from './use-personal-rule-editor'

export function RealtimePricingEditor(props: {
  subject: 'user' | 'organization'
  subjectID: number
  onDirtyChange?: (dirty: boolean) => void
}) {
  const { t } = useTranslation()
  const viewer = useAuthStore((s) => s.auth.user?.id)
  const queryKey = ['realtime-pricing', viewer, props.subject, props.subjectID]
  const query = useQuery({
    queryKey,
    queryFn: () => getPricing(props.subject, props.subjectID),
    refetchOnWindowFocus: true,
    refetchOnReconnect: true,
    meta: { errorToast: false },
  })
  const denied =
    getServerErrorStatus(query.error) === 403 ||
    getServerErrorSources(query.error).some(
      (source) => source.code === 'RESELLER_FORBIDDEN'
    )
  return (
    <section className='space-y-4'>
      <ResellerQueryStatus
        pending={query.isPending}
        error={query.isError && !denied}
        retry={() => void query.refetch()}
      />
      {denied && (
        <p role='alert'>
          {t('You do not have permission to manage realtime pricing.')}
        </p>
      )}
      {query.data && !denied && (
        <PricingDraft
          key={`${viewer}:${props.subject}:${props.subjectID}:${query.data.phase}`}
          {...props}
          data={query.data}
          queryKey={queryKey}
          reload={async () => {
            const result = await query.refetch()
            if (result.isError || !result.data) throw result.error
            return result.data
          }}
        />
      )}
    </section>
  )
}

function PricingDraft(props: {
  subject: 'user' | 'organization'
  subjectID: number
  data: PricingWorkspace
  queryKey: QueryKey
  reload: () => Promise<PricingWorkspace>
  onDirtyChange?: (dirty: boolean) => void
}) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const viewer = useAuthStore((s) => s.auth.user)
  const client = useQueryClient()
  const [baseline, setBaseline] = useState(props.data.config)
  const [items, setItems] = useState(props.data.config.items)
  const [mode, setMode] = useState<PricingMode>(baseline.mode ?? 'channels')
  const discounts = mode === 'discounts'
  const switching = mode !== (baseline.mode ?? 'channels')
  const requestMode =
    props.data.families || baseline.mode || switching ? mode : undefined
  const personal = props.subject === 'user'
  const personalRule = usePersonalRuleEditor(items)
  const draft = personal ? personalRule.items : items
  const [filter, setFilter] = useState('')
  const [editing, setEditing] = useState<PricingRule | null>(null)
  const [creating, setCreating] = useState(false)
  const [deleting, setDeleting] = useState<string | null>(null)
  const [history, setHistory] = useState(false)
  const [migrationConfirm, setMigrationConfirm] = useState<string | null>(null)
  const draftKey = pricingRulesKey(draft)
  const savedItems = switching
    ? (baseline.inactive_items ?? [])
    : baseline.items
  const rulesChanged = draftKey !== pricingRulesKey(savedItems)
  const dirty = switching || rulesChanged
  const conflicts = discounts
    ? conflictingModels(draft, props.data.families ?? [])
    : []
  const [modalDirty, setModalDirty] = useState(false)
  const blocked = props.data.phase !== 'active'
  const save = useMutation({
    mutationFn: (rules: PricingRule[]) =>
      savePricing(
        props.subject,
        props.subjectID,
        baseline.revision,
        rules,
        requestMode
      ),
    meta: { errorToast: false },
    onSuccess: (config) => {
      setBaseline(config)
      setMode(config.mode ?? 'channels')
      setItems(config.items)
      if (personal) {
        personalRule.cancel()
        client.setQueryData<PricingWorkspace>(props.queryKey, (current) =>
          current && current.config.revision <= config.revision
            ? { ...current, config }
            : current
        )
      }
      const refresh = Promise.all([
        client.invalidateQueries({ queryKey: ['realtime-preview'] }),
        client.invalidateQueries({ queryKey: ['reseller'] }),
        client.invalidateQueries({ queryKey: ['realtime-pricing'] }),
      ])
      if (!personal) return refresh
    },
  })
  const [pendingRules, setPendingRules] = useState<PricingRule[] | null>(null)
  const savePreview = useMutation({
    mutationFn: async (rules: PricingRule[]) => {
      const preview = await previewPricing(
        props.subject,
        props.subjectID,
        rules,
        requestMode
      )
      const blockedSelections =
        personal && !discounts ? blockedPersonalSelections(preview, rules) : []
      return { rules, preview, blockedSelections }
    },
    meta: { errorToast: false },
    onSuccess: ({ rules, preview, blockedSelections }) => {
      if (
        switching ||
        unavailablePricingScopes(preview).length ||
        blockedSelections.length
      ) {
        setPendingRules(rules)
      } else {
        save.mutate(rules)
      }
    },
  })
  const migration = useMutation({
    mutationFn: (action: string) => migratePricing(action),
    meta: { errorToast: false },
    onSuccess: async () => {
      await client.invalidateQueries({ queryKey: ['realtime-pricing'] })
      await client.invalidateQueries({ queryKey: ['realtime-preview'] })
      await client.invalidateQueries({ queryKey: ['reseller'] })
    },
  })
  const migrationReload = useMutation({
    mutationFn: props.reload,
    meta: { errorToast: false },
    onSuccess: () => migration.reset(),
  })
  const preview = useQuery({
    queryKey: [
      'realtime-preview',
      viewer?.id,
      props.subject,
      props.subjectID,
      props.data.config.revision,
      requestMode,
      personal ? null : draftKey,
    ],
    queryFn: () =>
      previewPricing(props.subject, props.subjectID, items, requestMode),
    enabled: !blocked && !personal,
    staleTime: 0,
    refetchOnWindowFocus: true,
    refetchOnReconnect: true,
    refetchInterval: 30_000,
    meta: { errorToast: false },
  })
  const serverRevision = Math.max(
    props.data.config.revision,
    (personal ? undefined : preview.data?.organization_revision) ?? 0
  )
  const revisionError =
    serverRevision !== baseline.revision
      ? {
          code: 'RESELLER_REVISION_CONFLICT',
          data: { revision: serverRevision },
        }
      : undefined
  const reload = async () => {
    const data = await props.reload()
    setBaseline(data.config)
    setMode(data.config.mode ?? 'channels')
    setItems(data.config.items)
    personalRule.cancel()
    setEditing(null)
    setModalDirty(false)
    save.reset()
    await client.invalidateQueries({ queryKey: ['realtime-preview'] })
  }
  const editRule = useCallback((rule: PricingRule) => {
    setCreating(false)
    setEditing({ ...rule, channel_ids: [...rule.channel_ids] })
  }, [])
  const toggleRule = useCallback((model: string, enabled: boolean) => {
    setItems((old) =>
      old.map((rule) =>
        rule.model === model ? { ...rule, disabled: !enabled } : rule
      )
    )
  }, [])
  const filteredRules = useMemo(
    () =>
      items.filter(
        (r) =>
          r.model.toLowerCase().includes(filter.toLowerCase()) ||
          (r.scope === 'family' &&
            props.data.families
              ?.find((f) => f.key === r.model)
              ?.models.some((m) =>
                m.toLowerCase().includes(filter.toLowerCase())
              ))
      ),
    [items, filter, props.data.families]
  )
  const onDirtyChange = props.onDirtyChange
  useEffect(() => {
    onDirtyChange?.(dirty || modalDirty)
  }, [dirty, modalDirty, onDirtyChange])
  const models = useMemo(
    () =>
      [
        ...new Set(
          [
            ...props.data.candidates.flatMap((c) => c.models.split(',')),
            ...items.filter((r) => r.scope !== 'family').map((r) => r.model),
          ].filter(Boolean)
        ),
      ].sort(),
    [props.data.candidates, items]
  )
  const busy = blocked || save.isPending || savePreview.isPending
  const unavailable = unavailablePricingScopes(savePreview.data?.preview)
  const blockedSelections = savePreview.data?.blockedSelections ?? []
  const showPreviewChannels =
    !discounts ||
    preview.data?.rows.some((row) => row.excluded || row.source === 'system')
  const closeEditor = () => {
    setEditing(null)
    setModalDirty(false)
  }
  return (
    <div className='space-y-2'>
      <FormNavigationGuard when={dirty || modalDirty} />
      <Collapsible>
        <div className='flex flex-wrap items-center justify-between gap-2'>
          <h3 className='font-medium'>{t('Realtime model pricing')}</h3>
          <CollapsibleTrigger
            render={
              <Button
                type='button'
                variant='ghost'
                size='sm'
                className='group'
              />
            }
          >
            {t('Pricing rules')}
            <ChevronDown
              data-icon='inline-end'
              aria-hidden='true'
              className='group-aria-expanded:rotate-180'
            />
          </CollapsibleTrigger>
        </div>
        <CollapsibleContent className='space-y-1 pt-1'>
          {!discounts && (
            <p className='text-muted-foreground text-xs'>
              {t(
                'A model with an enabled pricing rule can only use the channels selected in that rule.'
              )}
              {props.subject === 'user' && (
                <>
                  {' '}
                  {t(
                    'Personal rules set the model rate and channel selection. Organization blocks still apply. Disabling the personal rule restores inherited pricing and routing.'
                  )}
                </>
              )}
            </p>
          )}
          <p className='text-muted-foreground text-xs'>
            {t(
              'Ratios must be greater than 0 and at most 5, with up to two decimal places. Trusted requests retain existing pre-consumption bypass.'
            )}
          </p>
        </CollapsibleContent>
      </Collapsible>
      {blocked && (
        <div className='flex flex-wrap items-center justify-between gap-x-3 gap-y-2 rounded-lg border px-3 py-2 text-sm'>
          <p role='status'>
            {t(
              'Realtime pricing is not active. Existing personal ratios remain in effect.'
            )}
          </p>
          {viewer?.role === ROLE.SUPER_ADMIN && (
            <div className='flex flex-wrap gap-2'>
              <Button
                disabled={migration.isPending}
                onClick={() =>
                  setMigrationConfirm(
                    props.data.phase === 'legacy' ? 'freeze' : 'activate'
                  )
                }
              >
                {props.data.phase === 'legacy'
                  ? t('Freeze legacy consumption pricing')
                  : t('Validate migration and activate')}
              </Button>
              {props.data.phase === 'frozen' && (
                <Button
                  variant='outline'
                  disabled={migration.isPending}
                  onClick={() => setMigrationConfirm('resume')}
                >
                  {t('Resume legacy configuration')}
                </Button>
              )}
            </div>
          )}
        </div>
      )}
      <ConfirmDialog
        open={migrationConfirm !== null}
        onOpenChange={(open) => {
          if (!open) setMigrationConfirm(null)
        }}
        title={t('Confirm pricing migration')}
        desc={t(
          'Back up the configuration and confirm that all instances support this release. Activation migrates personal pricing rules. Conflicts prevent activation.'
        )}
        handleConfirm={() => {
          if (migrationConfirm) migration.mutate(migrationConfirm)
          setMigrationConfirm(null)
        }}
      />
      {migration.data?.conflicts.map((c) => (
        <p
          role='alert'
          key={`${c.user_id}:${c.model}:${c.channel_id}:${c.reason}`}
        >
          #{c.user_id} · {c.model} · #{c.channel_id} · {c.ratio} ·{' '}
          {pricingMigrationReason(c.reason, t)}
        </p>
      ))}
      {migration.error && (
        <div role='alert' className='space-y-2'>
          <p>
            {t(
              'Migration could not be confirmed. Reload to check the current phase before retrying.'
            )}
          </p>
          <Button
            variant='outline'
            disabled={migrationReload.isPending}
            onClick={() => migrationReload.mutate()}
          >
            {t('Reload configuration')}
          </Button>
        </div>
      )}
      <ResellerConfigError
        error={save.error ?? revisionError}
        onReload={reload}
      />
      {props.data.families && !blocked && (
        <PricingModeSelector
          mode={mode}
          disabled={busy}
          dirty={rulesChanged}
          onChange={(next) => {
            setMode(next)
            setItems(
              next === (baseline.mode ?? 'channels')
                ? baseline.items
                : (baseline.inactive_items ?? [])
            )
            setFilter('')
            personalRule.cancel()
            savePreview.reset()
            save.reset()
          }}
        />
      )}
      {personal && !discounts ? (
        <PersonalPricingModelPicker
          models={models}
          rules={items}
          disabled={busy || !!personalRule.edit}
          onSelect={personalRule.begin}
        />
      ) : (
        <div className='flex flex-wrap gap-2'>
          <Input
            aria-label={t('Search models')}
            placeholder={t('Search models')}
            value={filter}
            onChange={(e) => setFilter(e.target.value)}
            className='max-w-sm'
          />
          <Button
            disabled={busy}
            onClick={() => {
              setCreating(true)
              setEditing({ model: '', ratio: '1', channel_ids: [] })
            }}
          >
            {discounts ? t('Batch discounts') : t('Add model')}
          </Button>
        </div>
      )}
      <PricingRulesTable
        rules={personal && !discounts ? draft : filteredRules}
        candidates={props.data.candidates}
        families={props.data.families}
        disabled={busy}
        emptyDescription={
          personal && !discounts ? t('Type a model name to add it') : undefined
        }
        compactEmpty={!personal || discounts}
        inlineEdit={personal ? personalRule.edit : undefined}
        onEdit={personal && !discounts ? personalRule.begin : editRule}
        onDelete={setDeleting}
        onToggle={props.subject === 'user' ? toggleRule : undefined}
      />
      {conflicts.length > 0 && (
        <p role='alert' className='text-destructive text-sm break-all'>
          {t(
            'Disable either the family discount or the individual discount for {{models}}.',
            { models: conflicts.join(', ') }
          )}
        </p>
      )}
      <ConfirmDialog
        open={deleting !== null}
        onOpenChange={(open) => {
          if (!open) setDeleting(null)
        }}
        title={t('Restore inherited pricing')}
        desc={
          props.subject === 'user'
            ? t(
                'After saving, this model inherits the organization rule if one exists. Otherwise it uses default pricing and routing.'
              )
            : t(
                'After saving, members without a personal rule for this model use default pricing and routing.'
              )
        }
        handleConfirm={() => {
          setItems((old) => old.filter((r) => r.model !== deleting))
          setDeleting(null)
        }}
      />
      <ConfirmDialog
        open={pendingRules !== null}
        onOpenChange={(open) => {
          if (!open) setPendingRules(null)
        }}
        title={switching ? t('Switch pricing mode?') : t('Confirm changes')}
        desc={
          <div className='flex flex-col gap-2'>
            {switching && (
              <p>
                {discounts
                  ? t(
                      'Saving activates the discounts, channel blocks and discount exclusions in this mode. Switch back to restore the selected-channel rules.'
                    )
                  : t(
                      'Saving pauses all-channel discounts, channel blocks and discount exclusions. The selected-channel rules and their routing restrictions will apply again.'
                    )}
              </p>
            )}
            {switching && pendingRules?.length === 0 && (
              <p>
                {t('This mode has no rules. All models will inherit pricing.')}
              </p>
            )}
            {blockedSelections.length > 0 && (
              <div>
                <p>
                  {t(
                    'The organization blocks these selected channels. Requests cannot use them.'
                  )}
                </p>
                <ul className='max-h-40 overflow-auto break-all'>
                  {blockedSelections.map((row) => {
                    const channel = props.data.candidates.find(
                      (c) => c.id === row.channel_id
                    )
                    return (
                      <li key={`${row.model}:${row.channel_id}`}>
                        {row.model} · {channel?.name} #{row.channel_id}
                      </li>
                    )
                  })}
                </ul>
              </div>
            )}
            {unavailable.length > 0 && (
              <p className='max-h-40 overflow-auto break-all'>
                {discounts
                  ? t(
                      'Requests for {{models}} will fail when these rules apply because no channels are available. Save anyway?',
                      { models: unavailable.join(', ') }
                    )
                  : t(
                      'No eligible channels for {{models}}. You can still save these rules.',
                      { models: unavailable.join(', ') }
                    )}
              </p>
            )}
          </div>
        }
        handleConfirm={() => {
          if (pendingRules) save.mutate(pendingRules)
          setPendingRules(null)
        }}
      />
      {savePreview.isError && (
        <ResellerQueryStatus
          pending={false}
          error
          retry={() => savePreview.mutate(draft)}
        />
      )}
      <Button
        disabled={
          busy ||
          !dirty ||
          conflicts.length > 0 ||
          editing !== null ||
          (personal && !personalRule.isValid)
        }
        onClick={() => savePreview.mutate(draft)}
      >
        {save.isPending ? t('Saving...') : t('Save changes')}
      </Button>
      {dirty && <p role='status'>{t('Unsaved changes')}</p>}
      {personal && !dirty && save.isSuccess && (
        <p role='status'>{t('Saved successfully')}</p>
      )}
      {editing && discounts && (
        <DiscountDialog
          rule={creating ? undefined : editing}
          rules={items}
          families={props.data.families ?? []}
          models={models}
          candidates={props.data.candidates}
          onDirtyChange={setModalDirty}
          onClose={closeEditor}
          onApply={(rules) => {
            setItems(discountDraft(rules, savedItems))
            setFilter('')
            closeEditor()
          }}
        />
      )}
      {editing && !discounts && (
        <PricingRuleDialog
          key={`${creating}:${editing.model}`}
          rule={editing}
          configuredRules={items}
          onSelectConfigured={editRule}
          creating={creating}
          models={models}
          candidates={props.data.candidates}
          onDirtyChange={setModalDirty}
          onClose={closeEditor}
          onApply={(rule) => {
            setItems((old) =>
              old.some((r) => r.model === rule.model)
                ? old.map((r) => (r.model === rule.model ? rule : r))
                : [...old, rule]
            )
            closeEditor()
          }}
        />
      )}
      {!blocked && !personal && (
        <section className='space-y-2'>
          <h4 className='font-medium'>{t('Organization default discounts')}</h4>
          <ResellerQueryStatus
            pending={preview.isPending}
            error={preview.isError}
            retry={() => void preview.refetch()}
          />
          {preview.data && !preview.isError && (
            <>
              <div className='text-muted-foreground space-y-1 text-sm'>
                <p>
                  <ResellerTimestamp value={preview.data.generated_at} />
                </p>
                <p>
                  <span>
                    {t('Organization revision {{revision}}', {
                      revision: formatNumber(
                        preview.data.organization_revision,
                        locale
                      ),
                    })}
                  </span>
                </p>
                {preview.data.organization_id > 0 && (
                  <p>
                    {t('Organization #{{id}}', {
                      id: preview.data.organization_id,
                    })}
                  </p>
                )}
              </div>
              <StaticDataTable
                data={
                  showPreviewChannels
                    ? preview.data.rows
                    : discountPreview(preview.data.rows)
                }
                getRowKey={(r) => `${r.model}:${r.channel_id}`}
                emptyContent={t('No results')}
                columns={[
                  { id: 'model', header: t('Model'), cell: (r) => r.model },
                  ...(showPreviewChannels
                    ? [
                        {
                          id: 'channel',
                          header: t('Channel'),
                          cell: (r: { channel_id: number }) => {
                            const name = props.data.candidates.find(
                              (c) => c.id === r.channel_id
                            )?.name
                            if (!name) return `#${r.channel_id}`
                            return discounts ? `${name} #${r.channel_id}` : name
                          },
                        },
                      ]
                    : []),
                  {
                    id: 'ratio',
                    header: t('Ratio'),
                    cell: (r) =>
                      r.excluded
                        ? '—'
                        : `${formatNumber(Number(r.ratio), locale)}×`,
                  },
                  {
                    id: 'availability',
                    header: t('Effective status'),
                    cell: (r) => {
                      if (r.excluded) return t('Blocked by rule')
                      return r.unavailable ? t('Unavailable') : t('Effective')
                    },
                  },
                  {
                    id: 'source',
                    header: t('Pricing source'),
                    cell: (r) => {
                      return r.excluded ? '—' : pricingSourceLabel(r.source, t)
                    },
                  },
                ]}
              />
              <GroupPricingPreview groups={preview.data.group_status} />
            </>
          )}
        </section>
      )}
      <Button variant='outline' onClick={() => setHistory((old) => !old)}>
        {t('Configuration history')}
      </Button>
      {history && (
        <PricingHistory
          entries={props.data.history}
          candidates={props.data.candidates}
        />
      )}
    </div>
  )
}
