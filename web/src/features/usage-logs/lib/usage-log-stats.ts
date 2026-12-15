import { useQuery } from '@tanstack/react-query'
import { getRouteApi } from '@tanstack/react-router'
import { useContext } from 'react'

import { requireServerSuccess } from '@/lib/server-error-message'
import { useAuthStore } from '@/stores/auth-store'

import { getLogStats, getUserLogStats } from '../api'
import { UsageLogRead } from './usage-log-paging'
import { UsageLogSnapshot } from './usage-log-snapshot'
import { buildApiParams } from './utils'

const route = getRouteApi('/_authenticated/usage-logs/$section')

export function useUsageLogStats(isAdmin: boolean, personalLatest?: boolean) {
  const userId = useAuthStore((state) => state.auth.user?.id)
  const role = useAuthStore((state) => state.auth.user?.role)
  const asOf = useContext(UsageLogSnapshot)
  const { snapshot, ready } = useContext(UsageLogRead)
  const params = buildApiParams({
    asOf,
    snapshot,
    page: 1,
    pageSize: 1,
    searchParams: route.useSearch(),
    isAdmin,
    personalLatest,
  })
  delete params.p
  delete params.page_size
  // A signed snapshot signals that the server supports the bounded rate query.
  // Older nodes ignore rates_only and would scan the entire selected range.
  const key = ['usage-logs-stats', userId, role, isAdmin, params]
  const query = useQuery({
    queryKey: [...key, 'range'],
    queryFn: async ({ signal }) => {
      const get = isAdmin ? getLogStats : getUserLogStats
      return requireServerSuccess(await get(params, signal)).data
    },
    enabled: false,
    retry: false,
    meta: { errorToast: false },
  })
  const rates = useQuery({
    queryKey: [...key, 'rates'],
    queryFn: async ({ signal }) =>
      requireServerSuccess(
        await getLogStats({ ...params, rates_only: true }, signal)
      ).data,
    enabled: Boolean(isAdmin && snapshot && !query.data),
    staleTime: Infinity,
    retryOnMount: false,
    refetchOnWindowFocus: false,
    refetchOnReconnect: false,
    retry: false,
    meta: { errorToast: false },
  })
  return { query, rates, asOf, ready }
}
