import { createContext, useState } from 'react'

import { usePersonalLogPage } from './personal-log-page'

export const UsageLogRead = createContext<{
  snapshot?: string
  ready: boolean
}>({ ready: false })

type PagingMode = {
  scope: string
  snapshot?: string
  numbered: boolean
}

export function useUsageLogPaging(config: {
  asOf?: number
  role?: number
  userId?: number
  isAdmin: boolean
  enabled: boolean
  pageSize: number
  searchParams: Record<string, unknown>
}) {
  const scope = JSON.stringify([
    config.userId,
    config.role,
    config.isAdmin,
    config.asOf,
  ])
  const [mode, setMode] = useState<PagingMode>()
  const current = mode?.scope === scope ? mode : undefined
  const numbered = Boolean(current?.numbered)
  const page = usePersonalLogPage({
    ...config,
    userId: config.userId,
    enabled: config.enabled && !numbered,
    snapshot: current?.snapshot,
    // Search params are authoritative. Table filters synchronize in an effect
    // and can still belong to the previous search during the first render.
    columnFilters: [],
  })
  const cursorMode = config.enabled && !page.unavailable && !numbered
  const snapshot = current?.snapshot ?? page.query.data?.snapshot
  const personalLatest = !config.isAdmin && (cursorMode || numbered)

  return {
    page,
    cursorMode,
    numbered,
    snapshot,
    personalLatest,
    keepSnapshot: () => setMode({ scope, snapshot, numbered: false }),
    async showNumbers(read: () => Promise<{ isSuccess: boolean }>) {
      // Keep the current page usable if the optional count times out.
      const result = await read()
      if (result.isSuccess) setMode({ scope, snapshot, numbered: true })
    },
  }
}
