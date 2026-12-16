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
import {
  Image01Icon,
  MusicNote01Icon,
  Video01Icon,
} from '@hugeicons/core-free-icons'
import { HugeiconsIcon } from '@hugeicons/react'
import type { ColumnDef } from '@tanstack/react-table'
import { useMemo } from 'react'
import { useTranslation } from 'react-i18next'

import { CopyButton } from '@/components/copy-button'
import { DataTableRowActionMenu } from '@/components/data-table'
import { StatusBadge } from '@/components/status-badge'
import { Button } from '@/components/ui/button'
import {
  DropdownMenuItem,
  DropdownMenuSeparator,
} from '@/components/ui/dropdown-menu'
import { formatTimestamp } from '@/lib/format'

import type { Asset, AssetChange } from '../api'
import { assetOwner } from '../lib/asset-owner'

export type AssetDialog =
  | { action: 'preview' | 'rename' | 'delete' | 'bind'; asset: Asset }
  | { action: 'upload' }

const icons = { Image: Image01Icon, Video: Video01Icon, Audio: MusicNote01Icon }
const variants = {
  Processing: 'warning',
  Active: 'success',
  Failed: 'danger',
} as const

export type AssetActions = {
  pending: boolean
  open: (dialog: AssetDialog) => void
  change: (command: AssetChange) => void
}

export function useAssetColumns(props: AssetActions) {
  const { t } = useTranslation()
  const { pending, open, change } = props
  return useMemo(() => {
    const statuses = {
      Processing: t('Processing'),
      Active: t('Ready'),
      Failed: t('Failed'),
    }
    const types = { Image: t('Image'), Video: t('Video'), Audio: t('Audio') }
    const columns: ColumnDef<Asset>[] = [
      {
        accessorKey: 'name',
        header: t('Asset name'),
        meta: { mobileTitle: true },
        cell: ({ row: { original: item } }) => (
          <div className='flex max-w-64 items-center gap-2'>
            <HugeiconsIcon
              icon={icons[item.asset_type]}
              aria-hidden
              size={18}
              className='text-muted-foreground shrink-0'
            />
            <span className='truncate font-medium' title={item.name}>
              {item.name || t('Untitled')}
            </span>
          </div>
        ),
      },
      {
        accessorKey: 'status',
        header: t('Status'),
        meta: { mobileBadge: true },
        cell: ({ row }) => (
          <StatusBadge
            label={statuses[row.original.status]}
            variant={variants[row.original.status]}
            copyable={false}
          />
        ),
      },
      {
        accessorKey: 'id',
        header: t('Asset ID'),
        cell: ({ row }) => (
          <div className='flex max-w-52 items-center gap-1'>
            <code className='truncate text-xs' title={row.original.id}>
              {row.original.id}
            </code>
            <CopyButton
              value={row.original.id}
              className='size-6'
              tooltip={t('Copy asset ID')}
            />
          </div>
        ),
      },
      {
        accessorKey: 'token_id',
        header: t('API key'),
        cell: ({ row }) => {
          const owner = assetOwner(row.original, t)
          return (
            <div className='max-w-52 truncate' title={owner}>
              {owner}
            </div>
          )
        },
      },
      {
        accessorKey: 'asset_type',
        header: t('Type'),
        cell: ({ row }) => types[row.original.asset_type],
      },
      {
        accessorKey: 'created_at',
        header: t('Created at'),
        cell: ({ row }) => formatTimestamp(row.original.created_at),
      },
      {
        id: 'actions',
        size: 255,
        header: t('Actions'),
        cell: ({ row: { original: item } }) => (
          <div className='flex flex-wrap items-center gap-1'>
            <Button
              variant='outline'
              size='sm'
              onClick={() => open({ action: 'preview', asset: item })}
            >
              {item.status === 'Active' ? t('Preview') : t('Details')}
            </Button>
            <CopyButton
              size='sm'
              value={`asset://${item.id}`}
              tooltip={t('Copy asset URI')}
            >
              {t('Copy URI')}
            </CopyButton>
            <DataTableRowActionMenu
              ariaLabel={t('Actions for {{name}}', {
                name: item.name || item.id,
              })}
            >
              <DropdownMenuItem
                disabled={pending}
                onClick={() => change({ action: 'refresh', id: item.id })}
              >
                {t('Refresh status')}
              </DropdownMenuItem>
              <DropdownMenuItem
                disabled={pending}
                onClick={() => open({ action: 'rename', asset: item })}
              >
                {t('Rename')}
              </DropdownMenuItem>
              {item.token_id === null && (
                <DropdownMenuItem
                  disabled={pending}
                  onClick={() => open({ action: 'bind', asset: item })}
                >
                  {t('Assign API key')}
                </DropdownMenuItem>
              )}
              <DropdownMenuSeparator />
              <DropdownMenuItem
                variant='destructive'
                disabled={pending}
                onClick={() => open({ action: 'delete', asset: item })}
              >
                {t('Delete')}
              </DropdownMenuItem>
            </DataTableRowActionMenu>
          </div>
        ),
      },
    ]

    return { columns, statuses, types }
  }, [t, pending, open, change])
}
