import { X } from 'lucide-react'
import { useMemo } from 'react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import { ToggleGroup, ToggleGroupItem } from '@/components/ui/toggle-group'
import { toIntlLocale } from '@/i18n/languages'
import { formatNumber } from '@/lib/format'

import {
  FILTER_ALL,
  getEndpointTypeLabels,
  getQuotaTypeLabels,
} from '../constants'
import type { useFilters } from '../hooks/use-filters'
import {
  catalogCategories,
  catalogCategory,
  categoryNames,
} from '../lib/catalog-categories'
import type { PricingModel } from '../types'

type Filters = ReturnType<typeof useFilters>

export function CatalogCategories({
  models,
  filters,
}: {
  models: PricingModel[]
  filters: Filters
}) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const names = categoryNames(t)
  const counts = useMemo(() => {
    const counts = new Map<string, number>([['all', models.length]])
    for (const model of models) {
      const category = catalogCategory(model)
      counts.set(category, (counts.get(category) ?? 0) + 1)
    }
    return counts
  }, [models])
  const category = filters.filterState.category ?? 'all'
  const items = ['all', ...catalogCategories] as const
  return (
    <div className='catalog-categories'>
      <ToggleGroup
        aria-label={t('Model category')}
        value={[category]}
        onValueChange={(values) => {
          if (values.length) {
            filters.setCategory(
              catalogCategories.find((item) => item === values[0])
            )
          }
        }}
      >
        {items.map(
          (item) =>
            (counts.has(item) ||
              item === category ||
              (item !== 'other' && item !== 'audio')) && (
              <ToggleGroupItem
                key={item}
                value={item}
                disabled={!counts.has(item) && item !== category}
              >
                {names[item]}{' '}
                <span>{formatNumber(counts.get(item) ?? 0, locale)}</span>
              </ToggleGroupItem>
            )
        )}
      </ToggleGroup>
    </div>
  )
}

export function ActiveCatalogFilters({ filters }: { filters: Filters }) {
  const { t } = useTranslation()
  const quotas: Record<string, string> = {
    ...getQuotaTypeLabels(t),
    dynamic: t('Dynamic Pricing'),
  }
  const endpoints: Record<string, string> = getEndpointTypeLabels(t)
  const items = [
    {
      title: t('Vendor'),
      value: filters.vendorFilter,
      set: filters.setVendorFilter,
    },
    {
      title: t('Pricing Type'),
      value: filters.quotaTypeFilter,
      set: filters.setQuotaTypeFilter,
      label: quotas[filters.quotaTypeFilter],
    },
    {
      title: t('Group'),
      value: filters.groupFilter,
      set: filters.setGroupFilter,
    },
    {
      title: t('Endpoint Type'),
      value: filters.endpointTypeFilter,
      set: filters.setEndpointTypeFilter,
      label: endpoints[filters.endpointTypeFilter],
    },
    {
      title: t('Model Tags'),
      value: filters.tagFilter,
      set: filters.setTagFilter,
    },
  ]
  if (!filters.activeFilterCount) return null
  return (
    <div className='flex flex-wrap gap-2'>
      {items
        .filter((item) => item.value !== FILTER_ALL)
        .map((item) => (
          <Button
            key={item.title}
            variant='secondary'
            size='sm'
            onClick={() => item.set(FILTER_ALL)}
            className='text-primary max-w-full'
          >
            <span className='sr-only'>{t('Remove filter')}</span>
            <span className='truncate'>
              {item.title} · {item.label ?? item.value}
            </span>
            <X aria-hidden />
          </Button>
        ))}
    </div>
  )
}
