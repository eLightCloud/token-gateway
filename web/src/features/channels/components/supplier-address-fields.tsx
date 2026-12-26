import { Link } from '@tanstack/react-router'
import { useFormContext } from 'react-hook-form'
import { useTranslation } from 'react-i18next'

import { NativeSelect } from '@/components/ui/native-select'
import { useDirectory } from '@/features/models/directory/data'

import type { ChannelFormValues } from '../lib/channel-form'
import { legacyAddressLabel } from '../lib/legacy-address'
import type { Channel } from '../types'

export function SupplierAddressFields({ saved }: { saved?: Channel }) {
  const legacy = !!saved && !saved.supply
  const original = legacyAddressLabel(saved?.base_url)
  const { t } = useTranslation()
  const {
    watch,
    setValue,
    formState: { errors },
  } = useFormContext<ChannelFormValues>()
  const { data, isLoading, isError, refetch } = useDirectory()
  const binding = watch('supply')
  const suppliers = data?.supply.suppliers || []
  const selected = suppliers.find((s) => s.id === binding?.supplier)
  const choose = (id: string, address?: string) => {
    if (legacy && !id) {
      setValue('supply', undefined, { shouldDirty: true })
      setValue('base_url', saved?.base_url || '', {
        shouldDirty: true,
        shouldValidate: true,
      })
      return
    }
    const supplier = suppliers.find((s) => s.id === id)
    const endpoint = supplier?.addresses.find((a) => a.id === address)
    setValue(
      'supply',
      { supplier: id, address: endpoint?.id || '' },
      { shouldDirty: true }
    )
    setValue('base_url', endpoint?.url || '', {
      shouldDirty: true,
      shouldValidate: true,
    })
  }
  if (isError) {
    return (
      <button type='button' onClick={() => void refetch()}>
        {t('Retry')}
      </button>
    )
  }
  if (isLoading) return <span>{t('Loading...')}</span>
  return (
    <div className='space-y-2 text-sm'>
      {legacy && (
        <div className='bg-muted/50 space-y-1 rounded-md p-3 text-xs'>
          <div className='break-all'>
            {t('Original API address')} ·{' '}
            <code>{original || t('Default address')}</code>
          </div>
          <p className='text-muted-foreground'>
            {binding
              ? t(
                  'Saving will switch this channel to the selected supplier address.'
                )
              : t(
                  'Keep the original address or choose a supplier to migrate this channel.'
                )}
          </p>
        </div>
      )}
      <div className='grid gap-3 sm:grid-cols-[1fr_2fr]'>
        <label className='min-w-0'>
          {t('Supplier')}
          <NativeSelect
            className='mt-1 w-full'
            aria-required={!legacy}
            aria-invalid={!!errors.base_url && !selected}
            value={selected?.id || ''}
            onChange={(e) => {
              const id = e.target.value
              const addresses = suppliers.find((s) => s.id === id)?.addresses
              choose(id, addresses?.length === 1 ? addresses[0].id : undefined)
            }}
          >
            <option value=''>
              {legacy ? t('Keep original address') : t('Select supplier')}
            </option>
            {suppliers.map((s) => (
              <option value={s.id} key={s.id}>
                {s.name}
              </option>
            ))}
          </NativeSelect>
        </label>
        <label className='min-w-0'>
          {t('API address')}
          <NativeSelect
            className='mt-1 w-full'
            disabled={!selected}
            aria-required
            aria-invalid={!!errors.base_url && !!selected}
            value={binding?.address || ''}
            onChange={(e) => choose(selected?.id || '', e.target.value)}
          >
            <option value=''>
              {legacy && !binding
                ? original || t('Default address')
                : t('Select API address')}
            </option>
            {selected?.addresses.map((a) => (
              <option value={a.id} key={a.id}>
                {a.name} · {a.url}
              </option>
            ))}
          </NativeSelect>
        </label>
      </div>
      {errors.base_url?.message && (
        <p className='text-destructive' role='alert'>
          {t(errors.base_url.message)}
        </p>
      )}
      <Link
        to='/models/$section'
        params={{ section: 'vendors' }}
        target='_blank'
        className='text-primary text-xs hover:underline'
      >
        {t('Manage suppliers and addresses')}
      </Link>
    </div>
  )
}
