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
import { useCallback, useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { EmptyState as CatalogEmptyState } from '@/components/empty-state'
import { ErrorState } from '@/components/error-state'
import { PageTitle } from '@/components/lighting/page-title'
import { PageTransition } from '@/components/page-transition'
import { CatalogLayout } from '@/features/pricing/components/catalog-layout'

import {
  LoadingSkeleton,
  EmptyState,
  SearchBar,
  PricingSidebar,
  PricingToolbar,
} from './components'
import {
  CatalogCategories,
  ActiveCatalogFilters,
} from './components/catalog-filters'
import { CatalogResults } from './components/catalog-results'
import { CatalogSummary } from './components/catalog-summary'
import { EmptyCatalog } from './components/empty-catalog'
import { CatalogDrawer } from './components/model-details'
import { useCatalogPrices } from './hooks/use-catalog-prices'
import { useCatalogUrl } from './hooks/use-catalog-url'
import { useFilters } from './hooks/use-filters'
import { useModelCatalog } from './hooks/use-model-catalog'

export function Pricing() {
  const { t } = useTranslation()
  const [selectedModelName, setSelectedModelName] = useState<string | null>(
    null
  )

  const {
    models,
    vendors,
    endpointMap,
    modelOrder,
    isLoading,
    discountedOnly,
    isFetching,
    error,
    refetch,
  } = useModelCatalog()

  const prices = useCatalogPrices()
  const [apiFirst, setApiFirst] = useState(false)
  const filters = useFilters(models, modelOrder, endpointMap, prices.rates)
  useCatalogUrl(filters.filterState)
  const {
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
    hasActiveFilters,
    activeFilterCount,
    availableTags,
    clearFilters,
    clearSearch,
  } = filters

  const handleModelClick = useCallback((modelName: string, api = false) => {
    setApiFirst(api)
    setSelectedModelName(modelName)
  }, [])

  const selectedModel = useMemo(
    () =>
      selectedModelName
        ? (models || []).find(
            (model) => model.model_name === selectedModelName
          ) || null
        : null,
    [models, selectedModelName]
  )

  const handleClearAll = useCallback(() => {
    clearFilters()
    clearSearch()
  }, [clearFilters, clearSearch])

  const renderPricingContent = () => {
    if (error && models.length === 0) {
      return (
        <ErrorState
          title={t('Failed to load models')}
          onRetry={() => void refetch()}
        />
      )
    }

    if (discountedOnly && models.length === 0) {
      return (
        <CatalogEmptyState
          title={t('No discounted models available')}
          bordered
        />
      )
    }

    if (models.length === 0) {
      return <EmptyCatalog refreshing={isFetching} onRefresh={refetch} />
    }

    if (filteredModels.length === 0) {
      return (
        <EmptyState
          searchQuery={searchInput}
          hasActiveFilters={hasActiveFilters}
          onClearFilters={handleClearAll}
        />
      )
    }

    return (
      <CatalogResults
        initialEndpoint={endpointTypeFilter}
        view={viewMode}
        page={filters.filterState.page}
        pageSize={filters.filterState.pageSize}
        onPageChange={filters.setPagination}
        models={filteredModels}
        tokenUnit={tokenUnit}
        prices={prices}
        onModelClick={handleModelClick}
      />
    )
  }

  if (isLoading) {
    return (
      <CatalogLayout>
        <div className='lighting-catalog'>
          <LoadingSkeleton viewMode={viewMode} />
        </div>
      </CatalogLayout>
    )
  }

  if (!models.length) {
    return (
      <CatalogLayout>
        <main className='lighting-catalog'>
          <PageTitle>{t('Models and pricing')}</PageTitle>
          {renderPricingContent()}
        </main>
      </CatalogLayout>
    )
  }

  return (
    <CatalogLayout>
      <div className='lighting-catalog'>
        <PageTransition>
          <header className='lighting-catalog-heading'>
            <div>
              <PageTitle>{t('Models and pricing')}</PageTitle>
              <CatalogSummary models={models} />
              {prices.loading && (
                <span className='text-muted-foreground text-xs' role='status'>
                  {t('Loading personal prices…')}
                </span>
              )}
              {prices.error && (
                <ErrorState
                  title={t(
                    'Personal prices unavailable. Showing standard prices.'
                  )}
                  onRetry={() => void prices.retry()}
                />
              )}
            </div>
            <SearchBar
              value={searchInput}
              onChange={setSearchInput}
              onClear={clearSearch}
              placeholder={t(
                'Search model name, provider, endpoint, or tag...'
              )}
              className='w-full lg:max-w-lg'
            />
          </header>

          <div className='catalog-grid'>
            <PricingSidebar
              quotaTypeFilter={quotaTypeFilter}
              endpointTypeFilter={endpointTypeFilter}
              vendorFilter={vendorFilter}
              groupFilter={groupFilter}
              tagFilter={tagFilter}
              onQuotaTypeChange={setQuotaTypeFilter}
              onEndpointTypeChange={setEndpointTypeFilter}
              onVendorChange={setVendorFilter}
              onGroupChange={setGroupFilter}
              onTagChange={setTagFilter}
              vendors={vendors || []}
              groups={[]}
              tags={availableTags}
              models={models || []}
              hasActiveFilters={hasActiveFilters}
              onClearFilters={clearFilters}
              className='catalog-sidebar hover-scrollbar'
            />

            <main className='min-w-0 space-y-4'>
              <CatalogCategories models={models} filters={filters} />
              <PricingToolbar
                filteredCount={filteredModels.length}
                totalCount={models?.length}
                sortBy={sortBy}
                onSortChange={setSortBy}
                tokenUnit={tokenUnit}
                onTokenUnitChange={setTokenUnit}
                showRechargePrice={showRechargePrice}
                onRechargePriceChange={setShowRechargePrice}
                personal={models.some((model) => {
                  const r = prices.rates.get(model.model_name)
                  return r && (r.min !== 1 || r.max !== 1)
                })}
                discounted={filters.onlyDiscounted}
                onDiscountedChange={filters.setOnlyDiscounted}
                viewMode={viewMode}
                onViewModeChange={setViewMode}
                quotaTypeFilter={quotaTypeFilter}
                endpointTypeFilter={endpointTypeFilter}
                vendorFilter={vendorFilter}
                groupFilter={groupFilter}
                tagFilter={tagFilter}
                onQuotaTypeChange={setQuotaTypeFilter}
                onEndpointTypeChange={setEndpointTypeFilter}
                onVendorChange={setVendorFilter}
                onGroupChange={setGroupFilter}
                onTagChange={setTagFilter}
                vendors={vendors || []}
                groups={[]}
                tags={availableTags}
                models={models || []}
                hasActiveFilters={hasActiveFilters}
                activeFilterCount={activeFilterCount}
                onClearFilters={clearFilters}
              />

              <ActiveCatalogFilters filters={filters} />
              {renderPricingContent()}
            </main>
          </div>

          {selectedModel && (
            <CatalogDrawer
              key={selectedModel.model_name}
              model={selectedModel}
              prices={prices}
              endpointMap={endpointMap}
              tokenUnit={tokenUnit}
              initialEndpoint={endpointTypeFilter}
              apiFirst={apiFirst}
              onClose={() => setSelectedModelName(null)}
            />
          )}
        </PageTransition>
      </div>
    </CatalogLayout>
  )
}
