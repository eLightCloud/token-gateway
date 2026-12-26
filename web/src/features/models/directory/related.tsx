import { useNavigate } from '@tanstack/react-router'
import { ChevronRight } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Dialog } from '@/components/dialog'
import { Button } from '@/components/ui/button'
import { legacyAddressLabel } from '@/features/channels/lib/legacy-address'

import { useDirectory } from './data'

type Item = {
  id?: string | number
  label: string
  detail?: string
  select: () => void
}
export function Related({ title, items }: { title: string; items: Item[] }) {
  const [open, setOpen] = useState(false)
  if (!items.length) return <span className='text-muted-foreground'>—</span>
  return (
    <>
      <button
        type='button'
        aria-haspopup='dialog'
        className='text-primary block w-full max-w-64 cursor-pointer truncate text-start hover:underline'
        onClick={() => setOpen(true)}
      >
        <span className='sr-only'>{title} </span>
        {items.map((i) => i.label).join('、')}
      </button>
      {open && (
        <Dialog
          open
          onOpenChange={setOpen}
          title={title}
          bodyClassName='divide-y'
        >
          {items.map((item) => (
            <Button
              key={item.id ?? item.label}
              variant='ghost'
              className='h-auto w-full justify-between py-3 text-start whitespace-normal'
              onClick={() => {
                setOpen(false)
                item.select()
              }}
            >
              <span className='min-w-0 break-all'>
                {item.label}
                {item.detail && (
                  <span className='text-muted-foreground block text-xs'>
                    {item.detail}
                  </span>
                )}
              </span>
              <ChevronRight />
            </Button>
          ))}
        </Dialog>
      )}
    </>
  )
}

export function ChannelModels({ ids }: { ids: string[] }) {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const { data } = useDirectory()
  return (
    <Related
      title={t('Models')}
      items={ids.map((id) => ({
        id,
        label: data?.catalog.models[id]?.display_name || id,
        detail: data?.catalog.models[id]?.display_name ? id : undefined,
        select: () =>
          void navigate({
            to: '/models/$section',
            params: { section: 'metadata' },
            search: { detail: id },
          }),
      }))}
    />
  )
}
export function ChannelSupplier({
  id,
  baseUrl,
}: {
  id: number
  baseUrl?: string | null
}) {
  const { t } = useTranslation()
  const { data } = useDirectory()
  const navigate = useNavigate({ from: '/channels/' })
  const b = data?.supply.bindings[id]
  const supplier = data?.supply.suppliers.find((s) => s.id === b?.supplier)
  const url =
    supplier?.addresses.find((a) => a.id === b?.address)?.url ||
    legacyAddressLabel(baseUrl)
  return (
    <button
      type='button'
      onClick={() =>
        void navigate({
          to: '/channels',
          search: (prev) => ({ ...prev, edit: id }),
        })
      }
      className='hover:text-primary w-full max-w-52 cursor-pointer truncate text-start'
    >
      {supplier?.name || t('Unassigned')}
      {data && !b && url && <> · {t('Manual URL')}</>}
      {url && (
        <span
          className='text-muted-foreground block truncate text-xs'
          title={url}
        >
          {url}
        </span>
      )}
    </button>
  )
}
