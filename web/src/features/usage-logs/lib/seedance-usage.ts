import { formatBillQuota } from '@/lib/billing-amount'
import { formatLocalCurrencyAmount, getCurrencyDisplay } from '@/lib/currency'

import type { LogOtherData } from '../types'

export function usageStageLabel(other?: LogOtherData | null) {
  switch (other?.seedance_usage_stage) {
    case 'generation':
      return 'Source video generation'
    case 'enhancement':
      return 'Video enhancement'
    case 'pending':
      return 'Charge split pending review'
    case 'total':
      return 'Final net consumption'
  }
}

export function usageSplitReason(reason?: string) {
  switch (reason) {
    case 'source_price_unavailable':
      return 'Original model price unavailable'
    case 'source_price_invalid':
      return 'Original model price could not be evaluated'
    case 'source_usage_unavailable':
      return 'Source video usage unavailable'
  }
  return 'Charge split pending review'
}

// Subtract the displayed amounts in the selected currency, keeping its final
// decimal place even when the two stages would round in the same direction.
export function formatUsageRowQuota(
  quota: number,
  other?: LogOtherData | null,
  locale?: string,
  showSymbol = true
) {
  const total = other?.seedance_total_quota
  const generation = other?.seedance_generation_quota
  if (
    other?.seedance_usage_stage !== 'enhancement' ||
    total == null ||
    generation == null ||
    getCurrencyDisplay().meta.kind === 'tokens'
  ) {
    return formatBillQuota(quota, locale, showSymbol)
  }
  const scaled = (value: number) => {
    const [whole, fraction = ''] = formatBillQuota(value, 'en-US', false)
      .replaceAll(',', '')
      .split('.')
    return BigInt(whole + fraction.padEnd(8, '0'))
  }
  return formatLocalCurrencyAmount(
    Number(scaled(total) - scaled(generation)) / 1e8,
    {
      locale,
      showSymbol,
      digitsLarge: 8,
      digitsSmall: 8,
      abbreviate: false,
      minimumNonZero: Number.MIN_VALUE,
    }
  )
}
