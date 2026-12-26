/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/
import { useQuery } from '@tanstack/react-query'
import { getRouteApi } from '@tanstack/react-router'
import type { ColumnDef } from '@tanstack/react-table'
import { useCallback } from 'react'
import { useTranslation } from 'react-i18next'

import {
  DataTablePage,
  DataTableRow,
  useDataTable,
} from '@/components/data-table'
import {
  getAdminPlans,
  getSelfSubscriptionFull,
} from '@/features/subscriptions/api'
import { useMediaQuery } from '@/hooks'
import { useTableUrlState } from '@/hooks/use-table-url-state'
import {
  createServerError,
  getServerErrorMessage,
} from '@/lib/server-error-message'
import { statusQueryOptions } from '@/lib/status-query'
import { cn } from '@/lib/utils'
import { useAuthStore } from '@/stores/auth-store'

import {
  DEFAULT_LOGS_DATA,
  LOG_TYPE_ALL_VALUE,
  LOG_TYPE_ENUM,
} from '../constants'
import { shouldShowBillingSource } from '../lib/billing-source'
import { useColumnsByCategory } from '../lib/columns'
import { parseLogOther } from '../lib/format'
import { UsageLogRead, useUsageLogPaging } from '../lib/usage-log-paging'
import {
  UsageLogSnapshot,
  useUsageLogSnapshot,
} from '../lib/usage-log-snapshot'
import { fetchLogsByCategory } from '../lib/utils'
import type { LogCategory } from '../types'
import { CommonLogsFilterBar } from './common-logs-filter-bar'
import { TaskLogsFilterBar } from './task-logs-filter-bar'
import { UsageLogListSummary } from './usage-log-list-summary'
import { UsageLogPagination } from './usage-log-pagination'
import { UsageLogsMobileList } from './usage-logs-mobile-card'
import { useLogsViewScope, type LogsViewAccess } from './usage-logs-provider'

const route = getRouteApi('/_authenticated/usage-logs/$section')

const logTypeRowTint: Record<number, string> = {
  [LOG_TYPE_ENUM.ERROR]: 'bg-rose-50/40 dark:bg-rose-950/20',
  [LOG_TYPE_ENUM.REFUND]: 'bg-blue-50/30 dark:bg-blue-950/15',
}

// A no-output upstream failure is tinted apart from ordinary errors.
const emptyFailureRowTint = 'bg-amber-50 dark:bg-amber-950/30'

// Warning tint for logs where a quota conversion saturated (admin-only marker).
// Takes precedence over the per-type tint since it flags a billing anomaly.
const quotaSaturationRowTint = 'bg-amber-50/60 dark:bg-amber-950/25'

function getColumnVisibilityStorageKey(
  logCategory: LogCategory,
  viewAccess: LogsViewAccess
): string {
  return `usage-logs:${logCategory}:${viewAccess}:column-visibility`
}

function deserializeLogTypeFilter(value: unknown): unknown[] {
  let values: unknown[] = []
  if (Array.isArray(value)) {
    values = value
  } else if (value) {
    values = [value]
  }
  return values.filter((item) => String(item) !== LOG_TYPE_ALL_VALUE)
}

interface UsageLogsTableProps {
  logCategory: LogCategory
}

