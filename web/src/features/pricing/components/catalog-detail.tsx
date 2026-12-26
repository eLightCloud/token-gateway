import { ChevronDown, Code2 } from 'lucide-react'
import { useState, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'

import { ModelAnnouncement } from '@/components/announcements/product-updates'
import { CopyButton } from '@/components/copy-button'
import { StaticDataTable } from '@/components/data-table'
import { DetailSheet } from '@/components/lighting/detail-sheet'
import { Button } from '@/components/ui/button'
import {
  Collapsible,
  CollapsibleContent,
  CollapsibleTrigger,
} from '@/components/ui/collapsible'
import { Input } from '@/components/ui/input'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { toIntlLocale } from '@/i18n/languages'
import { formatNumber } from '@/lib/format'

import { useCanViewModelPerformance } from '../hooks/use-can-view-model-performance'
import { useQuote, type CatalogPrices } from '../hooks/use-catalog-prices'
import { catalogEndpoints } from '../lib/catalog-api'
import {
  catalogAmount,
  estimateText,
  standardRate,
  unitAmount,
  type Rate,
  type CatalogQuote,
} from '../lib/catalog-prices'
import { parseTags } from '../lib/filters'
import { withPluginPricing } from '../lib/plugin-pricing'
import type { PricingData, PricingModel, TokenUnit } from '../types'
import { CatalogApi } from './catalog-api'
import { CatalogPerformance } from './catalog-performance'
import { BillingLabel, PriceLabel, RateBadge } from './catalog-quote'
import { CatalogIdentity } from './catalog-results'
import {
  DynamicPricingBreakdown,
  PricingTierCondition,
} from './dynamic-pricing-breakdown'

import './catalog-v2.css'

type DetailProps = {
  model: PricingModel
  prices: CatalogPrices
  tokenUnit: TokenUnit
  endpointMap: PricingData['supported_endpoint']
  initialEndpoint?: string
  initialTab?: 'performance' | 'api' | 'price'
  apiFirst?: boolean
  onClose?: () => void
  children?: ReactNode
}

function Expand({ label, children }: { label: string; children: ReactNode }) {
  return (
    <Collapsible className='rounded-xl border'>
      <CollapsibleTrigger className='flex w-full cursor-pointer items-center justify-between gap-3 px-4 py-3 text-left font-medium'>
        {label}
        <ChevronDown className='size-4' />
      </CollapsibleTrigger>
      <CollapsibleContent className='min-w-0 overflow-auto px-4 pb-4'>
        {children}
      </CollapsibleContent>
    </Collapsible>
  )
}

function Estimate({ quote, rate }: { quote: CatalogQuote; rate: Rate }) {
  const { t } = useTranslation()
  const [counts, setCounts] = useState(['1000', '500', '0'])
  const labels = [
    t('Input tokens'),
    t('Output tokens'),
    t('Cached input tokens'),
  ]
  const [input, output, cache] = counts.map((value) =>
    value === '' ? Number.NaN : Number(value)
  )
  const amount = estimateText(
    quote,
    input,
    quote.output ? output : 0,
    quote.cache ? cache : 0
  )
  return (
    <div className='space-y-3'>
      <div className='grid gap-3 sm:grid-cols-3'>
        {labels.map((label, index) => {
          if ((index === 2 && !quote.cache) || (index === 1 && !quote.output)) {
            return null
          }
          return (
            <label className='space-y-1 text-xs' key={label}>
              {label}
              <Input
                type='number'
                min={0}
                step={1}
                value={counts[index]}
                onChange={(event) =>
                  setCounts(
                    counts.map((c, i) => (index === i ? event.target.value : c))
                  )
                }
              />
            </label>
          )
        })}
      </div>
      <div className='bg-muted rounded-lg p-3' aria-live='polite'>
        {amount != null ? (
          <>
            {t('Estimated cost')}{' '}
            <strong className='font-mono'>{catalogAmount(amount, rate)}</strong>
          </>
        ) : (
          t('Use whole numbers. Cached tokens cannot exceed input tokens.')
        )}
      </div>
    </div>
  )
}

function PriceTable({
  model,
  rate,
  unit,
}: {
  model: PricingModel
  rate: Rate
  unit: TokenUnit
}) {
  const { t } = useTranslation()
  const quote = useQuote(model)
  const { summary, entries, example } = quote
  const personal = rate.min !== 1 || rate.max !== 1
  const rules =
    summary &&
    (summary.tierCount > 1 ||
      summary.hasRequestRules ||
      summary.isTimePricing ||
      summary.isSpecialExpression)
  const amountColumn = (title: string, factor: Rate) => ({
    id: title,
    header: title,
    className: 'text-right',
    cellClassName: 'text-right font-mono whitespace-normal wrap-anywhere',
    cell: (entry: (typeof entries)[number]) => unitAmount(entry, unit, factor),
  })
  return (
    <div className='space-y-3'>
      {rules && !summary.isTaskUsage && summary.tier && (
        <p className='text-muted-foreground text-xs leading-relaxed'>
          {summary.isTimePricing ? t('Current time slot') : t('Reference tier')}{' '}
          ·{' '}
          <PricingTierCondition tier={summary.tier} count={summary.tierCount} />
        </p>
      )}
      {entries.length > 0 && (
        <StaticDataTable
          className='catalog-rates rounded-xl border'
          data={entries}
          getRowKey={(e) => e.key}
          columns={[
            {
              id: 'item',
              header: t('Billing item'),
              cellClassName: 'whitespace-normal',
              cell: (entry) => <PriceLabel entry={entry} unit={unit} />,
            },
            amountColumn(t('Standard price'), standardRate),
            ...(personal ? [amountColumn(t('My price'), rate)] : []),
          ]}
        />
      )}
      {example && (
        <p>
          {example.label} ·{' '}
          <strong>{catalogAmount(example.total, rate)}</strong>
        </p>
      )}
      {!entries.length && !example && !rules && (
        <p className='text-muted-foreground'>{t('Price unavailable')}</p>
      )}
      {rules && model.billing_expr && (
        <Expand label={t('All tiers and pricing rules')}>
          {entries.some((entry) => entry.unit === 'token') && (
            <p className='text-muted-foreground mb-2 text-xs'>
              {personal ? t('My price') : t('Standard price')} / 1M Token
            </p>
          )}
          <DynamicPricingBreakdown
            matchedTierLabel={
              summary.isTimePricing ? summary.tier?.label : undefined
            }
            modelName={model.model_name}
            billingExpr={model.billing_expr}
            usageSchema={model.billing_usage_schema}
            formatUSD={(value) => catalogAmount(value, rate)}
          />
        </Expand>
      )}
      {quote.input && estimateText(quote, 1000, 0, 0) != null && (
        <Expand label={t('Estimate text cost')}>
          <Estimate quote={quote} rate={rate} />
        </Expand>
      )}
    </div>
  )
}

export function CatalogDetail(props: DetailProps) {
  const { prices, model, tokenUnit, endpointMap, children, onClose } = props
  const { t, i18n } = useTranslation()
  const allowed = useCanViewModelPerformance()
  const [tab, setTab] = useState(
    props.initialTab ?? (props.apiFirst ? 'api' : 'price')
  )
  const active = tab === 'performance' && !allowed ? 'price' : tab
  const rate = prices.rates.get(model.model_name) ?? standardRate
  const quote = useQuote(model)
  const endpoints = catalogEndpoints(model, endpointMap)
  const title = <CatalogIdentity model={model} detail />
  const url = new URL(
    `/pricing/${encodeURIComponent(model.model_name)}`,
    window.location.origin
  )
  url.searchParams.set('tokenUnit', tokenUnit)
  url.searchParams.set('tab', active)
  const copy = <CopyButton value={url.href} tooltip={t('Copy model link')} />
  const body = (
    <Tabs
      className='catalog-panels @container/details min-w-0'
      value={active}
      onValueChange={(next) => {
        if (next === 'price' || next === 'api' || next === 'performance') {
          setTab(next)
        }
      }}
    >
      <div className='catalog-tab-bar bg-background sticky top-0 z-10 border-b'>
        <TabsList variant='line' className='max-w-full'>
          <TabsTrigger value='price'>
            {t('Pricing and capabilities')}
          </TabsTrigger>
          <TabsTrigger value='api'>{t('API calls')}</TabsTrigger>
          {allowed && (
            <TabsTrigger value='performance'>{t('Performance')}</TabsTrigger>
          )}
        </TabsList>
      </div>
      <TabsContent value='price' className='space-y-4 text-sm'>
        <ModelAnnouncement name={model.model_name} />
        <div className='flex flex-wrap items-center gap-2'>
          <BillingLabel quote={quote} />
          <RateBadge rate={rate} />
          {rate.max < 1 && rate.min === rate.max && (
            <span className='text-emerald-700'>
              {t('Save {{percent}}%', {
                percent: formatNumber(
                  (1 - rate.min) * 100,
                  toIntlLocale(i18n.resolvedLanguage || i18n.language)
                ),
              })}
            </span>
          )}
          {rate.min !== rate.max && (
            <span className='text-muted-foreground text-xs'>
              {t(
                'The final price depends on the channel used. Check your usage log for the actual charge.'
              )}
            </span>
          )}
          {prices.guest && (
            <a
              className='text-primary text-xs'
              href={`/sign-in?redirect=${encodeURIComponent(url.pathname + url.search)}`}
            >
              {t('Sign in to see your price')} →
            </a>
          )}
          {prices.loading && (
            <span role='status'>{t('Loading personal prices…')}</span>
          )}
          {prices.error && (
            <Button
              variant='link'
              size='sm'
              onClick={() => void prices.retry()}
            >
              {t('Personal prices unavailable. Showing standard prices.')}{' '}
              {t('Retry')}
            </Button>
          )}
        </div>
        {(model.ordinary_pricing || !model.billing_plugin_variants?.length) && (
          <PriceTable model={model} rate={rate} unit={tokenUnit} />
        )}
        {model.billing_plugin_variants?.map((variant) => (
          <section className='space-y-2' key={variant.plugin_key}>
            <h3 className='font-semibold'>
              {variant.plugin_name || variant.plugin_key}
            </h3>
            <PriceTable
              model={withPluginPricing(model, variant)}
              rate={rate}
              unit={tokenUnit}
            />
          </section>
        ))}
        <div className='flex flex-wrap items-center justify-between gap-3 border-t pt-4'>
          <div className='flex flex-wrap gap-2'>
            {endpoints.map((e) => (
              <span
                className='bg-muted max-w-full rounded-md px-2 py-1 text-xs wrap-anywhere'
                key={e.type + e.path}
              >
                {e.label}
              </span>
            ))}
          </div>
          {endpoints.length > 0 && (
            <Button size='sm' onClick={() => setTab('api')}>
              <Code2 />
              {t('View API examples')}
            </Button>
          )}
        </div>
        {model.description && (
          <p className='text-muted-foreground leading-6 wrap-anywhere'>
            {model.description}
          </p>
        )}
        {model.tags && (
          <div className='flex flex-wrap gap-2'>
            {parseTags(model.tags).map((tag) => (
              <span key={tag} className='rounded-lg border px-2 py-1 text-xs'>
                {tag}
              </span>
            ))}
          </div>
        )}
        {children}
      </TabsContent>
      <TabsContent value='api'>
        <CatalogApi
          model={model}
          endpointMap={endpointMap}
          initialEndpoint={props.initialEndpoint}
        />
      </TabsContent>
      {allowed && (
        <TabsContent value='performance'>
          {active === 'performance' && (
            <CatalogPerformance name={model.model_name} />
          )}
        </TabsContent>
      )}
    </Tabs>
  )
  if (!onClose) {
    return (
      <article className='bg-background rounded-2xl border p-4 sm:p-6'>
        <div className='flex items-center justify-between gap-2'>
          {title}
          {copy}
        </div>
        {body}
      </article>
    )
  }
  return (
    <DetailSheet
      wide
      open
      onOpenChange={(open) => {
        if (!open) onClose()
      }}
      title={t('Model details')}
      description={model.model_name}
      headerActions={copy}
      headerContent={title}
      bodyClassName='catalog-body'
    >
      {body}
    </DetailSheet>
  )
}
