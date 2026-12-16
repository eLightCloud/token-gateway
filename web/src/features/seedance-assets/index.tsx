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
import { RefreshIcon, Upload01Icon } from '@hugeicons/core-free-icons'
import { HugeiconsIcon } from '@hugeicons/react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { ErrorState } from '@/components/error-state'
import { SectionPageLayout } from '@/components/layout'
import { Button } from '@/components/ui/button'
import { useAuthStore } from '@/stores/auth-store'

import { changeAsset, getAssetKeys, type AssetChange } from './api'
import type { AssetDialog } from './components/asset-columns'
import { AssetDialogs } from './components/asset-dialogs'
import { AssetList } from './components/asset-list'

export function SeedanceAssets() {
  const userId = useAuthStore((s) => s.auth.user?.id)
  return userId ? <AssetLibrary key={userId} userId={userId} /> : null
}

function AssetLibrary(props: { userId: number }) {
  const { t } = useTranslation()
  const client = useQueryClient()
  const [dialog, setDialog] = useState<AssetDialog | null>(null)
  const keys = useQuery({
    queryKey: ['seedance-assets', props.userId, 'keys'],
    queryFn: getAssetKeys,
    retry: false,
    gcTime: 0,
  })
  const reload = () =>
    client.invalidateQueries({ queryKey: ['seedance-assets', props.userId] })
  const mutation = useMutation({
    mutationFn: (change: AssetChange) => changeAsset(change, props.userId),
    retry: false,
    gcTime: 0,
    onSuccess: (_, change) => {
      const messages = {
        upload: t('Asset uploaded'),
        delete: t('Asset deleted'),
        refresh: t('Asset status refreshed'),
        rename: t('Asset renamed'),
        bind: t('API key assigned'),
      }
      toast.success(messages[change.action])
      if (change.action !== 'refresh') setDialog(null)
      void reload()
    },
  })
  const allKeys = keys.data ?? []
  return (
    <>
      <SectionPageLayout fixedContent>
        <SectionPageLayout.Title>{t('My assets')}</SectionPageLayout.Title>
        <SectionPageLayout.Actions>
          <Button
            variant='outline'
            size='icon'
            aria-label={t('Refresh list')}
            onClick={() => void reload()}
            disabled={keys.isFetching || mutation.isPending}
          >
            <HugeiconsIcon icon={RefreshIcon} aria-hidden />
          </Button>
          <Button
            onClick={() => setDialog({ action: 'upload' })}
            disabled={!keys.isSuccess || mutation.isPending}
          >
            <HugeiconsIcon
              icon={Upload01Icon}
              aria-hidden
              data-icon='inline-start'
            />
            {t('Upload asset')}
          </Button>
        </SectionPageLayout.Actions>
        <SectionPageLayout.Content>
          {keys.isError ? (
            <ErrorState
              title={t('Failed to load API keys')}
              onRetry={() => void keys.refetch()}
            />
          ) : (
            <AssetList
              userId={props.userId}
              keys={allKeys}
              open={setDialog}
              pending={mutation.isPending}
              change={mutation.mutate}
            />
          )}
        </SectionPageLayout.Content>
      </SectionPageLayout>
      {dialog && (
        <AssetDialogs
          userId={props.userId}
          dialog={dialog}
          keys={allKeys.filter((key) => key.enabled)}
          pending={mutation.isPending}
          close={() => {
            if (!mutation.isPending) setDialog(null)
          }}
          change={(change) => {
            if (!mutation.isPending) mutation.mutate(change)
          }}
        />
      )}
    </>
  )
}
