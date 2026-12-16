/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/
import { zodResolver } from '@hookform/resolvers/zod'
import { useQuery } from '@tanstack/react-query'
import { Controller, useForm, useWatch } from 'react-hook-form'
import { useTranslation } from 'react-i18next'

import { Dialog } from '@/components/dialog'
import { Button } from '@/components/ui/button'
import { Combobox } from '@/components/ui/combobox'
import {
  Field,
  FieldDescription,
  FieldError,
  FieldGroup,
  FieldLabel,
} from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import { Spinner } from '@/components/ui/spinner'

import { getAssetModels, type AssetKey } from '../api'
import {
  acceptedTypes,
  uploadSchema,
  type UploadInput,
} from '../lib/asset-input'
import { AssetKeyField } from './asset-key-field'

export function UploadDialog(props: {
  userId: number
  keys: AssetKey[]
  pending: boolean
  close: () => void
  upload: (input: UploadInput) => void
}) {
  const { t } = useTranslation()
  const form = useForm({
    resolver: zodResolver(uploadSchema(t)),
    defaultValues: { token: '', model: '', name: '' },
    mode: 'onChange',
  })
  const { errors } = form.formState
  const token = useWatch({ control: form.control, name: 'token' })
  const model = useWatch({ control: form.control, name: 'model' })
  const selected = props.keys.find((key) => String(key.id) === token)
  const models = useQuery({
    queryKey: ['seedance-assets', props.userId, 'models', selected?.id],
    queryFn: () => getAssetModels(Number(token)),
    enabled: Boolean(selected),
    gcTime: 0,
    retry: false,
  })
  const modelOptions = (models.data ?? []).map((value) => ({
    value,
    label: value,
  }))
  const allowed = selected && models.data?.includes(model) && !models.isError
  return (
    <Dialog
      open
      onOpenChange={(open) => {
        if (!open) props.close()
      }}
      title={t('Upload asset')}
      showCloseButton={!props.pending}
      description={t(
        'Only the selected API key can access this asset through the API. You can still manage it here.'
      )}
      contentClassName='sm:max-w-lg'
      footer={
        <>
          <Button
            variant='outline'
            onClick={props.close}
            disabled={props.pending}
          >
            {t('Cancel')}
          </Button>
          <Button
            type='submit'
            form='asset-upload'
            disabled={!allowed || props.pending}
          >
            {props.pending && <Spinner />} {t('Upload')}
          </Button>
        </>
      }
    >
      <form
        id='asset-upload'
        noValidate
        onSubmit={form.handleSubmit((input) => {
          if (allowed && !props.pending) props.upload(input)
        })}
      >
        <FieldGroup>
          <Controller
            control={form.control}
            name='token'
            render={({ field }) => (
              <AssetKeyField
                keys={props.keys}
                value={field.value}
                disabled={props.pending}
                error={errors.token?.message}
                onChange={(value) => {
                  field.onChange(value ?? '')
                  form.setValue('model', '')
                }}
              />
            )}
          />
          <Controller
            control={form.control}
            name='model'
            render={({ field }) => (
              <Field data-invalid={!!errors.model}>
                <FieldLabel htmlFor='asset-model'>{t('Model')}</FieldLabel>
                <Combobox
                  id='asset-model'
                  aria-label={t('Model')}
                  options={modelOptions}
                  value={field.value}
                  onValueChange={field.onChange}
                  aria-invalid={!!errors.model}
                  placeholder={
                    models.isLoading ? t('Loading...') : t('Select a model')
                  }
                  disabled={
                    props.pending || !modelOptions.length || models.isError
                  }
                />
                {models.isError && (
                  <Button
                    type='button'
                    variant='outline'
                    onClick={() => void models.refetch()}
                  >
                    {t('Retry')}
                  </Button>
                )}
                {models.isSuccess && !modelOptions.length && (
                  <FieldDescription>
                    {t(
                      'This API key has no models that support asset uploads.'
                    )}
                  </FieldDescription>
                )}
                <FieldError errors={[errors.model]} />
              </Field>
            )}
          />
          <Controller
            control={form.control}
            name='file'
            render={({ field }) => (
              <Field data-invalid={!!errors.file}>
                <FieldLabel htmlFor='asset-file'>{t('File')}</FieldLabel>
                <Input
                  id='asset-file'
                  type='file'
                  accept={acceptedTypes}
                  onChange={(e) => field.onChange(e.target.files?.[0])}
                  ref={field.ref}
                  disabled={props.pending}
                  aria-invalid={!!errors.file}
                  aria-describedby='asset-file-spec'
                />
                <FieldDescription id='asset-file-spec'>
                  {t(
                    'Images under 30 MiB (JPEG, PNG, WebP, BMP, TIFF, GIF, HEIC, HEIF). Video up to 50 MiB (MP4, MOV). Audio up to 15 MiB (MP3, WAV).'
                  )}
                </FieldDescription>
                <FieldError errors={[errors.file]} />
              </Field>
            )}
          />
          <Field data-invalid={!!errors.name}>
            <FieldLabel htmlFor='asset-name'>
              {t('Asset name (optional)')}
            </FieldLabel>
            <Input
              id='asset-name'
              {...form.register('name')}
              disabled={props.pending}
              aria-invalid={!!errors.name}
            />
            <FieldError errors={[errors.name]} />
          </Field>
        </FieldGroup>
      </form>
    </Dialog>
  )
}
