import { useSearch } from '@tanstack/react-router'
import { useMemo, useCallback, useState } from 'react'

import { useDebounce } from '@/hooks/use-debounce'

import {
  FILTER_ALL,
  SORT_OPTIONS,
  QUOTA_TYPES,
  ENDPOINT_TYPES,
  DEFAULT_TOKEN_UNIT,
  VIEW_MODES,
  type ViewMode,
} from '../constants'
import {
  catalogCategory,
  catalogPageSizes,
  type CatalogCategory,
} from '../lib/catalog-categories'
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
import type { Rate } from '../lib/catalog-prices'
import { filterAndSortModels, extractAllTags } from '../lib/filters'
import type { ModelOrder, PricingData, PricingModel, TokenUnit } from '../types'
import { useBillingTime } from './use-billing-time'

type FilterState = {
  discounted?: boolean
  category?: CatalogCategory
  page?: number
  pageSize?: (typeof catalogPageSizes)[number]
  search?: string
  sort?: string
  vendor?: string
  group?: string
  quotaType?: string
  endpointType?: string
  tag?: string
  tokenUnit?: TokenUnit
  view?: ViewMode
  rechargePrice?: boolean
}

function normalizeViewMode(value: unknown): ViewMode {
  return value === VIEW_MODES.CARD ? VIEW_MODES.CARD : VIEW_MODES.TABLE
}

