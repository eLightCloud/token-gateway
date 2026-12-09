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

import { useQuery } from '@tanstack/react-query'
import { useState } from 'react'
import type { ControllerRenderProps, FieldValues, Path } from 'react-hook-form'
import { useTranslation } from 'react-i18next'

import { Alert, AlertDescription } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import {
  FormControl,
  FormDescription,
  FormItem,
  FormLabel,
  FormMessage,
} from '@/components/ui/form'
import { Input } from '@/components/ui/input'
import { Progress } from '@/components/ui/progress'
import { toIntlLocale } from '@/i18n/languages'
import { api } from '@/lib/api'
import { formatNumber } from '@/lib/format'
import {
  getServerErrorMessage,
  requireServerSuccess,
} from '@/lib/server-error-message'

export type DiskSpace = {
  total: number
  free: number
  used: number
  used_percent: number
}

export type DeploymentDisk = {
  path: string
  mount_point?: string
  fs_type?: string
  space?: DiskSpace
  failure?: { key: string }
}

const binaryUnits = ['B', 'KiB', 'MiB', 'GiB', 'TiB']

function diskBytes(bytes: number, locale?: string) {
  let unit = 0
  while (bytes >= 1024 && unit < binaryUnits.length - 1) {
    bytes /= 1024
    unit += 1
  }
  return `${formatNumber(bytes, locale)} ${binaryUnits[unit]}`
}

function DeploymentDiskDetails(props: { disk?: DeploymentDisk }) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const disk = props.disk

  if (!disk?.path) {
    return <p>{t('No deployment disk configured')}</p>
  }

  return (
    <div className='space-y-1'>
      <p className='font-mono break-all'>{disk.path}</p>
      {disk.mount_point && (
        <p className='break-all'>
          {t('Mount point')} {disk.mount_point}
          {disk.fs_type && ` (${disk.fs_type})`}
        </p>
      )}
      {disk.space ? (
        <p>
          {t('Total {{total}} · Available {{free}} · {{used}}% used', {
            total: diskBytes(disk.space.total, locale),
            free: diskBytes(disk.space.free, locale),
            used: formatNumber(disk.space.used_percent, locale),
          })}
        </p>
      ) : (
        <p className='text-destructive'>
          {t(disk.failure?.key || 'Deployment disk space could not be read')}
        </p>
      )}
    </div>
  )
}

export function DeploymentDiskField<
  T extends FieldValues,
  N extends Path<T>,
>(props: {
  field: ControllerRenderProps<T, N>
  saved?: DeploymentDisk
  diskProtectionRequested: boolean
}) {
  const { t } = useTranslation()
  const [checkedPath, setCheckedPath] = useState('')
  const path = String(props.field.value ?? '').trim()
  const preview = useQuery({
    queryKey: ['performance', 'deployment-disk', checkedPath],
    enabled: !!checkedPath && path === checkedPath,
    retry: false,
    meta: { errorToast: false },
    queryFn: async ({ signal }) => {
      const { data } = await api.get<{
        success: boolean
        data: DeploymentDisk
      }>('/api/performance/deployment_disk', {
        params: { path: checkedPath },
        signal,
      })
      return requireServerSuccess(data).data
    },
  })
  const previewVisible = !!checkedPath && path === checkedPath

  return (
    <FormItem>
      <FormLabel>{t('Deployment disk path')}</FormLabel>
      <div className='flex flex-wrap items-center gap-2 sm:flex-nowrap'>
        <FormControl>
          <Input
            {...props.field}
            value={String(props.field.value ?? '')}
            autoComplete='off'
          />
        </FormControl>
        <Button
          type='button'
          variant='outline'
          disabled={!path || (previewVisible && preview.isFetching)}
          onClick={() => {
            if (path === checkedPath) {
              void preview.refetch()
            } else {
              setCheckedPath(path)
            }
          }}
        >
          {t('Check disk space')}
        </Button>
      </div>
      <FormDescription>
        {t('Enter a path visible to the gateway, such as /data in Docker.')}
      </FormDescription>
      <FormMessage />
      <div className='grid gap-3 text-sm sm:grid-cols-2'>
        <section
          aria-label={t('Active deployment disk')}
          className='rounded-lg border p-3'
        >
          <p className='mb-1 font-medium'>{t('Active deployment disk')}</p>
          {props.diskProtectionRequested && !props.saved?.path ? (
            <Alert variant='destructive' role='alert'>
              <AlertDescription>
                {t(
                  'Set a deployment disk path to enable disk overload protection.'
                )}
              </AlertDescription>
            </Alert>
          ) : (
            <DeploymentDiskDetails disk={props.saved} />
          )}
        </section>
        {previewVisible && (
          <section
            aria-label={t('Disk path preview')}
            aria-live='polite'
            className='rounded-lg border p-3'
          >
            <p className='mb-1 font-medium'>{t('Disk path preview')}</p>
            {preview.isFetching && <p>{t('Checking disk space…')}</p>}
            {!preview.isFetching && preview.isError && (
              <p className='text-destructive'>
                {getServerErrorMessage(
                  preview.error,
                  t('Deployment disk space could not be read')
                )}
              </p>
            )}
            {!preview.isFetching && !preview.isError && preview.data && (
              <DeploymentDiskDetails disk={preview.data} />
            )}
          </section>
        )}
      </div>
    </FormItem>
  )
}

export function CacheFilesystemSpace(props: {
  path?: string
  space?: DiskSpace
  enabled: boolean
  maxMiB: number
  cachedBytes: number
}) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const space = props.space
  if (!space || space.total === 0) {
    return (
      <Alert>
        <AlertDescription>
          {t('Cache filesystem space could not be read')}
        </AlertDescription>
      </Alert>
    )
  }

  const budget = props.maxMiB * 1024 * 1024
  const remainingBudget = Math.max(0, budget - props.cachedBytes)
  let warning = ''
  if (props.enabled) {
    if (space.free === 0) {
      warning = t('The cache filesystem has no available space.')
    } else if (budget >= space.total) {
      warning = t(
        'The cache limit leaves no free space for other files on this filesystem.'
      )
    } else if (space.free < remainingBudget) {
      warning = t('Available space is smaller than the remaining cache budget.')
    }
  }

  return (
    <div className='space-y-2 rounded-lg border p-4'>
      <p className='text-sm font-medium'>{t('Cache Directory Disk Space')}</p>
      {props.path && (
        <p className='text-muted-foreground font-mono text-xs break-all'>
          {props.path}
        </p>
      )}
      <Progress
        value={Math.round(space.used_percent)}
        aria-label={t('Cache Directory Disk Space')}
      />
      <div className='text-muted-foreground flex flex-wrap justify-between gap-2 text-xs'>
        <span>
          {t('Used')}: {diskBytes(space.used, locale)}
        </span>
        <span>
          {t('Available')}: {diskBytes(space.free, locale)}
        </span>
        <span>
          {t('Total')}: {diskBytes(space.total, locale)}
        </span>
      </div>
      {warning && (
        <Alert variant='destructive'>
          <AlertDescription>{warning}</AlertDescription>
        </Alert>
      )}
    </div>
  )
}
