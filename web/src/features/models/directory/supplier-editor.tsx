import { Plus, Trash2 } from 'lucide-react'
import { useState } from 'react'
import { useForm, useFieldArray } from 'react-hook-form'
import { useTranslation } from 'react-i18next'

import { ConfirmDialog } from '@/components/confirm-dialog'
import { Dialog } from '@/components/dialog'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { api } from '@/lib/api'
import { requireServerSuccess } from '@/lib/server-error-message'

import { type Directory, type Supplier, useDirectorySave } from './data'

export function SupplierEditor({
  data,
  supplier,
  focus,
  close,
  editable,
}: {
  data: Directory
  supplier: Supplier
  focus?: string
  close: () => void
  editable: boolean
}) {
  const { t } = useTranslation()
  const [confirm, setConfirm] = useState<{
    draft: Supplier
    remove: boolean
    ids: number[]
  }>()
  const form = useForm<Supplier>({ defaultValues: supplier })
  const { fields, append, remove } = useFieldArray({
    control: form.control,
    name: 'addresses',
    keyName: 'rowId',
  })
  const linked = data.catalog.channels.filter(
    (c) => supplier.id && data.supply.bindings[c.id]?.supplier === supplier.id
  )
  const save = useDirectorySave(
    async ({ draft, remove, ids }: NonNullable<typeof confirm>) => {
      requireServerSuccess(
        (
          await api.put('/api/channel/suppliers', {
            supplier: draft,
            remove,
            confirm: ids,
            revision: data.supply.revision,
          })
        ).data
      )
    },
    close
  )
  const review = (draft: Supplier) => {
    const ids = linked
      .filter((c) => {
        const id = data.supply.bindings[c.id].address
        return (
          draft.addresses
            .find((a) => a.id === id)
            ?.url.trim()
            .replace(/\/+$/, '') !==
          supplier.addresses.find((a) => a.id === id)?.url
        )
      })
      .map((c) => c.id)
    const input = { draft, remove: false, ids }
    if (ids.length) setConfirm(input)
    else save.mutate(input)
  }
  return (
    <Dialog
      open
      onOpenChange={(open) => {
        if (!open) close()
      }}
      title={supplier.id ? t('Supplier details') : t('Add supplier')}
      footer={
        editable && (
          <>
            {supplier.id && (
              <Button
                variant='destructive'
                className='me-auto'
                disabled={!!linked.length || save.isPending}
                onClick={() =>
                  setConfirm({ draft: supplier, remove: true, ids: [] })
                }
              >
                {t('Delete')}
              </Button>
            )}
            <Button variant='outline' onClick={close}>
              {t('Cancel')}
            </Button>
            <Button
              type='submit'
              form='supplier-editor'
              disabled={save.isPending}
            >
              {t('Save')}
            </Button>
          </>
        )
      }
    >
      <form id='supplier-editor' onSubmit={form.handleSubmit(review)}>
        <fieldset
          className='grid gap-4 text-sm sm:grid-cols-2'
          disabled={!editable || save.isPending}
        >
          <label>
            {t('Supplier name')}
            <Input required {...form.register('name')} />
          </label>
          <label>
            {t('Short name')}
            <Input {...form.register('alias')} />
          </label>
          <label className='sm:col-span-2'>
            {t('Management console')}
            <Input
              type='url'
              placeholder='https://'
              {...form.register('console')}
            />
          </label>
          <label className='sm:col-span-2'>
            {t('Remarks')}
            <Input {...form.register('remark')} />
          </label>
          <div className='space-y-3 border-t pt-4 sm:col-span-2'>
            <div className='flex items-center justify-between'>
              <strong>{t('API addresses')}</strong>
              {editable && (
                <Button
                  type='button'
                  size='sm'
                  variant='outline'
                  onClick={() => append({ id: '', name: '', url: '' })}
                >
                  <Plus />
                  {t('Add address')}
                </Button>
              )}
            </div>
            {fields.map((field, i) => {
              const users = linked.filter(
                (c) => data.supply.bindings[c.id].address === field.id
              )
              return (
                <div key={field.rowId} className='space-y-1'>
                  <div className='flex gap-2'>
                    <Input
                      className='w-1/3'
                      required
                      aria-label={t('Address name')}
                      placeholder={t('Address name')}
                      {...form.register(`addresses.${i}.name`)}
                    />
                    <Input
                      type='url'
                      required
                      aria-label={t('API address')}
                      autoFocus={!!focus && focus === field.id}
                      placeholder='https://'
                      {...form.register(`addresses.${i}.url`)}
                    />
                    {editable && (
                      <Button
                        type='button'
                        variant='ghost'
                        size='icon'
                        aria-label={t('Remove address')}
                        disabled={fields.length === 1 || !!users.length}
                        onClick={() => remove(i)}
                      >
                        <Trash2 />
                      </Button>
                    )}
                  </div>
                  {!!users.length && (
                    <p className='text-muted-foreground text-xs'>
                      {t('Linked channels')} ·{' '}
                      {users.map((c) => c.name).join('、')}
                    </p>
                  )}
                </div>
              )
            })}
            <p className='text-muted-foreground text-xs'>
              {t(
                'Do not include credentials, query parameters or fragments. Move linked channels before deleting an address.'
              )}
            </p>
          </div>
        </fieldset>
      </form>
      {confirm && (
        <ConfirmDialog
          open
          onOpenChange={(open) => {
            if (!open) setConfirm(undefined)
          }}
          destructive={confirm.remove}
          title={
            confirm.remove
              ? t('Delete supplier?')
              : t('Change the address for these channels?')
          }
          desc={
            confirm.remove
              ? supplier.name
              : linked
                  .filter((c) => confirm.ids.includes(c.id))
                  .map((c) => c.name)
                  .join('、')
          }
          isLoading={save.isPending}
          handleConfirm={() => {
            save.mutate(confirm)
            setConfirm(undefined)
          }}
        />
      )}
    </Dialog>
  )
}