export function UsageLogsTable({ logCategory }: UsageLogsTableProps) {
  const { t } = useTranslation()
  const getColumnClassName = useCallback(
    () => (logCategory === 'common' ? 'py-2' : 'py-3.5'),
    [logCategory]
  )
  const {
    isAdminView: isAdmin,
    isRootView: isRoot,
    viewAccess,
  } = useLogsViewScope()
  const isMobile = useMediaQuery('(max-width: 640px)')
  const searchParams = route.useSearch()
  const userId = useAuthStore((state) => state.auth.user?.id)
  const role = useAuthStore((state) => state.auth.user?.role)
  const snapshot = useUsageLogSnapshot(userId, role, viewAccess, searchParams)
  const isCommon = logCategory === 'common'
  const asOf = isCommon ? snapshot.asOf : undefined
  const firstPage = isCommon && (searchParams.page ?? 1) <= 1
  const personalFirstPage = firstPage && !isAdmin
  const { data: status, isLoading: statusLoading } = useQuery({
    ...statusQueryOptions,
    enabled: personalFirstPage,
  })
  const cursorAvailable =
    firstPage &&
    userId != null &&
    (isAdmin || status?.personal_log_cursor_enabled === true)
  const resellerKind = useAuthStore((state) => state.auth.user?.reseller_kind)
  const { data: showBillingSource = false } = useQuery({
    queryKey: ['usage-log-billing-source', isAdmin, userId],
    enabled:
      logCategory === 'common' &&
      userId != null &&
      resellerKind !== 'agent_customer',
    queryFn: async () => {
      if (isAdmin) {
        const plansResult = await getAdminPlans()
        return shouldShowBillingSource({
          isAdmin,
          plans: plansResult.success ? plansResult.data : undefined,
          subscriptions: undefined,
        })
      }

      const selfResult = await getSelfSubscriptionFull()
      return shouldShowBillingSource({
        isAdmin,
        plans: undefined,
        subscriptions: selfResult.success
          ? selfResult.data?.subscriptions
          : undefined,
      })
    },
  })

  const {
    columnFilters,
    onColumnFiltersChange,
    pagination,
    onPaginationChange,
    ensurePageInRange,
  } = useTableUrlState({
    search: route.useSearch(),
    navigate: route.useNavigate(),
    pagination: { defaultPage: 1, defaultPageSize: isMobile ? 20 : 100 },
    globalFilter: { enabled: false },
    columnFilters: [
      {
        columnId: 'created_at',
        searchKey: 'type',
        type: 'array' as const,
        deserialize: deserializeLogTypeFilter,
      },
      { columnId: 'model_name', searchKey: 'model', type: 'string' as const },
      { columnId: 'token_name', searchKey: 'token', type: 'string' as const },
      { columnId: 'group', searchKey: 'group', type: 'string' as const },
      ...(isAdmin
        ? [
            {
              columnId: 'channel',
              searchKey: 'channel',
              type: 'string' as const,
            },
            {
              columnId: 'username',
              searchKey: 'username',
              type: 'string' as const,
            },
          ]
        : []),
    ],
  })

  const paging = useUsageLogPaging({
    asOf,
    isAdmin,
    role,
    enabled: cursorAvailable,
    userId,
    pageSize: pagination.pageSize,
    searchParams,
  })
  const { cursorMode, page: cursorPage } = paging
  const queryFilters = isCommon ? [] : columnFilters
  const legacyPage = useQuery({
    enabled: !cursorMode && !(personalFirstPage && statusLoading),
    ...(isCommon && { retry: false, staleTime: Infinity }),
    ...(cursorMode && { meta: { errorToast: false } }),
    queryKey: [
      'logs',
      logCategory,
      viewAccess,
      userId,
      role,
      asOf,
      pagination.pageIndex + 1,
      pagination.pageSize,
      queryFilters,
      isCommon ? snapshot.filters : searchParams,
      paging.snapshot,
      paging.personalLatest,
      t,
    ],
    queryFn: async ({ signal }) => {
      const result = await fetchLogsByCategory({
        asOf,
        signal,
        snapshot: paging.snapshot,
        personalLatest: paging.personalLatest,
        logCategory,
        isAdmin,
        page: pagination.pageIndex + 1,
        pageSize: pagination.pageSize,
        searchParams,
        columnFilters: queryFilters,
      })

      if (!result?.success) {
        throw createServerError(result, t('Failed to load logs'))
      }

      return result.data || DEFAULT_LOGS_DATA
    },
    placeholderData: (previousData, previousQuery) => {
      if (
        previousQuery?.queryKey[1] === logCategory &&
        previousQuery.queryKey[2] === viewAccess &&
        previousQuery.queryKey[3] === userId &&
        previousQuery.queryKey[4] === role &&
        previousQuery.queryKey[5] === asOf
      ) {
        return previousData
      }
      return undefined
    },
  })

  const logs =
    (cursorMode ? cursorPage.query.data?.rows : legacyPage.data?.items) || []
  const columns = useColumnsByCategory(
    logCategory,
    isAdmin,
    isRoot,
    showBillingSource
  )
  const isLoadingData = cursorMode
    ? cursorPage.query.isLoading
    : legacyPage.isLoading || (personalFirstPage && statusLoading)
  const isFetching = cursorMode
    ? cursorPage.query.isFetching || cursorPage.moving
    : legacyPage.isFetching

  const { table } = useDataTable({
    data: logs as Record<string, unknown>[],
    columns: columns as ColumnDef<Record<string, unknown>>[],
    columnFilters,
    columnVisibilityStorageKey: getColumnVisibilityStorageKey(
      logCategory,
      viewAccess
    ),
    pagination,
    enableRowSelection: false,
    onPaginationChange,
    onColumnFiltersChange,
    manualPagination: true,
    manualFiltering: true,
    totalCount: cursorMode ? undefined : legacyPage.data?.total || 0,
    ensurePageInRange: cursorMode ? undefined : ensurePageInRange,
    getRowId:
      logCategory === 'common'
        ? (row, index) => {
            const other = parseLogOther(row.other as string)
            if (other?.task_id && other.seedance_usage_stage) {
              return `${other.task_id}:${other.seedance_usage_stage}`
            }
            return String(row.record_key ?? index)
          }
        : undefined,
  })

  const listError = cursorMode ? cursorPage.query.error : legacyPage.error
  const emptyTitle = listError ? t('Failed to load logs') : t('No Logs Found')
  const emptyDescription = listError
    ? getServerErrorMessage(listError, t('Failed to load logs'))
    : t(
        'No usage logs available. Logs will appear here once API calls are made.'
      )

  const page = (
    <DataTablePage
      panelTitle={t('Request records')}
      summary={
        <UsageLogListSummary
          logCategory={logCategory}
          pending={
            isLoadingData ||
            legacyPage.isPlaceholderData ||
            cursorPage.query.isPlaceholderData
          }
          rows={logs}
          total={cursorMode ? undefined : legacyPage.data?.total}
        />
      }
      table={table}
      compactPagination={isMobile && isCommon}
      paginationContent={
        ((cursorMode || paging.numbered) && (
          <UsageLogPagination
            paging={paging}
            table={table}
            compact={isMobile}
            busy={isFetching || legacyPage.isFetching}
            countError={legacyPage.error}
            onRefresh={snapshot.refresh}
            onCount={() => void paging.showNumbers(legacyPage.refetch)}
          />
        )) ||
        undefined
      }
      columns={columns as ColumnDef<Record<string, unknown>>[]}
      isLoading={isLoadingData}
      isFetching={isFetching}
      emptyTitle={emptyTitle}
      emptyDescription={emptyDescription}
      skeletonKeyPrefix='usage-log-skeleton'
      applyHeaderSize
      tableClassName={cn(
        '[&_[data-slot=table]]:text-[13px] [&_[data-slot=table]_td]:text-[13px] [&_[data-slot=table]_td_*]:text-[13px] [&_[data-slot=table]_th]:text-[13px] [&_[data-slot=table]_th_*]:text-[13px]'
      )}
      mobile={
        <UsageLogsMobileList
          table={table}
          isLoading={isLoadingData}
          logCategory={logCategory}
          emptyTitle={listError ? emptyTitle : undefined}
          emptyDescription={listError ? emptyDescription : undefined}
        />
      }
      toolbar={
        isCommon ? (
          <CommonLogsFilterBar
            table={table}
            personalCursor={paging.personalLatest}
            cursorMode={cursorMode}
            onRefreshSnapshot={snapshot.refresh}
          />
        ) : (
          <TaskLogsFilterBar table={table} logCategory={logCategory} />
        )
      }
      renderRow={(row) => {
        const logType = (row.original as Record<string, unknown>).type as
          | number
          | undefined
        let tintClass =
          isCommon && logType != null ? (logTypeRowTint[logType] ?? '') : ''
        if (isCommon) {
          const other = parseLogOther(
            ((row.original as Record<string, unknown>).other as string) ?? ''
          )
          if (other?.empty_failure) {
            tintClass = emptyFailureRowTint
          }
          if (isAdmin && other?.admin_info?.quota_saturation) {
            tintClass = quotaSaturationRowTint
          }
        }

        return (
          <DataTableRow
            key={row.id}
            row={row}
            className={cn('transition-colors', tintClass)}
            getColumnClassName={getColumnClassName}
            cellRenderColumns={table.options.columns}
          />
        )
      }}
    />
  )
  return (
    <UsageLogSnapshot.Provider value={asOf}>
      <UsageLogRead.Provider
        value={{
          snapshot: paging.snapshot,
          ready:
            !isFetching &&
            !legacyPage.isFetching &&
            !listError &&
            !isLoadingData,
        }}
      >
        {page}
      </UsageLogRead.Provider>
    </UsageLogSnapshot.Provider>
  )
}
