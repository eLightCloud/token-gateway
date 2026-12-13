import { useId, useRef, useState, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'

import { ConfirmDialog } from '@/components/confirm-dialog'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { NativeSelect, NativeSelectOption } from '@/components/ui/native-select'
import { SecureVerificationDialog } from '@/features/auth/secure-verification'

import {
  SettingsForm,
  SettingsFormGrid,
} from '../components/settings-form-layout'
import { SettingsSection } from '../components/settings-section'
import { useUpdateOption } from '../hooks/use-update-option'
import { ReportStorageFields } from './failure-report-oss'
import { useReportStorage, type ReportStorage } from './use-report-storage'

const failureReportOption = 'failure_report_setting.archive'

type ArchiveSettings = {
  mode: 'off' | 'errors' | 'all'
  oss: ReportStorage
  directory: string
  max_mib: number
  nodes: string
  retired: string[]
}

type RenderLogActions = (
  pending: boolean,
  saveReport?: () => Promise<boolean>
) => ReactNode

export function FailureReportSettings(props: {
  value: unknown
  savingLogs?: boolean
  renderActions?: RenderLogActions
}) {
  const { retired, ...initial } = parseArchiveSettings(props.value)
  return (
    <ArchiveForm
      key={JSON.stringify(initial)}
      initial={initial}
      retired={retired}
      savingLogs={props.savingLogs}
      renderActions={props.renderActions}
    />
  )
}

function parseArchiveSettings(value: unknown): ArchiveSettings {
  const defaults: ArchiveSettings = {
    mode: 'off',
    oss: {
      region: '',
      endpoint: '',
      bucket: '',
      prefix: '',
      auth_mode: 'ecs',
      credentials_configured: false,
    },
    directory: '',
    max_mib: 1024,
    nodes: '',
    retired: [],
  }
  try {
    const parsed = typeof value === 'string' ? JSON.parse(value) : value
    if (typeof parsed !== 'object' || !parsed) return defaults
    let mode: ArchiveSettings['mode'] =
      parsed.enabled === true ? 'errors' : 'off'
    if (
      parsed.mode === 'off' ||
      parsed.mode === 'errors' ||
      parsed.mode === 'all'
    ) {
      mode = parsed.mode
    }
    return {
      mode,
      oss: {
        region: typeof parsed.oss?.region === 'string' ? parsed.oss.region : '',
        endpoint:
          typeof parsed.oss?.endpoint === 'string' ? parsed.oss.endpoint : '',
        bucket: typeof parsed.oss?.bucket === 'string' ? parsed.oss.bucket : '',
        prefix: typeof parsed.oss?.prefix === 'string' ? parsed.oss.prefix : '',
        auth_mode:
          parsed.oss?.auth_mode === 'access_key' ? 'access_key' : 'ecs',
        credentials_configured: parsed.oss?.credentials_configured === true,
      },
      directory: typeof parsed.directory === 'string' ? parsed.directory : '',
      max_mib: typeof parsed.max_mib === 'number' ? parsed.max_mib : 1024,
      nodes: typeof parsed.nodes === 'string' ? parsed.nodes : '',
      retired: Array.isArray(parsed.retired)
        ? parsed.retired.filter((path: unknown) => typeof path === 'string')
        : [],
    }
  } catch {
    return defaults
  }
}

function ArchiveForm(props: {
  initial: Omit<ArchiveSettings, 'retired'>
  retired: string[]
  savingLogs?: boolean
  renderActions?: RenderLogActions
}) {
  const { t } = useTranslation()
  const [values, setValues] = useState(props.initial)
  const [retiredDirectory, setRetiredDirectory] = useState('')
  const update = useUpdateOption()
  const storage = useReportStorage(props.initial.oss)
  const pending = update.isPending || storage.form.formState.isSubmitting
  const formRef = useRef<HTMLFormElement>(null)
  const dirty =
    storage.form.formState.isDirty ||
    values.mode !== props.initial.mode ||
    values.directory !== props.initial.directory ||
    values.nodes !== props.initial.nodes ||
    values.max_mib !== props.initial.max_mib
  const id = useId()
  async function saveReport() {
    // A page action lives outside the form, so run native constraints as well.
    if (pending || props.savingLogs || !formRef.current?.reportValidity()) {
      return false
    }
    let saved = false
    await storage.form.handleSubmit(async (oss) => {
      saved = await storage.save(values, oss)
    })()
    return saved
  }
  return (
    <SettingsSection title={t('Failure report')}>
      {props.renderActions?.(pending, dirty ? saveReport : undefined)}
      <p className='text-muted-foreground text-sm'>
        {t('Request reports are available for 48 hours')}
      </p>
      <SettingsForm
        ref={formRef}
        autoComplete='off'
        onSubmit={(event) => {
          event.preventDefault()
          void saveReport()
        }}
      >
        <div className='space-y-2'>
          <Label htmlFor={`${id}-mode`}>{t('Report capture mode')}</Label>
          <NativeSelect
            id={`${id}-mode`}
            disabled={pending}
            value={values.mode}
            onChange={(event) =>
              setValues({
                ...values,
                mode: event.target.value as ArchiveSettings['mode'],
              })
            }
          >
            <NativeSelectOption value='off'>{t('Off')}</NativeSelectOption>
            <NativeSelectOption value='errors'>
              {t('Errors only')}
            </NativeSelectOption>
            <NativeSelectOption value='all'>
              {t('Capture all requests')}
            </NativeSelectOption>
          </NativeSelect>
          {values.mode === 'all' && (
            <p className='text-muted-foreground text-xs'>
              {t(
                'All requests mode allows up to 20 upload attempts per second and may drop reports under load.'
              )}
            </p>
          )}
        </div>
        <SettingsFormGrid>
          <div className='space-y-2'>
            <Label htmlFor={`${id}-path`}>{t('Archive directory')}</Label>
            <Input
              id={`${id}-path`}
              disabled={pending}
              aria-describedby={`${id}-path-description`}
              value={values.directory}
              required={values.mode !== 'off'}
              placeholder='/data'
              onChange={(event) =>
                setValues({ ...values, directory: event.target.value })
              }
            />
            <p
              id={`${id}-path-description`}
              className='text-muted-foreground text-xs'
            >
              {props.initial.mode !== 'off'
                ? t(
                    'Turn off report capture before changing the archive directory'
                  )
                : t(
                    'Use an existing directory without symbolic links on each capture node'
                  )}
            </p>
          </div>
          <div className='space-y-2'>
            <Label htmlFor={`${id}-size`}>
              {t('Archive limit per node (MiB)')}
            </Label>
            <Input
              id={`${id}-size`}
              disabled={pending}
              type='number'
              required
              min={1}
              max={1048576}
              value={values.max_mib}
              onChange={(event) =>
                setValues({ ...values, max_mib: Number(event.target.value) })
              }
            />
          </div>
          <div className='space-y-2'>
            <Label htmlFor={`${id}-nodes`}>{t('Capture node names')}</Label>
            <Input
              id={`${id}-nodes`}
              disabled={pending}
              value={values.nodes}
              maxLength={1024}
              onChange={(event) =>
                setValues({ ...values, nodes: event.target.value })
              }
            />
            <p className='text-muted-foreground text-xs'>
              {t('Separate node names with commas')}
            </p>
            <p className='text-muted-foreground text-xs'>
              {t('Use a unique, stable name for each node on a shared archive')}
            </p>
          </div>
        </SettingsFormGrid>
        <fieldset className='space-y-3' disabled={pending}>
          <legend className='text-sm font-medium'>{t('OSS storage')}</legend>
          {props.initial.oss.bucket && (
            <p className='text-muted-foreground text-xs'>
              {t(
                'After switching storage, keep the original OSS location accessible for 48 hours to view previous reports.'
              )}
            </p>
          )}
          <ReportStorageFields
            form={storage.form}
            initial={props.initial.oss}
            required={values.mode !== 'off'}
          />
        </fieldset>
        <div>
          <Button type='submit' disabled={pending || props.savingLogs}>
            {t('Save changes')}
          </Button>
        </div>
      </SettingsForm>
      <SecureVerificationDialog {...storage.dialogProps} />
      {props.retired.length > 0 && (
        <div className='space-y-2'>
          <h3 className='text-sm font-medium'>
            {t('Retired archive directories')}
          </h3>
          <ul className='space-y-1 text-sm'>
            {props.retired.map((path) => (
              <li
                key={path}
                className='flex items-center justify-between gap-2'
              >
                <span className='break-all'>{path}</span>
                <Button
                  size='sm'
                  variant='outline'
                  onClick={() => setRetiredDirectory(path)}
                >
                  {t('Remove')}
                </Button>
              </li>
            ))}
          </ul>
        </div>
      )}
      <ConfirmDialog
        open={Boolean(retiredDirectory)}
        onOpenChange={(open) => {
          if (!open) setRetiredDirectory('')
        }}
        title={t('Remove retired archive directory')}
        desc={t(
          'Confirm there are no archive files left in {{path}} on any node. Removing it stops cleanup of that directory.',
          { path: retiredDirectory }
        )}
        confirmText={t('Remove')}
        isLoading={update.isPending}
        handleConfirm={() =>
          update.mutate(
            {
              key: failureReportOption,
              value: JSON.stringify({ forget_retired: retiredDirectory }),
            },
            { onSuccess: () => setRetiredDirectory('') }
          )
        }
      />
    </SettingsSection>
  )
}
