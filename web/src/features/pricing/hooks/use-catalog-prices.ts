import { useQuery } from '@tanstack/react-query'
import { useMemo } from 'react'

import { personalRatioQuery } from '@/features/reseller/personal-ratio-query'
import { useAuthStore } from '@/stores/auth-store'
import { useSystemConfigStore } from '@/stores/system-config-store'

import { catalogRates, catalogQuote } from '../lib/catalog-prices'
import type { PricingModel } from '../types'
import { useBillingTime } from './use-billing-time'

export function useCatalogPrices() {
  const user = useAuthStore((s) => s.auth.user)
  const checking = useAuthStore((s) => s.auth.bootstrapState === 'checking')
  const viewer =
    !checking && user?.reseller_kind !== 'agent' ? user?.id : undefined
  const currency = useSystemConfigStore((s) => s.config.currency)
  const query = useQuery({
    ...personalRatioQuery(viewer),
    enabled: viewer != null,
    retry: false,
    refetchOnWindowFocus: 'always',
  })
  const rows = viewer != null && !query.isError ? query.data : undefined
  const rates = useMemo(
    () => catalogRates(Array.isArray(rows) ? rows : []),
    [rows]
  )
  return {
    rates,
    currency,
    guest: !user,
    loading: viewer != null && query.isPending,
    error: viewer != null && query.isError,
    retry: query.refetch,
  }
}
export type CatalogPrices = ReturnType<typeof useCatalogPrices>

export function useQuote(model: PricingModel) {
  const clock = useBillingTime(model.billing_expr)
  return useMemo(
    () => catalogQuote(model, clock ? new Date(clock) : undefined),
    [model, clock]
  )
}
