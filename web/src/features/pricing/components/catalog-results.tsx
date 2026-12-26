import type { ColumnDef } from '@tanstack/react-table'
import { Code2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { CopyButton } from '@/components/copy-button'
import {
  DataTablePagination,
  DataTableRow,
  DataTableView,
  useDataTable,
} from '@/components/data-table'
import { Button } from '@/components/ui/button'
import { formatCompactNumber, formatNumber } from '@/lib/format'
import { getLobeIcon } from '@/lib/lobe-icon'

import { getEndpointTypeLabels, type EndpointTypeOption } from '../constants'
import type { CatalogPrices } from '../hooks/use-catalog-prices'
import {
  categoryNames,
  catalogCategory,
  catalogPageSizes,
} from '../lib/catalog-categories'
import {
  getCatalogEndpointTypes,
  getCatalogEndpointLabels,
} from '../lib/catalog-endpoints'
import type { Rate } from '../lib/catalog-prices'
import type { PricingModel } from '../types'
import { ListQuote, RateBadge } from './catalog-quote'
import { ModelCardGrid, type ModelCardGridProps } from './model-card-grid'
import { ModelPerfBadge } from './model-perf-badge'

type CatalogResultsProps = Pick<ModelCardGridProps, 'models' | 'tokenUnit'> & {
  initialEndpoint: string
  prices: CatalogPrices
  onModelClick: (name: string, api?: boolean) => void
  view: 'table' | 'card'
  page?: number
  pageSize?: number
  onPageChange: (page: number, size: number) => void
}

export function CatalogIdentity({
  model,
  rate,
  detail = false,
}: {
  model: PricingModel
  rate?: Rate
  detail?: boolean
}) {
  const { t } = useTranslation()
  const icon = model.icon || model.vendor_icon
  const category = catalogCategory(model)
  const description = [
    model.vendor_name,
    model.context_length && formatCompactNumber(model.context_length, 'en-US'),
    category !== 'other' && categoryNames(t)[category],
  ]
    .filter(Boolean)
    .join(' · ')
  return (
    <div className='flex min-w-0 items-center gap-3'>
      {icon && (
        <span aria-hidden className='shrink-0'>
          {getLobeIcon(icon, detail ? 38 : 28)}
        </span>
      )}
      <div className='min-w-0'>
        <div className='flex items-center gap-1'>
          <strong
            className={
              detail
                ? 'text-xl leading-tight wrap-anywhere'
                : 'min-w-0 text-[15px] leading-snug font-semibold wrap-anywhere'
            }
          >
            {model.display_name || model.model_name}
          </strong>
          <CopyButton
            value={model.model_name}
            className='text-muted-foreground size-6'
            iconClassName='size-3.5'
            tooltip={t('Copy model name')}
          />
        </div>
        {model.display_name && model.display_name !== model.model_name && (
          <div className='text-muted-foreground font-mono text-xs wrap-anywhere'>
            {model.model_name}
          </div>
        )}
        {description && (
          <div className='text-muted-foreground text-xs wrap-anywhere'>
            {description}
          </div>
        )}
        {!detail && <RateBadge rate={rate} />}
      </div>
    </div>
  )
}

export function CatalogResults(props: CatalogResultsProps) {
  const { t } = useTranslation()
  const pageSize = props.pageSize ?? 10
  const pageCount = Math.max(1, Math.ceil(props.models.length / pageSize))
  const pagination = {
    pageSize,
    pageIndex: Math.min(props.page ?? 1, pageCount) - 1,
  }
  const price = (
    model: PricingModel,
    part: 'billing' | 'prices' | 'cache' | 'card'
  ) => (
    <ListQuote
      model={model}
      rate={props.prices.rates.get(model.model_name)}
      part={part}
      unit={props.tokenUnit ?? 'M'}
    />
  )
  const identity = (model: PricingModel) => (
    <CatalogIdentity
      model={model}
      rate={props.prices.rates.get(model.model_name)}
    />
  )
  const protocol = (model: PricingModel) => {
    const types = getCatalogEndpointTypes(model)
    const labels = getCatalogEndpointLabels(model, t)
    if (!types.length) {
      return (
        <span className='text-muted-foreground text-xs'>
          {labels[0] ?? '—'}
        </span>
      )
    }
    const type = types.includes(props.initialEndpoint)
      ? props.initialEndpoint
      : types[0]
    return (
      <Button
        variant='link'
        size='sm'
        className='h-auto max-w-full min-w-0 gap-1 p-0 text-xs'
        title={labels.join(', ')}
        onClick={() => props.onModelClick(model.model_name, true)}
      >
        <span className='truncate'>
          {getEndpointTypeLabels(t)[type as EndpointTypeOption] ?? type}
        </span>
        {types.length > 1 && <span>+{formatNumber(types.length - 1)}</span>}
      </Button>
    )
  }
  const actions = (model: PricingModel) => (
    <div className='flex items-center justify-end gap-2'>
      {!model.catalog_endpoint_display?.status &&
        getCatalogEndpointLabels(model, t).length > 0 && (
          <Button
            variant='outline'
            size='sm'
            className='px-2'
            onClick={() => props.onModelClick(model.model_name, true)}
          >
            <Code2 aria-hidden className='size-3.5' />
            {t('Call API')}
          </Button>
        )}
      <Button
        variant='link'
        size='sm'
        className='px-0'
        onClick={() => props.onModelClick(model.model_name)}
      >
        {t('Details')}
      </Button>
    </div>
  )
  const columns: ColumnDef<PricingModel>[] = [
    {
      id: 'model',
      header: t('Model name'),
      cell: ({ row }) => identity(row.original),
    },
    {
      id: 'billing',
      header: t('Pricing Type'),
      cell: ({ row }) => price(row.original, 'billing'),
    },
    {
      id: 'prices',
      header: () => (
        <div className='grid grid-cols-2 gap-2 text-right'>
          <span>{t('Input')}</span>
          <span>{t('Output')}</span>
        </div>
      ),
      cell: ({ row }) => price(row.original, 'prices'),
    },
    {
      id: 'cache',
      header: () => <div className='text-right'>{t('Cache Read')}</div>,
      cell: ({ row }) => price(row.original, 'cache'),
    },
    {
      id: 'endpoints',
      header: t('Supported endpoints'),
      cell: ({ row }) => protocol(row.original),
    },
    {
      id: 'details',
      header: () => null,
      cell: ({ row }) => actions(row.original),
    },
  ]
  const { table } = useDataTable({
    data: props.models,
    columns,
    pageCount,
    pagination,
    getRowId: (model) => model.model_name,
    autoResetPageIndex: false,
    onPaginationChange: (updater) => {
      const next = typeof updater === 'function' ? updater(pagination) : updater
      props.onPageChange(next.pageIndex + 1, next.pageSize)
      document
        .querySelector('.catalog-categories')
        ?.scrollIntoView?.({ block: 'start' })
    },
    manualPagination: false,
    withFilteredRowModel: false,
    withSortedRowModel: false,
    withFacetedRowModel: false,
  })
  return (
    <>
      {props.view === 'card' ? (
        <ModelCardGrid
          {...props}
          models={table.getRowModel().rows.map((row) => row.original)}
          renderCard={(model, perf) => (
            <article
              key={model.model_name}
              className='bg-card hover:border-primary/40 flex min-w-0 cursor-pointer flex-col gap-4 rounded-xl border p-5'
              onClick={(event) => {
                if (!(event.target as Element).closest('button,a')) {
                  props.onModelClick(model.model_name)
                }
              }}
            >
              {identity(model)}
              <div className='flex items-center gap-2'>
                {price(model, 'billing')}
                {protocol(model)}
              </div>
              <div className='bg-muted/50 rounded-lg p-3 wrap-anywhere'>
                {price(model, 'card')}
              </div>
              <div className='mt-auto'>
                {perf && <ModelPerfBadge perf={perf} />}
                {actions(model)}
              </div>
            </article>
          )}
          paginated
        />
      ) : (
        <DataTableView
          table={table}
          tableClassName='catalog-table'
          containerClassName='catalog-frame'
          renderRow={(row) => (
            <DataTableRow
              key={row.id}
              row={row}
              cellRenderColumns={columns}
              className='cursor-pointer'
              onClick={(event) => {
                if (!(event.target as Element).closest('button,a')) {
                  props.onModelClick(row.original.model_name)
                }
              }}
            />
          )}
        />
      )}
      <DataTablePagination
        table={table}
        pageSizeOptions={catalogPageSizes}
        wrap
      />
    </>
  )
}