export function useFilters(
  models: PricingModel[],
  modelOrder?: ModelOrder,
  endpointMap?: PricingData['supported_endpoint'],
  rates?: Map<string, Rate>
) {
  const search = useSearch({ from: '/pricing/' })
  const [filterState, setFilterState] = useState<FilterState>({
    ...search,
    group: undefined,
    rechargePrice: undefined,
  })
  const clock = useBillingTime(
    models.find((model) =>
      /(?:hour|minute|weekday|month|day)\s*\(/.test(model.billing_expr ?? '')
    )?.billing_expr
  )
  const onlyDiscounted =
    !!filterState.discounted &&
    models.some((m) => (rates?.get(m.model_name)?.min ?? 1) < 1)
  const category = filterState.category
  const searchInput = filterState.search || ''
  const debouncedSearchInput = useDebounce(searchInput, 200)
  const sortBy = filterState.sort || SORT_OPTIONS.RECOMMENDED
  const vendorFilter = filterState.vendor || FILTER_ALL
  const groupFilter = filterState.group || FILTER_ALL
  const quotaTypeFilter = filterState.quotaType || QUOTA_TYPES.ALL
  const endpointTypeFilter = filterState.endpointType || ENDPOINT_TYPES.ALL
  const tagFilter = filterState.tag || FILTER_ALL
  const tokenUnit: TokenUnit =
    filterState.tokenUnit === 'K' ? 'K' : DEFAULT_TOKEN_UNIT
  const viewMode = normalizeViewMode(filterState.view)
  const showRechargePrice = filterState.rechargePrice === true

  const updateFilters = useCallback((updates: FilterState) => {
    setFilterState((prev) => ({ ...prev, page: undefined, ...updates }))
  }, [])

  const setSearchInput = useCallback(
    (v: string) => updateFilters({ search: v || undefined }),
    [updateFilters]
  )
  const setSortBy = useCallback(
    (v: string) =>
      updateFilters({ sort: v === SORT_OPTIONS.RECOMMENDED ? undefined : v }),
    [updateFilters]
  )
  const setVendorFilter = useCallback(
    (v: string) => updateFilters({ vendor: v === FILTER_ALL ? undefined : v }),
    [updateFilters]
  )
  const setGroupFilter = useCallback(
    (v: string) => updateFilters({ group: v === FILTER_ALL ? undefined : v }),
    [updateFilters]
  )
  const setQuotaTypeFilter = useCallback(
    (v: string) =>
      updateFilters({ quotaType: v === QUOTA_TYPES.ALL ? undefined : v }),
    [updateFilters]
  )
  const setEndpointTypeFilter = useCallback(
    (v: string) =>
      updateFilters({
        endpointType: v === ENDPOINT_TYPES.ALL ? undefined : v,
      }),
    [updateFilters]
  )
  const setTagFilter = useCallback(
    (v: string) => updateFilters({ tag: v === FILTER_ALL ? undefined : v }),
    [updateFilters]
  )
  const setTokenUnit = useCallback(
    (v: TokenUnit) => setFilterState((prev) => ({ ...prev, tokenUnit: v })),
    []
  )
  const setViewMode = useCallback(
    (v: ViewMode) => setFilterState((prev) => ({ ...prev, view: v })),
    []
  )
  const setShowRechargePrice = useCallback(
    (v: boolean) =>
      setFilterState((prev) => ({ ...prev, rechargePrice: v || undefined })),
    []
  )

  const availableTags = useMemo(() => {
    if (!models || models.length === 0) return []
    return extractAllTags(models)
  }, [models])

  const filteredModels = useMemo(() => {
    if (!models || models.length === 0) return []

    const scoped = category
      ? models.filter((model) => catalogCategory(model) === category)
      : models
    const rateFor = (model: PricingModel) => rates?.get(model.model_name)
    const visible = onlyDiscounted
      ? scoped.filter((m) => (rateFor(m)?.min ?? 1) < 1)
      : scoped
    return filterAndSortModels(visible, {
      now: clock ? new Date(clock) : undefined,
      rateFor: (m) => rateFor(m)?.min ?? 1,
      endpointMap,
      search: debouncedSearchInput,
      vendor: vendorFilter,
      group: groupFilter,
      quotaType: quotaTypeFilter,
      endpointType: endpointTypeFilter,
      tag: tagFilter,
      sortBy,
      modelOrder,
    })
  }, [
    models,
    rates,
    onlyDiscounted,
    clock,
    category,
    endpointMap,
    modelOrder,
    debouncedSearchInput,
    vendorFilter,
    groupFilter,
    quotaTypeFilter,
    endpointTypeFilter,
    tagFilter,
    sortBy,
  ])

  const hasActiveFilters = useMemo(
    () =>
      vendorFilter !== FILTER_ALL ||
      groupFilter !== FILTER_ALL ||
      quotaTypeFilter !== QUOTA_TYPES.ALL ||
      endpointTypeFilter !== ENDPOINT_TYPES.ALL ||
      tagFilter !== FILTER_ALL,
    [vendorFilter, groupFilter, quotaTypeFilter, endpointTypeFilter, tagFilter]
  )

  const activeFilterCount = useMemo(
    () =>
      (vendorFilter !== FILTER_ALL ? 1 : 0) +
      (groupFilter !== FILTER_ALL ? 1 : 0) +
      (quotaTypeFilter !== QUOTA_TYPES.ALL ? 1 : 0) +
      (endpointTypeFilter !== ENDPOINT_TYPES.ALL ? 1 : 0) +
      (tagFilter !== FILTER_ALL ? 1 : 0),
    [vendorFilter, groupFilter, quotaTypeFilter, endpointTypeFilter, tagFilter]
  )

  const clearFilters = useCallback(() => {
    updateFilters({
      category: undefined,
      discounted: undefined,
      vendor: undefined,
      group: undefined,
      quotaType: undefined,
      endpointType: undefined,
      tag: undefined,
    })
  }, [updateFilters])

  const clearSearch = useCallback(() => {
    updateFilters({ search: undefined })
  }, [updateFilters])

  return {
    filterState,
    onlyDiscounted,
    setOnlyDiscounted: (value: boolean) =>
      updateFilters({ discounted: value || undefined }),
    setPagination: (page: number, pageSize: number) =>
      setFilterState((prev) => ({
        ...prev,
        page,
        pageSize: catalogPageSizes.find((size) => size === pageSize),
      })),
    setCategory: (value?: CatalogCategory) =>
      updateFilters({ category: value }),
    searchInput,
    sortBy,
    vendorFilter,
    groupFilter,
    quotaTypeFilter,
    endpointTypeFilter,
    tagFilter,
    tokenUnit,
    viewMode,
    showRechargePrice,
    setSearchInput,
    setSortBy,
    setVendorFilter,
    setGroupFilter,
    setQuotaTypeFilter,
    setEndpointTypeFilter,
    setTagFilter,
    setTokenUnit,
    setViewMode,
    setShowRechargePrice,
    filteredModels,
    hasActiveFilters: hasActiveFilters || Boolean(category) || onlyDiscounted,
    activeFilterCount,
    availableTags,
    clearFilters,
    clearSearch,
  }
}
