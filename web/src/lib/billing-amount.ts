import { formatQuotaWithCurrency, getCurrencyLabel } from './currency'

// Never display a nonzero charge as zero. Callers retain the exact quota
// alongside a monetary conversion, or on its own below display precision.
export function formatChannelTestCharge(
  quota: number,
  locale?: string,
  showSymbol = true
): string | null {
  const unit = getCurrencyLabel()
  if (unit === 'Tokens' || !Number.isFinite(quota)) return null
  const amount = formatQuotaWithCurrency(quota, {
    locale,
    showSymbol,
    abbreviate: false,
    minimumNonZero: Number.MIN_VALUE,
    digitsLarge: 12,
    digitsSmall: unit === 'USD' ? 20 : 12,
  })
  if (
    quota !== 0 &&
    amount === formatQuotaWithCurrency(0, { locale, showSymbol })
  ) {
    return null
  }
  return amount
}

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
