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
import { useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { CopyButton } from '@/components/copy-button'
import { Dialog } from '@/components/dialog'
import { ErrorState } from '@/components/error-state'
import { LoadingState } from '@/components/loading-state'
import { formatTimestamp } from '@/lib/format'

import { getAsset, getPreview, type Asset } from '../api'
import { assetOwner } from '../lib/asset-owner'

function PreviewMedia(props: { asset: Asset; userId: number }) {
  const { t } = useTranslation()
  const asset = props.asset
  const preview = useQuery({
    queryKey: ['seedance-assets', props.userId, 'preview', asset.id],
    queryFn: ({ signal }) => getPreview(asset, signal),
    retry: false,
    gcTime: 0,
    meta: { errorToast: false },
  })
  const [url, setUrl] = useState('')
  const [failed, setFailed] = useState(false)
  useEffect(() => {
    if (!preview.data) return
    const src = URL.createObjectURL(preview.data)
    setUrl(src)
    return () => URL.revokeObjectURL(src)
  }, [preview.data])
  if (preview.isError || failed) {
    return (
      <ErrorState
        className='min-h-36'
        title={t('Preview unavailable')}
        onRetry={() => {
          setFailed(false)
          setUrl('')
          void preview.refetch()
        }}
      />
    )
  }
  if (!url) return <LoadingState />
  const name = asset.name || asset.id
  const onError = () => setFailed(true)
  switch (asset.asset_type) {
    case 'Image':
      return (
        <img
          src={url}
          alt={name}
          onError={onError}
          className='mx-auto max-h-[55vh] max-w-full rounded-lg object-contain'
        />
      )
    case 'Video':
      return (
        <video
          src={url}
          aria-label={name}
          controls
          playsInline
          onError={onError}
          className='mx-auto max-h-[55vh] max-w-full rounded-lg'
        />
      )
    case 'Audio':
      return (
        <audio
          src={url}
          aria-label={name}
          controls
          onError={onError}
          className='w-full'
        />
      )
  }
}

export function AssetPreview(props: {
  id: string
  userId: number
  close: () => void
}) {
  const { t } = useTranslation()
  const detail = useQuery({
    queryKey: ['seedance-assets', props.userId, 'detail', props.id],
    queryFn: () => getAsset(props.id),
    retry: false,
    gcTime: 0,
  })
  const asset = detail.data
  return (
    <Dialog
      open
      onOpenChange={(open) => {
        if (!open) props.close()
      }}
      title={asset?.name || t('Asset details')}
      titleClassName='truncate pe-5'
      bodyClassName='flex flex-col gap-4'
    >
      {detail.isLoading && <LoadingState />}
      {detail.isError && (
        <ErrorState
          title={t('Could not load asset details')}
          onRetry={() => void detail.refetch()}
        />
      )}
      {asset && (
        <>
          {asset.status === 'Active' ? (
            <PreviewMedia asset={asset} userId={props.userId} />
          ) : (
            <p className='text-muted-foreground'>
              {t('Only active assets can be previewed.')}
            </p>
          )}
          <dl className='[&_dt]:text-muted-foreground grid grid-cols-[auto_minmax(0,1fr)] items-center gap-x-4 gap-y-2 text-sm'>
            <dt>{t('Asset ID')}</dt>
            <dd className='flex items-center gap-1'>
              <code className='text-xs wrap-anywhere'>{asset.id}</code>
              <CopyButton value={asset.id} tooltip={t('Copy asset ID')} />
            </dd>
            <dt>{t('API key')}</dt>
            <dd className='wrap-anywhere'>{assetOwner(asset, t)}</dd>
            <dt>{t('Status')}</dt>
            <dd>{asset.status === 'Active' ? t('Ready') : t(asset.status)}</dd>
            <dt>{t('Created at')}</dt>
            <dd>{formatTimestamp(asset.created_at)}</dd>
            <dt>{t('Updated at')}</dt>
            <dd>{formatTimestamp(asset.updated_at)}</dd>
          </dl>
        </>
      )}
    </Dialog>
  )
}
