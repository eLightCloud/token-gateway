import type { RatioRange } from '@/features/reseller/api'
import { formatBillingCurrencyFromUSD } from '@/lib/currency'

import { TOKEN_UNIT_DIVISORS } from '../constants'
import type { PricingModel, PriceType, TokenUnit } from '../types'
import { compileBillingExpression } from './billing-expression/parser'
import { evaluateBillingExpression } from './billing-expression/runtime'
import {
  getDynamicPricingSummary,
  getCardExamplePrice,
  isUnconfiguredTaskUsageModel,
  type DynamicPriceEntry,
} from './dynamic-price'
import { withBasePricing } from './plugin-pricing'
import { calculateTokenPrice } from './price'

export type Rate = { min: number; max: number }
export const standardRate: Rate = { min: 1, max: 1 }

export function catalogRates(rows: RatioRange[]): Map<string, Rate> {
  const rates = new Map<string, Rate>()
  for (const row of rows) {
    const min = Number(row.min),
      max = Number(row.max)
    if (min > 0 && max >= min && Number.isFinite(max)) {
      rates.set(row.model, { min, max })
    }
  }
  return rates
}

export function catalogAmount(
  value: number,
  rate: Rate,
  upper = value
): string {
  const format = (usd: number) =>
    formatBillingCurrencyFromUSD(usd, {
      digitsLarge: 8,
      digitsSmall: 12,
      abbreviate: false,
    })
  const low = format(value * rate.min)
  const high = format(upper * rate.max)
  return low === high ? low : `${low} – ${high}`
}
export function unitAmount(
  entry: DynamicPriceEntry,
  unit: TokenUnit,
  rate: Rate
): string {
  const divisor = entry.unit === 'token' ? TOKEN_UNIT_DIVISORS[unit] : 1
  return catalogAmount(
    (entry.minValue ?? entry.value) / divisor,
    rate,
    (entry.maxValue ?? entry.value) / divisor
  )
}

const legacyFields: [PriceType, string, string][] = [
  ['input', 'inputPrice', 'Input'],
  ['output', 'outputPrice', 'Output'],
  ['cache', 'cacheReadPrice', 'Cache Read'],
  ['create_cache', 'cacheCreatePrice', 'Cache Write'],
  ['image', 'imagePrice', 'Image input'],
  ['audio_input', 'audioInputPrice', 'Audio input'],
  ['audio_output', 'audioOutputPrice', 'Audio output'],
]
function legacyEntries(model: PricingModel): DynamicPriceEntry[] {
  if (
    model.billing_mode === 'tiered_expr' ||
    isUnconfiguredTaskUsageModel(model)
  ) {
    return []
  }
  const entries: DynamicPriceEntry[] = []
  function add(
    field: string,
    label: string,
    value?: number,
    unit: 'request' | 'token' = 'token'
  ) {
    if (value == null || !Number.isFinite(value) || value < 0) return
    entries.push({
      field,
      key: field,
      label,
      shortLabel: label,
      labelKind: 'i18n',
      value,
      unit,
      formatted: '',
    })
  }
  if (model.quota_type === 1) {
    add('modelPrice', 'Price per request', model.model_price, 'request')
  } else {
    for (const [kind, field, label] of legacyFields) {
      add(field, label, calculateTokenPrice(model, kind, 1))
    }
  }
  return entries
}

// Keep the original coefficients for comparisons. Never multiply formatted amounts or a group-derived price.
export function catalogQuote(listed: PricingModel, now?: Date) {
  const model = withBasePricing(listed)
  const options = { tokenUnit: 'M' as const, now }
  const summary = getDynamicPricingSummary(model, options)
  const entries = summary?.entries ?? legacyEntries(model)
  const example = getCardExamplePrice(model, options)
  const find = (field: string) =>
    entries.find((e) => e.field === field && e.labelKind === 'i18n')
  const input = find('inputPrice'),
    output = find('outputPrice'),
    cache = find('cacheReadPrice')
  const request = find('fixedPrice') ?? find('modelPrice')
  return { model, summary, entries, example, input, output, cache, request }
}
export type CatalogQuote = ReturnType<typeof catalogQuote>

export function estimateText(
  quote: CatalogQuote,
  input: number,
  output: number,
  cache: number,
  now?: Date
): number | undefined {
  if (
    ![input, output, cache].every((v) => Number.isSafeInteger(v) && v >= 0) ||
    cache > input
  ) {
    return
  }
  const { model, summary } = quote
  if (
    !quote.input ||
    summary?.isTaskUsage ||
    summary?.hasRequestRules ||
    summary?.isMixedBilling
  ) {
    return
  }
  if (model.billing_expr && summary) {
    const compiled = compileBillingExpression(model.billing_expr)
    if (compiled.status !== 'ready') return
    const p = compiled.variables.has('cr') ? input - cache : input
    const result = evaluateBillingExpression(compiled, {
      tokens: { len: input, p, c: output, cr: cache },
      now,
    })
    if (result.status === 'success' && result.billingUnit === 'token') {
      return result.cost / 1_000_000
    }
    return
  }
  return (
    ((input - cache) * quote.input.value +
      cache * (quote.cache?.value ?? quote.input.value) +
      output * (quote.output?.value ?? 0)) /
    1_000_000
  )
}
