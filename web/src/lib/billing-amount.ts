import { formatQuotaWithCurrency } from './currency'

export function formatBillQuota(
  quota: number,
  locale?: string,
  showSymbol = true
): string {
  return formatQuotaWithCurrency(quota, {
    locale,
    showSymbol,
    abbreviate: false,
    minimumNonZero: Number.MIN_VALUE,
    digitsLarge: 8,
    digitsSmall: 8,
  })
}
