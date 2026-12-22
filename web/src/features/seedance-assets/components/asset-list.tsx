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
import type { ColumnFiltersState } from '@tanstack/react-table'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { DataTablePage, useDataTable } from '@/components/data-table'
import { ErrorState } from '@/components/error-state'
import { ListSummary } from '@/components/lighting/list-summary'
import { Button } from '@/components/ui/button'
import { CompactDateTimeRangePicker } from '@/features/usage-logs/components/compact-date-time-range-picker'

import { listAssets, type Asset, type AssetKey } from '../api'
import { useAssetColumns, type AssetActions } from './asset-columns'

const empty: Asset[] = []
export function AssetList(
  props: AssetActions & { userId: number; keys: AssetKey[] }
) {
  const { columns, statuses, types } = useAssetColumns(props)
  const { t } = useTranslation()
  const [search, setSearch] = useState('')
  const [filters, setFilters] = useState<ColumnFiltersState>([])
  const [range, setRange] = useState<{ start?: Date; end?: Date }>({})
  const [page, setPage] = useState({ pageIndex: 0, pageSize: 20 })
  const resetPage = () => setPage((state) => ({ ...state, pageIndex: 0 }))
  const params = {
    p: page.pageIndex + 1,
    page_size: page.pageSize,
    keyword: search.trim() || undefined,
    ...Object.fromEntries(
      filters.map(({ id, value }) => [id, (value as string[])[0]])
    ),
    start_timestamp: range.start && Math.floor(range.start.getTime() / 1000),
    end_timestamp: range.end && Math.floor(range.end.getTime() / 1000),
  }
  const invalidKeyword = new TextEncoder().encode(params.keyword).length > 256
  const assets = useQuery({
    queryKey: ['seedance-assets', props.userId, 'list', params],
    queryFn: () => listAssets(params),
    enabled: !invalidKeyword,
    retry: false,
    gcTime: 0,
  })

  const { table } = useDataTable({
    columns,
    data: assets.data?.items ?? empty,
    getRowId: (item) => item.id,
    pagination: page,
    onPaginationChange: setPage,
    totalCount: assets.data?.total,
    manualPagination: true,
    manualFiltering: true,
    enableRowSelection: false,
    globalFilter: search,
    onGlobalFilterChange: (value) => {
      setSearch(value)
      resetPage()
    },
    columnFilters: filters,
    onColumnFiltersChange: (value) => {
      setFilters(value)
      resetPage()
    },
    ensurePageInRange: (pages) => {
      if (assets.data && page.pageIndex >= Math.max(1, pages)) {
        setPage({ ...page, pageIndex: Math.max(0, pages - 1) })
      }
    },
  })
  const hasDates = Boolean(range.start || range.end)
  const filtered = Boolean(search || filters.length || hasDates)
  if (assets.isError) {
    return (
      <ErrorState
        title={t('Could not load assets')}
        onRetry={() => void assets.refetch()}
        action={
          filtered && (
            <Button
              variant='outline'
              onClick={() => {
                setSearch('')
                setRange({})
                setFilters([])
                resetPage()
              }}
            >
              {t('Reset')}
            </Button>
          )
        }
      />
    )
  }
  return (
    <DataTablePage
      panelTitle={t('My assets')}
      summary={
        <ListSummary
          rows={assets.data?.items ?? empty}
          total={assets.data?.total}
          pending={assets.isLoading}
          metrics={[
            {
              label: t('Active'),
              tone: 'positive',
              matches: (asset) => asset.status === 'Active',
            },
            {
              label: t('Processing'),
              tone: 'info',
              matches: (asset) => asset.status === 'Processing',
            },
            {
              label: t('Failed'),
              tone: 'warning',
              matches: (asset) => asset.status === 'Failed',
            },
          ]}
        />
      }
      table={table}
      columns={columns}
      isLoading={assets.isLoading}
      isFetching={assets.isFetching}
      enableCardView
      emptyTitle={
        invalidKeyword
          ? t('Search text exceeds 256 bytes')
          : t('No assets found')
      }
      emptyDescription={
        filtered
          ? t('Try changing your filters.')
          : t('Upload an image, video or audio file to use with Seedance.')
      }
      toolbarProps={{
        searchPlaceholder: t('Search by name or asset ID'),
        searchDebounceMs: 350,
        hideViewOptions: true,
        collapsibleOnMobile: true,
        filters: [
          {
            columnId: 'token_id',
            title: t('API key'),
            singleSelect: true,
            options: [
              { value: 'legacy', label: t('Unassigned') },
              { value: 'deleted', label: t('Deleted API key') },
              ...props.keys.map((key) => ({
                value: String(key.id),
                label: `${key.name} #${key.id}`,
              })),
            ],
          },
          {
            columnId: 'asset_type',
            title: t('Type'),
            singleSelect: true,
            options: Object.entries(types).map(([value, label]) => ({
              value,
              label,
            })),
          },
          {
            columnId: 'status',
            title: t('Status'),
            singleSelect: true,
            options: Object.entries(statuses).map(([value, label]) => ({
              value,
              label,
            })),
          },
        ],
        additionalSearch: (
          <CompactDateTimeRangePicker
            {...range}
            className='sm:w-auto'
            onChange={(next) => {
              setRange(next)
              resetPage()
            }}
          />
        ),
        hasAdditionalFilters: hasDates,
        onReset: () => setRange({}),
      }}
    />
  )
}
