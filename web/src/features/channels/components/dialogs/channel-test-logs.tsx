import { useTranslation } from 'react-i18next'

import { Dialog } from '@/components/dialog'
import { EmptyState } from '@/components/empty-state'
import { Button } from '@/components/ui/button'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { toIntlLocale } from '@/i18n/languages'
import { formatBillQuota } from '@/lib/billing-amount'
import { formatExactUSD, getCurrencyLabel } from '@/lib/currency'
import { formatNumber } from '@/lib/format'
import { ROLE } from '@/lib/roles'
import { useAuthStore } from '@/stores/auth-store'
import { useSystemConfigStore } from '@/stores/system-config-store'

import { formatResponseTime } from '../../lib'
import type { Channel, ChannelTestUsage } from '../../types'
import { ChannelTestHistory } from './channel-test-history'
import { ChannelTestLogTable } from './channel-test-log-table'

export type ChannelTestRecord = ChannelTestUsage & {
  model: string
  success: boolean
  responseTime?: number
}

export function ChannelTestUsageSummary(props: {
  usage: ChannelTestUsage
  responseTime?: number
}) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const isRoot = useAuthStore(
    (state) => state.auth.user?.role === ROLE.SUPER_ADMIN
  )
  const currency = useSystemConfigStore((state) => state.config.currency)
  function displayQuota(quota?: number) {
    if (quota == null) return '—'
    const amount = formatBillQuota(quota, locale)
    return currency.quotaDisplayType === 'TOKENS'
      ? t('{{amount}} quota', { amount })
      : amount
  }
  const usage = props.usage
  const hasTokens =
    usage.prompt_tokens != null || usage.completion_tokens != null
  return (
    <div className='grid gap-0.5 tabular-nums'>
      <div
        className='text-muted-foreground flex flex-wrap items-center gap-x-2'
        data-table-text='secondary'
      >
        {props.responseTime != null && (
          <span>{formatResponseTime(props.responseTime, t)}</span>
        )}
        {hasTokens ? (
          <span>
            {t('Input')} {formatNumber(usage.prompt_tokens, locale)} ·{' '}
            {t('Output')} {formatNumber(usage.completion_tokens, locale)}{' '}
            {t('Tokens')}
            {usage.tokens_estimated && ` (${t('Local estimate')})`}
          </span>
        ) : (
          t('No token usage reported')
        )}
      </div>
      <div className='flex flex-wrap gap-x-3'>
        <span>
          {t('Gateway estimate')} {displayQuota(usage.estimated_quota)}
        </span>
        <span>
          {t('Account charge')} {displayQuota(usage.charged_quota)}
        </span>
      </div>
      {isRoot && (
        <span className='text-muted-foreground' data-table-text='secondary'>
          {t('Upstream cost')}{' '}
          {usage.provider_cost_usd == null
            ? t('Not reported')
            : formatExactUSD(usage.provider_cost_usd, locale)}
        </span>
      )}
    </div>
  )
}

export function ChannelTestLogs(props: {
  channel: Channel
  entries: ChannelTestRecord[]
}) {
  const { t, i18n } = useTranslation()
  const isRoot = useAuthStore(
    (state) => state.auth.user?.role === ROLE.SUPER_ADMIN
  )
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const count = props.entries.length
  useSystemConfigStore((state) => state.config.currency)
  const unit = getCurrencyLabel()
  const current = <CurrentTests entries={props.entries} showProvider={isRoot} />
  return (
    <>
      <p className='text-muted-foreground me-auto self-center text-xs'>
        {t(
          'Channel tests do not debit your account. The provider may charge for requests.'
        )}
      </p>
      <Dialog
        title={t('Usage logs')}
        description={props.channel.name}
        descriptionClassName='wrap-anywhere'
        contentClassName='sm:max-w-5xl'
        trigger={
          <Button variant='outline'>
            {t('Usage logs')}
            {count > 0 && ` (${formatNumber(count, locale)})`}
          </Button>
        }
      >
        <p className='text-muted-foreground mb-3 text-sm'>
          {t(
            'Gateway estimates use the model price and group ratio. Channel tests do not debit your account.'
          )}{' '}
          ({unit === 'Tokens' ? t('Billing quota') : unit})
        </p>
        {isRoot ? (
          <Tabs defaultValue='current'>
            <TabsList>
              <TabsTrigger value='current'>{t('Current tests')}</TabsTrigger>
              <TabsTrigger value='history'>{t('Test history')}</TabsTrigger>
            </TabsList>
            <TabsContent value='current'>{current}</TabsContent>
            <TabsContent value='history'>
              <ChannelTestHistory channelId={props.channel.id} />
            </TabsContent>
          </Tabs>
        ) : (
          current
        )}
      </Dialog>
    </>
  )
}

function CurrentTests(props: {
  entries: ChannelTestRecord[]
  showProvider: boolean
}) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  if (!props.entries.length) {
    return (
      <EmptyState
        className='min-h-32'
        title={t('Run a model test to see its usage here.')}
      />
    )
  }
  let estimated = 0
  let subtotal = 0
  let charged = 0
  for (const entry of props.entries) {
    charged += entry.charged_quota
    if (entry.estimated_quota == null) continue
    estimated++
    subtotal += entry.estimated_quota
  }
  return (
    <div className='grid min-w-0 gap-3'>
      <div className='flex flex-wrap gap-x-5 gap-y-1 text-sm tabular-nums'>
        <span>
          {t('Estimated subtotal ({{estimated}}/{{total}} tests)', {
            estimated: formatNumber(estimated, locale),
            total: formatNumber(props.entries.length, locale),
          })}{' '}
          <strong>{estimated ? formatBillQuota(subtotal, locale) : '—'}</strong>
        </span>
        <span>
          {t('Total account charge')}{' '}
          <strong>{formatBillQuota(charged, locale)}</strong>
        </span>
      </div>
      <ChannelTestLogTable
        entries={props.entries}
        showProvider={props.showProvider}
      />
    </div>
  )
}
