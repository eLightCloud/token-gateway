import { useInfiniteQuery } from '@tanstack/react-query'
import { useId, useMemo, useRef, useState } from 'react'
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
import { useDebounce } from '@/hooks/use-debounce'
import { toIntlLocale } from '@/i18n/languages'
import { formatNumber } from '@/lib/format'

import {
  getCustomerBillDirectory,
  type CustomerBillSubjectKind,
} from '../customer-bill-api'

type CustomerOption = {
  id: number
  name: string
  username?: string
  disabled?: boolean
  deleted?: boolean
  kind?: CustomerBillSubjectKind
}

export function CustomerBillPicker(props: {
  id?: number
  name?: string
  onSelect: (id: number, kind: CustomerBillSubjectKind) => void
}) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const inputId = useId()
  const input = useRef<HTMLInputElement>(null)
  const pageAction = useRef<HTMLButtonElement>(null)
  const [open, setOpen] = useState(false)
  const [keyword, setKeyword] = useState('')
  const [composing, setComposing] = useState(false)
  const [selected, setSelected] = useState<CustomerOption>()
  const search = useDebounce(keyword.trim(), 200)
  const waitingForSearch = composing || search !== keyword.trim()
  const customers = useInfiniteQuery({
    queryKey: ['platform-customer-bill-directory', search],
    initialPageParam: { id: 0 } as { id: number; rank?: number },
    queryFn: ({ pageParam, signal }) =>
      getCustomerBillDirectory(search, pageParam, signal),
    getNextPageParam: (page) =>
      page.next_before_id
        ? { id: page.next_before_id, rank: page.next_rank }
        : undefined,
    enabled: open && !waitingForSearch,
  })
  const options = useMemo(
    () =>
      customers.data?.pages.flatMap((page) =>
        page.items.map(
          ({ id, display_name, username, disabled, deleted, kind }) => ({
            id,
            name: display_name || username,
            username,
            disabled,
            deleted,
            kind,
          })
        )
      ) ?? [],
    [customers.data]
  )
  const total = customers.data?.pages[0]?.total ?? 0
  let value: CustomerOption | null = null
  if (props.id) {
    const selectedName = selected?.id === props.id ? selected.name : ''
    value = {
      id: props.id,
      name: props.name || selectedName,
    }
  }
  const valueLabel = (item: CustomerOption) =>
    item.name ? `${item.name} · #${item.id}` : `#${item.id}`
  const selectedLabel = value ? valueLabel(value) : ''
  let empty = t('No customers found')
  if (waitingForSearch || customers.isPending) empty = t('Searching...')
  else if (customers.isLoadingError) empty = t('Failed to load')
  let moreLabel = t('Load more')
  if (customers.isFetchingNextPage) moreLabel = t('Loading...')
  else if (customers.isLoadingError || customers.isFetchNextPageError) {
    moreLabel = t('Retry')
  }
  const subjectLabels = {
    direct: t('Direct customer'),
    agent: t('Agent account'),
    agent_customer: t('Agent customer'),
  }
  return (
    <div className='flex min-w-0 items-center gap-2'>
      <Label htmlFor={inputId}>{t('Customer')}</Label>
      <Combobox
        value={value}
        open={open}
        items={waitingForSearch ? [] : options}
        itemToStringLabel={valueLabel}
        isItemEqualToValue={(item, chosen) => item.id === chosen.id}
        filter={null}
        inputValue={open ? keyword : selectedLabel}
        onOpenChange={(next) => {
          setOpen(next)
          if (!next) {
            setKeyword('')
            setComposing(false)
          }
        }}
        onInputValueChange={(text, details) => {
          if (details.reason === 'input-change') {
            setKeyword(text)
            setOpen(true)
          }
        }}
        onValueChange={(item) => {
          if (!item?.kind) return
          setSelected(item)
          props.onSelect(item.id, item.kind)
        }}
      >
        <ComboboxInput
          id={inputId}
          ref={input}
          triggerAriaLabel={t('Search by customer name or ID')}
          placeholder={t('Search by customer name or ID')}
          className='w-56 max-w-full'
          onCompositionStart={() => setComposing(true)}
          onCompositionEnd={(event) => {
            setKeyword(event.currentTarget.value)
            setComposing(false)
          }}
          onKeyDown={(event) => {
            // The portal footer is outside the combobox's arrow-key list.
            if (
              event.key === 'Tab' &&
              !event.shiftKey &&
              open &&
              pageAction.current &&
              !pageAction.current.disabled
            ) {
              event.preventDefault()
              pageAction.current.focus()
            }
          }}
        />
        <ComboboxContent className='flex flex-col'>
          <ComboboxEmpty>{empty}</ComboboxEmpty>
          <ComboboxList className='min-h-0'>
            {(item: CustomerOption) => (
              <ComboboxItem key={item.id} value={item}>
                <div className='min-w-0'>
                  <div className='break-words'>{item.name}</div>
                  <div className='text-muted-foreground text-xs break-words'>
                    {item.username !== item.name &&
                      item.username &&
                      `${item.username} · `}
                    #{item.id}
                    {item.kind && ` · ${subjectLabels[item.kind]}`}
                    {item.deleted && ` · ${t('Deleted')}`}
                    {item.disabled && !item.deleted && ` · ${t('Disabled')}`}
                  </div>
                </div>
              </ComboboxItem>
            )}
          </ComboboxList>
          {!waitingForSearch &&
            (options.length > 0 || customers.isLoadingError) && (
              <div className='flex shrink-0 flex-wrap items-center justify-between gap-1 border-t px-2 py-1'>
                {options.length > 0 && (
                  <span role='status' className='text-muted-foreground text-xs'>
                    {t('Showing {{shown}} of {{total}} customers', {
                      shown: formatNumber(options.length, locale),
                      total: formatNumber(total, locale),
                    })}
                  </span>
                )}
                {(customers.isLoadingError || customers.hasNextPage) && (
                  <Button
                    ref={pageAction}
                    size='sm'
                    variant='ghost'
                    disabled={customers.isFetching}
                    onKeyDown={(event) => {
                      if (event.key !== 'Tab' && event.key !== 'Escape') return
                      input.current?.focus()
                      if (event.key === 'Escape' || event.shiftKey) {
                        event.preventDefault()
                      }
                      if (event.key === 'Escape' || !event.shiftKey) {
                        setOpen(false)
                        setKeyword('')
                      }
                    }}
                    onClick={() => {
                      input.current?.focus()
                      if (customers.isLoadingError) {
                        void customers.refetch()
                      } else {
                        void customers.fetchNextPage({ cancelRefetch: false })
                      }
                    }}
                  >
                    {moreLabel}
                  </Button>
                )}
              </div>
            )}
        </ComboboxContent>
      </Combobox>
    </div>
  )
}
