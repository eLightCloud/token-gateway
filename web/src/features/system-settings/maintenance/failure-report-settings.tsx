import { useId, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { ConfirmDialog } from '@/components/confirm-dialog'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { NativeSelect, NativeSelectOption } from '@/components/ui/native-select'
import { formatTimestamp } from '@/lib/format'

import {
  SettingsForm,
  SettingsFormGrid,
} from '../components/settings-form-layout'
import { SettingsSection } from '../components/settings-section'
import { useUpdateOption } from '../hooks/use-update-option'

const failureReportOption = 'failure_report_setting.archive'

type ArchiveSettings = {
  mode: 'off' | 'errors' | 'all'
  oss: { region: string; endpoint: string; bucket: string; prefix: string }
  directory: string
  max_mib: number
  nodes: string
  retired: string[]
  ossChangeAfter: number
}

export function FailureReportSettings(props: { value: unknown }) {
  const { retired, ossChangeAfter, ...initial } = parseArchiveSettings(
    props.value
  )
  return (
    <ArchiveForm
      key={JSON.stringify(initial)}
      initial={initial}
      retired={retired}
      ossChangeAfter={ossChangeAfter}
    />
  )
}

function parseArchiveSettings(value: unknown): ArchiveSettings {
  const defaults: ArchiveSettings = {
    mode: 'off',
    oss: { region: '', endpoint: '', bucket: '', prefix: '' },
    directory: '',
    max_mib: 1024,
    nodes: '',
    retired: [],
    ossChangeAfter: 0,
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
      ossChangeAfter:
        typeof parsed.oss_change_after === 'number'
          ? parsed.oss_change_after
          : 0,
      oss: {
        region: typeof parsed.oss?.region === 'string' ? parsed.oss.region : '',
        endpoint:
          typeof parsed.oss?.endpoint === 'string' ? parsed.oss.endpoint : '',
        bucket: typeof parsed.oss?.bucket === 'string' ? parsed.oss.bucket : '',
        prefix: typeof parsed.oss?.prefix === 'string' ? parsed.oss.prefix : '',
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
  initial: Omit<ArchiveSettings, 'retired' | 'ossChangeAfter'>
  retired: string[]
  ossChangeAfter: number
}) {
  const { t } = useTranslation()
  const [values, setValues] = useState(props.initial)
  const [retiredDirectory, setRetiredDirectory] = useState('')
  const update = useUpdateOption()
  const id = useId()
  let storageNotice = ''
  if (props.initial.mode !== 'off') {
    storageNotice = t('Turn off report capture before changing storage')
  } else if (props.initial.oss.bucket && !props.ossChangeAfter) {
    storageNotice = t(
      'Save the current OSS settings with capture off to start the 48-hour retention period'
    )
  } else if (props.ossChangeAfter * 1000 > Date.now()) {
    storageNotice = t('You can change the OSS destination after {{time}}.', {
      time: formatTimestamp(props.ossChangeAfter),
    })
  }
  return (
    <SettingsSection title={t('Failure report')}>
      <p className='text-muted-foreground text-sm'>
        {t('Request reports are available for 48 hours')}
      </p>
      <SettingsForm
        onSubmit={(event) => {
          event.preventDefault()
          update.mutate({
            key: failureReportOption,
            value: JSON.stringify({
              ...values,
              oss: Object.fromEntries(
                Object.entries(values.oss).map(([key, value]) => [
                  key,
                  value.trim(),
                ])
              ),
            }),
          })
        }}
      >
        <div className='space-y-2'>
          <Label htmlFor={`${id}-mode`}>{t('Report capture mode')}</Label>
          <NativeSelect
            id={`${id}-mode`}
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
              {t(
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
        <fieldset className='space-y-3' disabled={props.initial.mode !== 'off'}>
          <legend className='text-sm font-medium'>{t('OSS storage')}</legend>
          {storageNotice && (
            <p className='text-muted-foreground text-xs'>{storageNotice}</p>
          )}
          <SettingsFormGrid>
            {(
              [
                ['region', t('OSS region')],
                ['endpoint', t('OSS internal endpoint')],
                ['bucket', t('OSS bucket')],
                ['prefix', t('OSS object prefix')],
              ] as const
            ).map(([field, label]) => (
              <div key={field} className='space-y-2'>
                <Label htmlFor={`${id}-${field}`}>{label}</Label>
                <Input
                  id={`${id}-${field}`}
                  value={values.oss[field]}
                  required={values.mode !== 'off' && field !== 'prefix'}
                  onChange={(event) =>
                    setValues({
                      ...values,
                      oss: { ...values.oss, [field]: event.target.value },
                    })
                  }
                />
              </div>
            ))}
          </SettingsFormGrid>
        </fieldset>
        <div>
          <Button type='submit' disabled={update.isPending}>
            {t('Save changes')}
          </Button>
        </div>
      </SettingsForm>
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
