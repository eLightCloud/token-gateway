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
import { t } from 'i18next'

import { api } from '@/lib/api'
import { requireServerSuccess } from '@/lib/server-error-message'
import { useAuthStore } from '@/stores/auth-store'

import { mediaType, type AssetType, type UploadInput } from './lib/asset-input'

export type Asset = {
  id: string
  name: string
  asset_type: AssetType
  status: 'Active' | 'Processing' | 'Failed'
  created_at: number
  updated_at: number
  token_id: number | null
  token_name: string
  token_deleted: boolean
  token_enabled: boolean
}
export type AssetKey = { id: number; name: string; enabled: boolean }
export type AssetFilters = {
  p: number
  page_size: number
  keyword?: string
  token_id?: string
  asset_type?: string
  status?: string
  start_timestamp?: number
  end_timestamp?: number
}
export type AssetChange =
  | { action: 'upload'; input: UploadInput }
  | { action: 'rename'; id: string; name: string }
  | { action: 'bind'; id: string; token: number }
  | { action: 'refresh' | 'delete'; id: string }

type Response<T> = { success: boolean; message: string; data: T }
const base = '/api/seedance/assets'
// Refresh authentication before a write. Never replay an upload or binding.
const write = { singleUseAuthorization: true }

export async function listAssets(params: AssetFilters) {
  const res = await api.get<Response<{ items: Asset[]; total: number }>>(base, {
    params,
  })
  return requireServerSuccess(res.data).data
}

export async function getAssetKeys() {
  const res = await api.get<Response<AssetKey[]>>(`${base}/keys`)
  return requireServerSuccess(res.data).data
}

export async function getAssetModels(token: number) {
  const res = await api.get<Response<string[]>>(`${base}/keys/${token}/models`)
  return requireServerSuccess(res.data).data
}

export async function getAsset(id: string) {
  const res = await api.get<Response<Asset>>(
    `${base}/${encodeURIComponent(id)}`
  )
  return requireServerSuccess(res.data).data
}

export async function getPreview(asset: Asset, signal: AbortSignal) {
  const { data } = await api.get<Blob>(
    `${base}/${encodeURIComponent(asset.id)}/preview`,
    {
      responseType: 'blob',
      signal,
      disableDuplicate: true,
    }
  )
  if (!data.size || mediaType(data.type) !== asset.asset_type) {
    throw new Error(t('Preview unavailable'))
  }
  return data
}

export async function changeAsset(
  change: AssetChange,
  userId: number
): Promise<void> {
  if (change.action === 'upload') {
    const { file, model, token, name } = change.input
    const url = await new Promise<string>((resolve, reject) => {
      const reader = new FileReader()
      reader.addEventListener('error', () =>
        reject(new Error(t('Could not read the file')))
      )
      reader.addEventListener('load', () => resolve(String(reader.result)))
      reader.readAsDataURL(file.file)
    })
    // Reading a large file can outlive the account that opened the dialog.
    if (useAuthStore.getState().auth.user?.id !== userId) {
      throw new Error(t('Session expired!'))
    }
    const res = await api.post(
      base,
      {
        token_id: Number(token),
        model,
        asset_type: file.type,
        url,
        name: name || undefined,
      },
      write
    )
    requireServerSuccess(res.data)
    return
  }
  const path = `${base}/${encodeURIComponent(change.id)}`
  switch (change.action) {
    case 'rename':
      requireServerSuccess(
        (await api.patch(path, { name: change.name }, write)).data
      )
      break
    case 'bind':
      requireServerSuccess(
        (await api.post(`${path}/bind`, { token_id: change.token }, write)).data
      )
      break
    case 'refresh':
      requireServerSuccess((await api.post(`${path}/refresh`, {}, write)).data)
      break
    case 'delete':
      requireServerSuccess((await api.delete(path, write)).data)
  }
}
