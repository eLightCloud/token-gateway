import { useNavigate } from '@tanstack/react-router'
import { useForm, FormProvider } from 'react-hook-form'
import { useTranslation } from 'react-i18next'

import { Dialog } from '@/components/dialog'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { NativeSelect } from '@/components/ui/native-select'
import { Textarea } from '@/components/ui/textarea'
import { updateSystemOption } from '@/features/system-settings/api'
import { ModelVisibilityFields } from '@/features/system-settings/general/model-visibility-fields'
import {
  modelVisibilityOptionKeys,
  type ModelVisibilityValues,
} from '@/features/system-settings/general/model-visibility-options'
import { api } from '@/lib/api'
import { formatNumber } from '@/lib/format'
import { requireServerSuccess } from '@/lib/server-error-message'

import { VendorCatalogRegionsDialog } from '../components/dialogs/vendor-catalog-regions-dialog'
import {
  type Directory,
  type DirectoryModel,
  channelName,
  linkedSupplier,
  useDirectorySave,
} from './data'

export function ModelEditor({
  data,
  model,
  close,
}: {
  data: Directory
  model: DirectoryModel
  close: () => void
}) {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const { register, handleSubmit } = useForm({
    defaultValues: {
      display_name: model.display_name,
      description: model.description,
      tags: model.tags,
      brand: model.brand,
      hidden: model.hidden,
    },
  })
  const save = useDirectorySave(
    async (
      draft: Pick<
        DirectoryModel,
        'display_name' | 'description' | 'brand' | 'tags' | 'hidden'
      >
    ) => {
      requireServerSuccess(
        (await api.put('/api/models/directory', { id: model.id, ...draft }))
          .data
      )
    },
    close
  )
  return (
    <Dialog
      open
      onOpenChange={(v) => {
        if (!v) close()
      }}
      title={model.display_name || model.id}
      description={model.id}
      footer={
        <>
          <Button variant='outline' onClick={close}>
            {t('Cancel')}
          </Button>
          <Button
            form='directory-model'
            type='submit'
            disabled={save.isPending}
          >
            {t('Save')}
          </Button>
        </>
      }
    >
      <form
        id='directory-model'
        onSubmit={handleSubmit((v) => save.mutate(v))}
        className='grid gap-4 text-sm sm:grid-cols-2'
      >
        <label>
          {t('Display name')}
          <Input placeholder={model.id} {...register('display_name')} />
        </label>
        <label>
          {t('Model manufacturer')}
          <NativeSelect className='w-full' {...register('brand')}>
            <option value=''>{t('Automatic')}</option>
            {data.catalog.manufacturers.map((name) => (
              <option key={name}>{name}</option>
            ))}
          </NativeSelect>
        </label>
        <label className='sm:col-span-2'>
          {t('Description')}
          <Textarea {...register('description')} />
        </label>
        <label className='sm:col-span-2'>
          {t('Tags')}
          <Input {...register('tags')} />
        </label>
        <label className='flex items-center gap-2 sm:col-span-2'>
          <input type='checkbox' {...register('hidden')} />
          {t('Hide from the catalog')}
        </label>
        <p className='text-muted-foreground sm:col-span-2'>
          {t('Catalog edits do not change pricing, routing or API access.')}
        </p>
        <div className='space-y-2 border-t pt-3 sm:col-span-2'>
          <strong>
            {t('Source channels')} · {t('Available')}{' '}
            {formatNumber(model.sources.filter((s) => s.enabled).length)} /{' '}
            {formatNumber(model.sources.length)}
          </strong>
          {model.sources.map((s) => (
            <Button
              key={s.channel}
              type='button'
              variant='ghost'
              className='h-auto w-full justify-between text-start whitespace-normal'
              onClick={() =>
                void navigate({ to: '/channels', search: { edit: s.channel } })
              }
            >
              <span className='min-w-0 break-all'>
                {channelName(data, s.channel)} ·{' '}
                {linkedSupplier(data, s.channel)?.name || t('Unassigned')}
                <span className='text-muted-foreground block font-mono text-xs'>
                  {s.target || '—'}
                </span>
              </span>
              <span>{s.enabled ? t('Available') : t('Unavailable')}</span>
            </Button>
          ))}
        </div>
      </form>
    </Dialog>
  )
}
export function VisibilitySettings({
  data,
  close,
  root,
}: {
  data: Directory
  close: () => void
  root: boolean
}) {
  const { t } = useTranslation()
  const defaults = {
    domesticModelsOnly: data.visibility.domestic_only,
    discountedModelsOnly: data.visibility.discounted_only,
  }
  const form = useForm({ defaultValues: defaults })
  const save = useDirectorySave(async (values: ModelVisibilityValues) => {
    for (const k of Object.keys(defaults) as (keyof ModelVisibilityValues)[]) {
      if (values[k] !== defaults[k]) {
        requireServerSuccess(
          await updateSystemOption({
            key: modelVisibilityOptionKeys[k],
            value: values[k],
          })
        )
      }
    }
  }, close)
  return (
    <Dialog
      open
      onOpenChange={(v) => {
        if (!v) close()
      }}
      title={t('Catalog visibility')}
      footer={
        root && (
          <Button
            form='catalog-settings'
            type='submit'
            disabled={save.isPending}
          >
            {t('Save Changes')}
          </Button>
        )
      }
    >
      <FormProvider {...form}>
        <form
          id='catalog-settings'
          onSubmit={form.handleSubmit((v) => save.mutate(v))}
        >
          <fieldset className='space-y-4 pb-4' disabled={!root}>
            <ModelVisibilityFields />
          </fieldset>
        </form>
      </FormProvider>
      <VendorCatalogRegionsDialog />
    </Dialog>
  )
}
