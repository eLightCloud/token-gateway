import { useTranslation } from 'react-i18next'

import { CopyButton } from '@/components/copy-button'
import { compileBillingExpression } from '@/features/pricing/lib/billing-expression/parser'
import { evaluateBillingExpression } from '@/features/pricing/lib/billing-expression/runtime'
import { TIME_FUNCTIONS } from '@/features/pricing/lib/billing-expression/types'
import {
  BillingBreakdown,
  DetailsDialog,
  TokenBreakdown,
} from '@/features/usage-logs/components/dialogs/details-dialog'
import {
  DetailRow,
  DetailSection,
} from '@/features/usage-logs/components/dialogs/log-detail-layout'
import type { UsageLog } from '@/features/usage-logs/data/schema'
import {
  decodeBillingExprB64,
  isViolationFeeLog,
  parseLogOther,
} from '@/features/usage-logs/lib/format'
import type { LogOtherData } from '@/features/usage-logs/types'
import { toIntlLocale } from '@/i18n/languages'
import { formatNumber } from '@/lib/format'

import {
  formatCustomerBillUSD,
  formatPlatformBillUSD,
} from '../customer-bill-money'

function recordedExpressionAmount(expression: string, other: LogOtherData) {
  const compiled = compileBillingExpression(expression)
  if (
    compiled.status !== 'ready' ||
    !other.matched_tier ||
    TIME_FUNCTIONS.some((name) => compiled.functions.has(name)) ||
    compiled.functions.has('param') ||
    compiled.functions.has('header')
  ) {
    return undefined
  }
  const taskUsage =
    compiled.functions.has('u') || other.is_task || Boolean(other.task_id)
  if (
    taskUsage
      ? !other.usage_facts
      : !other.billing_tokens && other.fixed_price == null
  ) {
    return undefined
  }
  for (const variable of compiled.variables) {
    const value =
      variable === 'image_count'
        ? other.image_count
        : other.billing_tokens?.[variable]
    if (value == null || !Number.isFinite(value) || value < 0) return undefined
  }
  const result = evaluateBillingExpression(compiled, {
    tokens: other.billing_tokens,
    imageCount: other.image_count,
    usage: other.usage_facts,
    cnyExchangeRate: other.money_snapshot
      ? Number(other.money_snapshot.exchange_rate)
      : undefined,
  })
  if (
    result.status !== 'success' ||
    result.matchedTier !== other.matched_tier
  ) {
    return undefined
  }
  return taskUsage ? result.cost : result.cost / 1_000_000
}

export default function CustomerBillRequestBreakdown(props: {
  log: UsageLog
  requestId?: string
}) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const formatUSD = (value: number) =>
    formatCustomerBillUSD(value.toFixed(12), locale)
  const formatQuota = (quota: number) => formatPlatformBillUSD(quota, locale)
  const other = parseLogOther(props.log.other)
  const expression = decodeBillingExprB64(other?.expr_b64)
  const matchedRules = other?.request_rules?.filter((rule) => rule.matched)
  const violation = isViolationFeeLog(other)
  const canShowPricing =
    other &&
    !violation &&
    (other.billing_mode != null ||
      other.model_price != null ||
      other.model_ratio != null ||
      other.usage_facts != null ||
      other.admin_info != null)
  const logRequest =
    props.log.request_id !== props.requestId ? props.log.request_id : undefined
  const recordedQuota = props.log.type === 2 && Number.isFinite(props.log.quota)
  const expressionAmount =
    expression && other
      ? recordedExpressionAmount(expression, other)
      : undefined

  const billingSummary = (
    <section aria-label={t('Request usage and billing')} className='space-y-4'>
      <h3 className='text-sm font-semibold'>
        {t('Request usage and billing')}
      </h3>
      <div className='grid items-start gap-4 sm:grid-cols-2'>
        <div className='min-w-0 space-y-3'>
          <TokenBreakdown
            log={props.log}
            other={other}
            showAudio
            showVariableNames
          />
          {logRequest && (
            <DetailSection label={t('Request log ID')}>
              <div className='flex min-w-0 items-center gap-2'>
                <span className='min-w-0 font-mono text-xs wrap-anywhere'>
                  {logRequest}
                </span>
                <CopyButton
                  value={logRequest}
                  className='size-6'
                  aria-label={t('Copy {{label}}', {
                    label: t('Request log ID'),
                  })}
                />
              </div>
            </DetailSection>
          )}
        </div>
        <div className='min-w-0 space-y-3'>
          {canShowPricing ? (
            <BillingBreakdown
              other={other}
              isAdmin
              modelName={props.log.model_name}
              formatUSD={formatUSD}
            />
          ) : (
            <p className='text-muted-foreground rounded-lg border px-3 py-2.5 text-sm'>
              {t('No pricing snapshot is available for this request.')}
            </p>
          )}
          {other?.image_count !== undefined && (
            <DetailRow
              label={t('Billable image count')}
              value={formatNumber(other.image_count, locale)}
              mono
            />
          )}
          {matchedRules && matchedRules.length > 0 && (
            <DetailSection label={t('Matched request rules')}>
              <p className='font-mono text-xs wrap-anywhere whitespace-pre-line'>
                {matchedRules
                  .map(
                    (rule) =>
                      `×${formatNumber(rule.multiplier, locale)}  ${rule.cond}`
                  )
                  .join('\n')}
              </p>
            </DetailSection>
          )}
          {recordedQuota && (
            <DetailSection label={t('Recorded billing quota')}>
              {!violation && (
                <DetailRow
                  label={t('Recorded consumption amount')}
                  value={formatQuota(props.log.quota)}
                  mono
                />
              )}
              <DetailRow
                label={t('Quota')}
                value={formatNumber(props.log.quota, locale)}
                mono
              />
            </DetailSection>
          )}
        </div>
      </div>
      {expression && (
        <DetailSection label={t('Billing expression')}>
          <code className='block font-mono text-xs leading-relaxed wrap-anywhere'>
            {expression}
          </code>
          {expressionAmount !== undefined && (
            <p className='text-muted-foreground pt-1 text-xs'>
              {t('Expression subtotal before settlement adjustments')}{' '}
              <strong className='text-foreground tabular-nums'>
                {formatUSD(expressionAmount)}
              </strong>
            </p>
          )}
        </DetailSection>
      )}
    </section>
  )
  return (
    <DetailsDialog
      log={props.log}
      isAdmin
      isRoot
      open
      embedded
      billingSummary={billingSummary}
      billingAmountFormat={{ formatQuota, formatUSD }}
    />
  )
}
