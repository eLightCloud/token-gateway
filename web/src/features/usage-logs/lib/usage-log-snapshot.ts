import { createContext, useState } from 'react'

export const UsageLogSnapshot = createContext<number | undefined>(undefined)

export function useUsageLogSnapshot(
  userId: number | undefined,
  role: number | undefined,
  scope: string,
  search: Record<string, unknown>
) {
  // Page changes and page-size changes keep the same published order versions.
  const filters = { ...search, page: undefined, pageSize: undefined }
  const key = JSON.stringify([userId, role, scope, filters])
  const [snapshot, setSnapshot] = useState(() => ({
    key,
    asOf: Date.now() * 1000,
  }))
  if (snapshot.key !== key) {
    setSnapshot({ key, asOf: Math.max(Date.now() * 1000, snapshot.asOf + 1) })
  }
  return {
    filters,
    asOf: snapshot.asOf,
    refresh: () =>
      setSnapshot({
        key,
        asOf: Math.max(Date.now() * 1000, snapshot.asOf + 1),
      }),
  }
}
