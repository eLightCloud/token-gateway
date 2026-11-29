import { SearchIcon } from '@hugeicons/core-free-icons'
import { HugeiconsIcon } from '@hugeicons/react'
import { useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import {
  InputGroup,
  InputGroupAddon,
  InputGroupInput,
} from '@/components/ui/input-group'
import {
  Select,
  SelectContent,
  SelectGroup,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'

import { BILL_TYPES } from '../constants'
import type { BillFilterOption, BillFilters, BillType } from '../types'

type BillFilterBarProps = {
  filters: BillFilters
  options?: {
    organizations: BillFilterOption[]
    models: BillFilterOption[]
    channels: BillFilterOption[]
  }
  onChange: (patch: Partial<BillFilters>) => void
  onDraftChange?: (dirty: boolean) => void
}

function selectItems(
  allLabel: string,
  options: BillFilterOption[]
): Array<{ value: string; label: string }> {
  return [
    { value: 'all', label: allLabel },
    ...options.map((option) => ({
      value: String(option.value),
      label: option.label,
    })),
  ]
}

function BillSelect(props: {
  label: string
  value: string
  items: Array<{ value: string; label: string }>
  onValueChange: (value: string) => void
}) {
  return (
    <Select
      items={props.items}
      value={props.value}
      onValueChange={(value) => props.onValueChange(value ?? 'all')}
    >
      <SelectTrigger className='w-full justify-between'>
        <span className='text-muted-foreground'>{props.label}:</span>
        <SelectValue />
      </SelectTrigger>
      <SelectContent alignItemWithTrigger={false}>
        <SelectGroup>
          {props.items.map((item) => (
            <SelectItem key={item.value} value={item.value}>
              {item.label}
            </SelectItem>
          ))}
        </SelectGroup>
      </SelectContent>
    </Select>
  )
}

export function BillFilterBar(props: BillFilterBarProps) {
  const { t } = useTranslation()
  const [requestId, setRequestId] = useState(props.filters.requestId ?? '')
  const { onDraftChange } = props

  useEffect(() => {
    setRequestId(props.filters.requestId ?? '')
    onDraftChange?.(false)
  }, [props.filters.requestId, onDraftChange])

  const organizations = selectItems(
    t('All organizations'),
    props.options?.organizations ?? []
  )
  const models = selectItems(t('All models'), props.options?.models ?? [])
  const channels = selectItems(t('All channels'), props.options?.channels ?? [])
  const billTypes = BILL_TYPES.map((item) => ({
    value: item.value,
    label: t(item.labelKey),
  }))

  const submitSearch = () => {
    props.onChange({ requestId: requestId.trim() || undefined, page: 1 })
  }

  return (
    <div className='grid gap-2 sm:grid-cols-2 xl:grid-cols-4'>
      {props.filters.perspective === 'customer' ? (
        <BillSelect
          label={t('Bill type')}
          value={props.filters.billType}
          items={billTypes}
          onValueChange={(value) =>
            props.onChange({ billType: value as BillType, page: 1 })
          }
        />
      ) : null}
      <BillSelect
        label={t('Organization')}
        value={String(props.filters.organizationId ?? 'all')}
        items={organizations}
        onValueChange={(value) =>
          props.onChange({
            organizationId: value === 'all' ? undefined : Number(value),
            page: 1,
          })
        }
      />
      <BillSelect
        label={t('Model')}
        value={props.filters.modelName ?? 'all'}
        items={models}
        onValueChange={(value) =>
          props.onChange({
            modelName: value === 'all' ? undefined : value,
            page: 1,
          })
        }
      />
      <BillSelect
        label={t('Channel')}
        value={String(props.filters.channelId ?? 'all')}
        items={channels}
        onValueChange={(value) =>
          props.onChange({
            channelId: value === 'all' ? undefined : Number(value),
            page: 1,
          })
        }
      />
      <form
        className='flex min-w-0 gap-2 sm:col-span-2'
        onSubmit={(event) => {
          event.preventDefault()
          submitSearch()
        }}
      >
        <InputGroup>
          <InputGroupAddon>
            <HugeiconsIcon icon={SearchIcon} strokeWidth={2} />
          </InputGroupAddon>
          <InputGroupInput
            value={requestId}
            onChange={(event) => {
              setRequestId(event.target.value)
              onDraftChange?.(
                event.target.value.trim() !== (props.filters.requestId ?? '')
              )
            }}
            placeholder={t('Search local or upstream Request ID')}
            aria-label={t('Search local or upstream Request ID')}
          />
        </InputGroup>
        <Button type='submit' variant='outline'>
          {t('Search')}
        </Button>
      </form>
    </div>
  )
}
