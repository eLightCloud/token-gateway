import { useId, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import {
  Combobox,
  ComboboxContent,
  ComboboxEmpty,
  ComboboxInput,
  ComboboxItem,
  ComboboxList,
} from '@/components/ui/combobox'
import { Label } from '@/components/ui/label'

import type { ChannelBillOption } from '../channel-bill-api'

export function ChannelBillPicker(props: {
  items: ChannelBillOption[]
  id?: number
  loading: boolean
  failed: boolean
  onRetry: () => void
  onSelect: (id?: number) => void
}) {
  const { t } = useTranslation()
  const field = useId()
  const [open, setOpen] = useState(false)
  const [keyword, setKeyword] = useState('')
  const all = {
    id: -1,
    name: t('All channels'),
    disabled: false,
    deleted: false,
  }
  const term = keyword.trim().toLowerCase()
  const byID = /^#\d+$/.test(term)
  const items = [all, ...props.items].filter((item) => {
    if (!term) return true
    if (byID) return item.id >= 0 && item.id === Number(term.slice(1))
    return label(item).toLowerCase().includes(term)
  })
  const selected =
    props.id === undefined
      ? all
      : (props.items.find((item) => item.id === props.id) ?? {
          ...all,
          id: props.id,
          name: '',
        })
  let empty = t('No channels found')
  if (props.loading) empty = t('Loading...')
  else if (props.failed) empty = t('Failed to load')

  function label(item: ChannelBillOption) {
    if (item.id < 0) return item.name
    if (item.id === 0) return t('Unassigned channel')
    return item.name ? `${item.name} · #${item.id}` : `#${item.id}`
  }

  return (
    <div className='flex min-w-0 items-center gap-2'>
      <Label htmlFor={field}>{t('Channel')}</Label>
      <Combobox
        value={selected}
        items={items}
        open={open}
        inputValue={open ? keyword : label(selected)}
        filter={null}
        itemToStringLabel={label}
        isItemEqualToValue={(item, value) => item.id === value.id}
        onInputValueChange={(value, details) => {
          if (details.reason === 'input-change') {
            setKeyword(value)
            setOpen(true)
          }
        }}
        onOpenChange={(value) => {
          setOpen(value)
          if (!value) setKeyword('')
        }}
        onValueChange={(value) => {
          if (value) props.onSelect(value.id < 0 ? undefined : value.id)
        }}
      >
        <ComboboxInput
          id={field}
          placeholder={t('Search by channel name or ID')}
          triggerAriaLabel={t('Search by channel name or ID')}
          className='w-56 max-w-full'
        />
        <ComboboxContent>
          <ComboboxEmpty>{empty}</ComboboxEmpty>
          <ComboboxList>
            {(item: ChannelBillOption) => (
              <ComboboxItem key={item.id} value={item}>
                <span className='wrap-anywhere'>{label(item)}</span>
                {item.deleted && (
                  <span className='text-muted-foreground text-xs'>
                    {t('Removed channel')}
                  </span>
                )}
                {item.disabled && (
                  <span className='text-muted-foreground text-xs'>
                    {t('Disabled')}
                  </span>
                )}
              </ComboboxItem>
            )}
          </ComboboxList>
        </ComboboxContent>
      </Combobox>
      {props.failed && (
        <Button variant='outline' size='sm' onClick={props.onRetry}>
          {t('Retry')}
        </Button>
      )}
    </div>
  )
}
