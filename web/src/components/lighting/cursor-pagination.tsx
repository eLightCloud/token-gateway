import type { ReactNode } from 'react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import {
  Select,
  SelectContent,
  SelectGroup,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { cn } from '@/lib/utils'

const PAGE_SIZES = [10, 20, 30, 40, 50, 100].map((size) => ({
  value: String(size),
  label: String(size),
}))

export function CursorPagination(props: {
  canGoBack: boolean
  canGoNext: boolean
  busy?: boolean
  onPrevious?: () => void
  onNext: () => void
  onFirst?: () => void
  onRefresh?: () => void
  pageSize?: number
  onPageSizeChange?: (size: number) => void
  previousLabel?: string
  nextLabel?: string
  status?: ReactNode
  className?: string
}) {
  const { t } = useTranslation()
  const pageSizeControlled =
    props.pageSize !== undefined && props.onPageSizeChange !== undefined
  return (
    <nav
      aria-label={t('Page')}
      data-slot='cursor-pagination'
      className={cn(
        'flex flex-wrap items-center justify-end gap-2',
        props.className
      )}
    >
      {props.status && (
        <span className='text-muted-foreground me-auto text-sm tabular-nums'>
          {props.status}
        </span>
      )}
      {props.onRefresh && (
        <Button
          variant='outline'
          size='sm'
          className='max-sm:h-11'
          disabled={props.busy}
          onClick={props.onRefresh}
        >
          {t('Refresh latest')}
        </Button>
      )}
      {pageSizeControlled && (
        <Select
          items={PAGE_SIZES}
          value={String(props.pageSize)}
          disabled={props.busy}
          onValueChange={(value) => {
            if (value) props.onPageSizeChange?.(Number(value))
          }}
        >
          <SelectTrigger
            aria-label={t('Rows per page')}
            className='max-sm:h-11'
          >
            <SelectValue />
          </SelectTrigger>
          <SelectContent side='top'>
            <SelectGroup>
              {PAGE_SIZES.map((size) => (
                <SelectItem key={size.value} value={size.value}>
                  {size.label}
                </SelectItem>
              ))}
            </SelectGroup>
          </SelectContent>
        </Select>
      )}
      {props.onFirst ? (
        <Button
          variant='outline'
          size='sm'
          className='max-sm:h-11'
          disabled={!props.canGoBack || props.busy}
          onClick={props.onFirst}
        >
          {t('First page')}
        </Button>
      ) : (
        <Button
          variant='outline'
          size='sm'
          className='max-sm:h-11'
          disabled={!props.canGoBack || !props.onPrevious || props.busy}
          onClick={props.onPrevious}
        >
          {props.previousLabel ?? t('Previous')}
        </Button>
      )}
      <Button
        variant='outline'
        size='sm'
        className='max-sm:h-11'
        disabled={!props.canGoNext || props.busy}
        onClick={props.onNext}
      >
        {props.nextLabel ?? t('Next')}
      </Button>
    </nav>
  )
}
