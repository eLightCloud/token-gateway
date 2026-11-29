import { createUsageUSDFormatter } from '@/lib/currency'
import {
  DEFAULT_CURRENCY_CONFIG,
  useSystemConfigStore,
} from '@/stores/system-config-store'

export function useOrganizationUsageUSD(locale?: string) {
  const configuredQuotaPerUSD = useSystemConfigStore(
    (state) => state.config.currency.quotaPerUnit
  )
  const quotaPerUSD =
    configuredQuotaPerUSD > 0
      ? configuredQuotaPerUSD
      : DEFAULT_CURRENCY_CONFIG.quotaPerUnit
  const formatUSD = createUsageUSDFormatter(locale)

  return {
    amount: formatUSD,
    quota: (value: number) => formatUSD(value / quotaPerUSD),
  }
}
