import {
  isCancelledError,
  queryOptions,
  useQuery,
  useQueryClient,
} from '@tanstack/react-query'
import { useEffect, useId, useState } from 'react'
import { toast } from 'sonner'

import { api } from '@/lib/api'
import {
  getServerErrorMessage,
  getServerErrorSources,
  getServerErrorStatus,
  requireServerSuccess,
} from '@/lib/server-error-message'

import type { UsageLog } from '../data/schema'
import { buildQueryParams } from './query-params'
import { buildApiParams } from './utils'

type PersonalLogPage = {
  snapshot?: string
  items: UsageLog[]
  record_keys: string[]
  next_cursor: string
}

type PersonalLogScroll = {
  scope: string
  cursors: string[]
  version: number
  snapshot?: string
}

function isPersonalLogPageUnavailable(error: unknown): boolean {
  const status = getServerErrorStatus(error)
  return (
    status === 404 ||
    ((status === undefined || status === 200) &&
      getServerErrorSources(error).some(
        (source) =>
          source.message_key === 'Personal log pagination is unavailable'
      ))
  )
}

export function usePersonalLogPage(config: {
  isAdmin?: boolean
  snapshot?: string
  enabled: boolean
  asOf?: number
  role?: number
  userId: number | undefined
  pageSize: number
  searchParams: Record<string, unknown>
  columnFilters: Array<{ id: string; value: unknown }>
}) {
  const client = useQueryClient()
  const session = useId()
  const isAdmin = Boolean(config.isAdmin)
  const params = buildApiParams({
    ...config,
    page: 1,
    isAdmin,
    personalLatest: !isAdmin,
    snapshot: undefined,
  })
  delete params.p
  const search = buildQueryParams({ ...params })
  const endpoint = isAdmin ? '/api/log/page' : '/api/log/self/page'
  const viewer = `${endpoint}:${config.userId}:${config.role}`
  const scope = `${session}:${viewer}:${search}`
  // fetchQuery preloads the next page without a mounted observer. Cancel it
  // explicitly when the viewer switches scope or starts another search.
  useEffect(
    () => () => {
      void client.cancelQueries({
        queryKey: ['personal-log-page', scope],
        type: 'inactive',
      })
    },
    [client, scope]
  )
  const [saved, setSaved] = useState<PersonalLogScroll>()
  const [moving, setMoving] = useState(false)
  const [unavailableFor, setUnavailableFor] = useState<string>()
  const unavailable = unavailableFor === viewer
  const scroll =
    saved?.scope === scope
      ? saved
      : { scope, cursors: [''], version: saved?.version ?? 0 }

  const optionsFor = (target: PersonalLogScroll) => {
    const cursor = target.cursors.at(-1) ?? ''
    return queryOptions({
      queryKey: ['personal-log-page', scope, target.version, cursor],
      queryFn: async ({ signal }) => {
        const query = new URLSearchParams(search)
        query.set('cursor', cursor)
        const snapshot = target.snapshot ?? config.snapshot
        if (!cursor && snapshot) query.set('snapshot', snapshot)
        let page: PersonalLogPage
        try {
          const response = await api.get<{
            success: boolean
            data: PersonalLogPage
          }>(`${endpoint}?${query}`, { signal, disableDuplicate: true })
          page = requireServerSuccess(response.data).data
        } catch (error) {
          if (signal.aborted || !isPersonalLogPageUnavailable(error)) {
            throw error
          }
          setUnavailableFor(viewer)
          return null
        }
        return {
          rows: page.items.map((row, index) => ({
            ...row,
            record_key: page.record_keys[index],
          })),
          nextCursor: page.next_cursor,
          snapshot: page.snapshot,
        }
      },
      retry: false,
      staleTime: Infinity,
    })
  }

  const query = useQuery({
    ...optionsFor(scroll),
    enabled: config.enabled && !unavailable,
  })

  async function move(target: PersonalLogScroll): Promise<void> {
    if (moving) return
    setMoving(true)
    try {
      const page = await client.fetchQuery(optionsFor(target))
      if (page) setSaved(target)
    } catch (error) {
      if (isCancelledError(error)) return
      toast.error(getServerErrorMessage(error, 'Failed to load logs'))
    } finally {
      setMoving(false)
    }
  }

  const latest = { scope, cursors: [''], version: scroll.version + 1 }
  const next = query.data?.nextCursor
  return {
    query,
    moving,
    unavailable,
    canGoBack: scroll.cursors.length > 1,
    canGoNext: !!next,
    startSearch: () => setSaved(latest),
    refresh: () => void move(latest),
    previous: () =>
      void move({ ...scroll, cursors: scroll.cursors.slice(0, -1) }),
    next: () => {
      if (next) {
        void move({
          ...scroll,
          snapshot: query.data?.snapshot,
          cursors: [...scroll.cursors, next],
        })
      }
    },
  }
}
