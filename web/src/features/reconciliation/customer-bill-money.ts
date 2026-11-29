import { formatExactUSD, getCurrencyDisplay } from '@/lib/currency'

export { formatExactUSD as formatCustomerBillUSD } from '@/lib/currency'

export function formatPlatformBillUSD(quota: number, locale?: string): string {
  // This legacy endpoint supplies numeric quota; fixed-point rounding is
  // performed before using the shared exact decimal formatter.
  return formatExactUSD(
    (quota / getCurrencyDisplay().config.quotaPerUnit).toFixed(8),
    locale
  )
}
