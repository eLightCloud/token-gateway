import { useId } from 'react'
import { useWatch, type UseFormReturn } from 'react-hook-form'
import { useTranslation } from 'react-i18next'

import { PasswordInput } from '@/components/password-input'
import { FieldDescription } from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { NativeSelect, NativeSelectOption } from '@/components/ui/native-select'

import { SettingsFormGrid } from '../components/settings-form-layout'
import {
  canKeepCredentials,
  matchesReportEndpoint,
  reportEndpoint,
  type ReportStorage,
  type StorageDraft,
} from './use-report-storage'

export function ReportStorageFields(props: {
  form: UseFormReturn<StorageDraft>
  initial: ReportStorage
  required: boolean
}) {
  const { t } = useTranslation()
  const id = useId()
  const { register, control, setValue, clearErrors, formState } = props.form
  const [network, authMode, region, bucket, prefix, endpoint] = useWatch({
    control,
    name: ['network', 'auth_mode', 'region', 'bucket', 'prefix', 'endpoint'],
  })
  const showBucketURL =
    /^[a-z0-9][a-z0-9-]{1,61}[a-z0-9]$/.test(bucket.trim()) &&
    matchesReportEndpoint(region.trim(), network, bucket.trim(), endpoint)
  const configured = canKeepCredentials(props.initial, {
    region,
    bucket,
    prefix,
  })
  function clearKeys() {
    setValue('access_key_id', '')
    setValue('access_key_secret', '')
    clearErrors(['access_key_id', 'access_key_secret'])
  }
  return (
    <SettingsFormGrid>
      <div className='space-y-2'>
        <Label htmlFor={`${id}-network`}>{t('OSS network')}</Label>
        <NativeSelect
          id={`${id}-network`}
          {...register('network', {
            onChange: (event) => {
              setValue(
                'endpoint',
                reportEndpoint(region.trim(), event.target.value)
              )
              clearErrors('endpoint')
              setValue(
                'auth_mode',
                event.target.value === 'public' ? 'access_key' : 'ecs'
              )
              clearKeys()
            },
          })}
        >
          <NativeSelectOption value='internal'>
            {t('Internal network')}
          </NativeSelectOption>
          <NativeSelectOption value='public'>
            {t('Public network')}
          </NativeSelectOption>
        </NativeSelect>
      </div>
      <div className='space-y-2'>
        <Label htmlFor={`${id}-auth`}>{t('Authentication method')}</Label>
        <NativeSelect
          id={`${id}-auth`}
          disabled={network === 'internal'}
          {...register('auth_mode', { onChange: clearKeys })}
        >
          <NativeSelectOption value='ecs'>
            {t('ECS instance role')}
          </NativeSelectOption>
          <NativeSelectOption value='access_key'>
            {t('AccessKey pair')}
          </NativeSelectOption>
        </NativeSelect>
      </div>
      <div className='space-y-2'>
        <Label htmlFor={`${id}-region`}>{t('OSS region')}</Label>
        <Input
          id={`${id}-region`}
          required={props.required || network === 'public'}
          maxLength={64}
          {...register('region', {
            onChange: (event) => {
              setValue(
                'endpoint',
                reportEndpoint(event.target.value.trim(), network)
              )
              clearErrors('endpoint')
            },
          })}
        />
      </div>
      <div className='space-y-2'>
        <Label htmlFor={`${id}-endpoint`}>
          {network === 'internal'
            ? t('OSS internal endpoint')
            : t('OSS public endpoint')}
        </Label>
        <Input
          id={`${id}-endpoint`}
          required={props.required || network === 'public'}
          maxLength={256}
          spellCheck={false}
          aria-invalid={Boolean(formState.errors.endpoint)}
          aria-describedby={`${id}-endpoint-description`}
          {...register('endpoint')}
        />
        {formState.errors.endpoint ? (
          <p
            role='alert'
            id={`${id}-endpoint-description`}
            className='text-destructive text-sm'
          >
            {t(
              'Use the Alibaba Cloud OSS HTTPS endpoint for the selected region, network and bucket.'
            )}
          </p>
        ) : (
          <FieldDescription
            id={`${id}-endpoint-description`}
            className='text-xs break-all'
          >
            {t('The regional endpoint and bucket are saved separately.')}
            {showBucketURL && (
              <>
                {' '}
                {t('Bucket URL')}{' '}
                <bdi>
                  {reportEndpoint(region.trim(), network, bucket.trim())}
                </bdi>
              </>
            )}
          </FieldDescription>
        )}
      </div>
      {(
        [
          ['bucket', t('OSS bucket')],
          ['prefix', t('OSS object prefix')],
        ] as const
      ).map(([field, label]) => (
        <div key={field} className='space-y-2'>
          <Label htmlFor={`${id}-${field}`}>{label}</Label>
          <Input
            id={`${id}-${field}`}
            required={
              field === 'bucket' && (props.required || network === 'public')
            }
            maxLength={field === 'bucket' ? 63 : 256}
            {...register(field)}
          />
        </div>
      ))}
      {authMode === 'access_key' && (
        <>
          {props.initial.credentials_configured && (
            <p
              className='text-muted-foreground text-xs'
              data-settings-form-span='full'
            >
              {configured
                ? t(
                    'An OSS AccessKey pair is saved. Leave both fields blank to keep it.'
                  )
                : t(
                    'Enter both keys for the new OSS destination. The previous keys will not be reused.'
                  )}
            </p>
          )}
          {(
            [
              ['access_key_id', t('OSS access key ID')],
              ['access_key_secret', t('OSS access key secret')],
            ] as const
          ).map(([field, label]) => (
            <div key={field} className='space-y-2'>
              <Label htmlFor={`${id}-${field}`}>{label}</Label>
              <PasswordInput
                id={`${id}-${field}`}
                autoComplete='new-password'
                spellCheck={false}
                aria-invalid={Boolean(formState.errors[field])}
                aria-describedby={
                  formState.errors[field] ? `${id}-${field}-error` : undefined
                }
                {...register(field)}
              />
              {formState.errors[field] && (
                <p
                  role='alert'
                  id={`${id}-${field}-error`}
                  className='text-destructive text-sm'
                >
                  {formState.errors[field].type === 'custom'
                    ? t('Enter both the OSS access key ID and secret.')
                    : t(
                        'Use up to 128 printable ASCII characters without spaces.'
                      )}
                </p>
              )}
            </div>
          ))}
        </>
      )}
    </SettingsFormGrid>
  )
}
