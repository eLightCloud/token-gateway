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
import { useState } from 'react'
import { useForm } from 'react-hook-form'
import { useTranslation } from 'react-i18next'
import { z } from 'zod'

import { ConfirmDialog } from '@/components/confirm-dialog'
import { Dialog } from '@/components/dialog'
import { Button } from '@/components/ui/button'
import { Field, FieldError, FieldLabel } from '@/components/ui/field'
import { Input } from '@/components/ui/input'

import type { Asset, AssetChange, AssetKey } from '../api'
import { assetName } from '../lib/asset-input'
import type { AssetDialog } from './asset-columns'
import { AssetKeyField } from './asset-key-field'
import { AssetPreview } from './asset-preview'
import { UploadDialog } from './upload-dialog'

type DialogActions = {
  pending: boolean
  close: () => void
  change: (change: AssetChange) => void
}

function RenameDialog(props: DialogActions & { asset: Asset }) {
  const { t } = useTranslation()
  const form = useForm({
    defaultValues: { name: props.asset.name },
    resolver: zodResolver(
      z.object({
        name: assetName(t).refine((name) => !!name, t('Enter an asset name')),
      })
    ),
  })
  const error = form.formState.errors.name
  return (
    <Dialog
      open
      title={t('Rename asset')}
      onOpenChange={(open) => {
        if (!open) props.close()
      }}
      showCloseButton={!props.pending}
      contentClassName='sm:max-w-md'
      footer={
        <>
          <Button
            variant='outline'
            onClick={props.close}
            disabled={props.pending}
          >
            {t('Cancel')}
          </Button>
          <Button type='submit' form='asset-rename' disabled={props.pending}>
            {t('Save')}
          </Button>
        </>
      }
    >
      <form
        id='asset-rename'
        onSubmit={form.handleSubmit(({ name }) =>
          props.change({ action: 'rename', id: props.asset.id, name })
        )}
      >
        <Field data-invalid={!!error}>
          <FieldLabel htmlFor='asset-rename-input'>
            {t('Asset name')}
          </FieldLabel>
          <Input
            id='asset-rename-input'
            {...form.register('name')}
            aria-invalid={!!error}
            disabled={props.pending}
          />
          <FieldError errors={[error]} />
        </Field>
      </form>
    </Dialog>
  )
}

function AssignKeyDialog(
  props: DialogActions & { asset: Asset; keys: AssetKey[] }
) {
  const { t } = useTranslation()
  const [keyId, setKeyId] = useState<string | null>(null)
  const [confirming, setConfirming] = useState(false)
  const selected = props.keys.find((key) => String(key.id) === keyId)
  if (confirming && selected) {
    return (
      <ConfirmDialog
        open
        title={t('Confirm API key assignment')}
        desc={
          <span className='block max-h-52 overflow-y-auto wrap-anywhere'>
            {t('Assign {{asset}} to {{key}}? This cannot be changed later.', {
              asset: props.asset.name || props.asset.id,
              key: `${selected.name} #${selected.id}`,
            })}
            <code className='mt-2 block text-xs'>{props.asset.id}</code>
          </span>
        }
        onOpenChange={(open) => {
          if (!open && !props.pending) setConfirming(false)
        }}
        handleConfirm={() =>
          props.change({
            action: 'bind',
            id: props.asset.id,
            token: selected.id,
          })
        }
        isLoading={props.pending}
        confirmText={t('Confirm assignment')}
      />
    )
  }
  return (
    <Dialog
      open
      title={t('Assign API key')}
      onOpenChange={(open) => {
        if (!open) props.close()
      }}
      description={t(
        'After assignment, only this API key can access the asset through the API.'
      )}
      contentClassName='sm:max-w-md'
      footer={
        <>
          <Button variant='outline' onClick={props.close}>
            {t('Cancel')}
          </Button>
          <Button onClick={() => setConfirming(true)} disabled={!selected}>
            {t('Continue')}
          </Button>
        </>
      }
    >
      <AssetKeyField keys={props.keys} value={keyId} onChange={setKeyId} />
    </Dialog>
  )
}

export function AssetDialogs(
  props: DialogActions & {
    userId: number
    dialog: AssetDialog
    keys: AssetKey[]
  }
) {
  const { t } = useTranslation()
  const dialog = props.dialog
  const actions = {
    close: props.close,
    pending: props.pending,
    change: props.change,
  }
  switch (dialog.action) {
    case 'upload':
      return (
        <UploadDialog
          userId={props.userId}
          keys={props.keys}
          close={props.close}
          pending={props.pending}
          upload={(input) => props.change({ action: 'upload', input })}
        />
      )
    case 'preview':
      return (
        <AssetPreview
          userId={props.userId}
          id={dialog.asset.id}
          close={props.close}
        />
      )
    case 'rename':
      return <RenameDialog {...actions} asset={dialog.asset} />
    case 'bind':
      return (
        <AssignKeyDialog {...actions} keys={props.keys} asset={dialog.asset} />
      )
    case 'delete':
      return (
        <ConfirmDialog
          open
          destructive
          title={t('Delete asset?')}
          desc={
            <span className='block max-h-52 overflow-y-auto wrap-anywhere'>
              {t('Permanently delete {{asset}}? This cannot be undone.', {
                asset: dialog.asset.name || dialog.asset.id,
              })}
              <code className='mt-2 block text-xs'>{dialog.asset.id}</code>
            </span>
          }
          confirmText={t('Delete')}
          isLoading={props.pending}
          onOpenChange={(open) => {
            if (!open) props.close()
          }}
          handleConfirm={() =>
            props.change({ action: 'delete', id: dialog.asset.id })
          }
        />
      )
  }
}
