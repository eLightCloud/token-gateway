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
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import {
  act,
  cleanup,
  render,
  screen,
  waitFor,
  within,
} from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import type { InternalAxiosRequestConfig } from 'axios'
import { afterEach, expect, it, vi } from 'vitest'

import { api } from '@/lib/api'
import { useAuthStore } from '@/stores/auth-store'

import { SeedanceAssets } from '..'
import type { Asset, AssetKey } from '../api'

const base = '/api/seedance/assets'
const originalAdapter = api.defaults.adapter
const asset: Asset = {
  id: 'ast_abcd',
  name: 'Headshot',
  asset_type: 'Image',
  status: 'Active',
  created_at: 1700000000,
  updated_at: 1700000001,
  token_id: 7,
  token_name: 'Studio',
  token_deleted: false,
  token_enabled: true,
}
const keys: AssetKey[] = [
  { id: 7, name: 'Studio', enabled: true },
  { id: 8, name: 'Disabled', enabled: false },
]
const client = new QueryClient({
  defaultOptions: { queries: { retry: false } },
})
afterEach(() => {
  cleanup()
  client.clear()
  useAuthStore.getState().auth.reset()
  vi.unstubAllGlobals()
  api.defaults.adapter = originalAdapter
})

function library(
  options: {
    items?: Asset[]
    available?: AssetKey[]
    preview?: Blob
    failWrite?: boolean
    failList?: boolean
  } = {}
) {
  const items = options.items ?? [asset]
  const requests: InternalAxiosRequestConfig[] = []
  useAuthStore.getState().auth.setBundle({
    user: { id: 1, username: 'alice', role: 1 },
    access_token: 'session-fixture',
    token_type: 'Bearer',
    access_expires_at: 4102444800,
    session: {
      sid: 'test-alice',
      current: true,
      ip: '',
      user_agent: '',
      login_method: 'test',
      created_at: 1,
      last_active_at: 1,
      expires_at: 4102444800,
    },
  })
  api.defaults.adapter = async (config) => {
    requests.push(config)
    const reply = (data: unknown) => ({
      status: 200,
      statusText: 'OK',
      config,
      headers: {},
      data,
    })
    if (config.method !== 'get') {
      return reply({
        success: !options.failWrite,
        message: options.failWrite ? 'Asset not found' : '',
        data: asset,
      })
    }
    if (config.url === base) {
      return reply({
        success: !options.failList,
        data: { items, total: items.length },
      })
    }
    if (config.url === `${base}/keys`) {
      return reply({ success: true, data: options.available ?? keys })
    }
    if (config.url === `${base}/keys/7/models`) {
      return reply({ success: true, data: ['studio-video'] })
    }
    if (config.url === `${base}/keys/9/models`) {
      return reply({ success: true, data: ['cinema-video'] })
    }
    if (config.url === `${base}/${asset.id}`) {
      return reply({ success: true, data: items[0] })
    }
    if (config.url === `${base}/${asset.id}/preview`) {
      return reply(options.preview)
    }
    throw new Error('Unexpected request')
  }
  const user = userEvent.setup()
  render(
    <QueryClientProvider client={client}>
      <SeedanceAssets />
    </QueryClientProvider>
  )
  return { user, requests }
}

it('shows all ownership states in both layouts without fetching media or refreshing statuses', async () => {
  const { user, requests } = library({
    items: [
      asset,
      { ...asset, id: 'ast_legacy', name: 'A'.repeat(230), token_id: null },
      {
        ...asset,
        id: 'ast_orphan',
        token_id: 10,
        token_deleted: true,
        name: 'Lighting',
      },
    ],
  })
  expect(await screen.findByText('Studio #7')).toBeVisible()
  expect(screen.getByText('Unassigned')).toBeVisible()
  expect(screen.getByText('Deleted API key #10')).toBeVisible()
  expect(screen.getByText('A'.repeat(230))).toHaveClass('truncate')
  expect(screen.getByRole('button', { name: 'Card view' })).toHaveAttribute(
    'aria-pressed',
    'true'
  )
  await user.click(screen.getByRole('button', { name: 'Table view' }))
  expect(await screen.findByRole('table')).toHaveTextContent(
    'Deleted API key #10'
  )
  expect(requests.map((req) => req.url).sort()).toEqual([base, `${base}/keys`])
  await user.click(screen.getByRole('button', { name: 'Actions for Lighting' }))
  expect(
    screen.queryByRole('menuitem', { name: 'Assign API key' })
  ).not.toBeInTheDocument()
})

it('sends server filters for legacy assets and trimmed search text and clears both on reset', async () => {
  const { user, requests } = library({ items: [] })
  expect(await screen.findByText('No assets found')).toBeVisible()
  await user.click(screen.getByRole('button', { name: 'API key' }))
  await user.click(await screen.findByRole('option', { name: 'Unassigned' }))
  await user.keyboard('{Escape}')
  await user.type(
    screen.getByPlaceholderText('Search by name or asset ID'),
    '  ast_22 '
  )
  const latest = () => requests.at(-1)?.params
  await waitFor(() =>
    expect(latest()).toMatchObject({
      token_id: 'legacy',
      keyword: 'ast_22',
      p: 1,
      page_size: 20,
    })
  )
  await user.click(screen.getByRole('button', { name: 'Reset' }))
  await waitFor(() => expect(latest().keyword).toBeUndefined())
  expect(latest().token_id).toBeUndefined()
})

it('applies media, status and inclusive time filters without changing the media type spelling', async () => {
  const { user, requests } = library()
  await screen.findByText('Headshot')
  for (const [name, option] of [
    ['Type', 'Video'],
    ['Status', 'Processing'],
  ]) {
    await user.click(screen.getByRole('button', { name }))
    await user.click(await screen.findByRole('option', { name: option }))
    await user.keyboard('{Escape}')
  }
  await user.click(screen.getByRole('button', { name: 'Date Range' }))
  await user.click(await screen.findByRole('button', { name: 'Today' }))
  const date = new Date()
  const start = Math.floor(date.setHours(0, 0, 0, 0) / 1000)
  const end = Math.floor(date.setHours(23, 59, 59, 999) / 1000)
  await waitFor(() =>
    expect(requests.at(-1)?.params).toMatchObject({
      asset_type: 'Video',
      status: 'Processing',
      start_timestamp: start,
      end_timestamp: end,
    })
  )
})

it('copies either the public ID or the complete asset URI', async () => {
  const { user } = library()
  const copy = vi.spyOn(navigator.clipboard, 'writeText').mockResolvedValue()
  await user.click(await screen.findByRole('button', { name: 'Copy asset ID' }))
  expect(copy).toHaveBeenCalledWith('ast_abcd')
  await user.click(screen.getByRole('button', { name: 'Copy asset URI' }))
  expect(copy).toHaveBeenCalledWith('asset://ast_abcd')
})

it('does not mistake an API error for an empty list and retries only on demand', async () => {
  const options = { failList: true }
  const { user } = library(options)
  expect(await screen.findByText('Could not load assets')).toBeVisible()
  options.failList = false
  await user.click(screen.getByRole('button', { name: 'Retry' }))
  expect(await screen.findByText('Headshot')).toBeVisible()
})

it.each([
  ['Image', 'image/jpeg'],
  ['Video', 'video/mp4'],
  ['Audio', 'audio/mpeg'],
] as const)(
  'loads %s on demand with the session header and revokes its blob when the session ends',
  async (assetType, mime) => {
    const createObjectURL = vi.fn(() => 'blob:preview')
    const revokeObjectURL = vi.fn()
    vi.stubGlobal(
      'URL',
      class extends URL {
        static createObjectURL = createObjectURL
        static revokeObjectURL = revokeObjectURL
      }
    )
    const { user, requests } = library({
      items: [{ ...asset, asset_type: assetType }],
      preview: new Blob(['a'], { type: mime }),
    })
    await user.click(await screen.findByRole('button', { name: 'Preview' }))
    const dialog = await screen.findByRole('dialog')
    const media =
      assetType === 'Image'
        ? await within(dialog).findByAltText('Headshot')
        : await within(dialog).findByLabelText('Headshot', {
            selector: assetType.toLowerCase(),
          })
    expect(media).toHaveAttribute('src', 'blob:preview')
    if (assetType !== 'Image') expect(media).toHaveAttribute('controls')
    const request = requests.find((req) => req.url?.endsWith('/preview'))
    expect(request?.headers.Authorization).toBe('Bearer session-fixture')
    expect(request?.url).toBe(`${base}/ast_abcd/preview`)
    act(() => useAuthStore.getState().auth.reset())
    expect(screen.queryByText('Headshot')).not.toBeInTheDocument()
    expect(revokeObjectURL).toHaveBeenCalledWith('blob:preview')
  }
)

it('rejects a non-media preview response without rendering it', async () => {
  const { user } = library({
    preview: new Blob(['<html>'], { type: 'text/html' }),
  })
  await user.click(await screen.findByRole('button', { name: 'Preview' }))
  expect(await screen.findByText('Preview unavailable')).toBeVisible()
  expect(screen.queryByRole('img')).not.toBeInTheDocument()
})

it('explains why upload is disabled if the account has only inactive keys', async () => {
  const { user, requests } = library({ available: [keys[1]] })
  await screen.findByText('Headshot')
  await user.click(screen.getByRole('button', { name: 'Upload asset' }))
  expect(
    await screen.findByText(
      'No active API keys. Create or enable one in API Keys.'
    )
  ).toBeVisible()
  expect(screen.getByRole('combobox', { name: 'API key' })).toBeDisabled()
  expect(screen.getByRole('button', { name: 'Upload' })).toBeDisabled()
  expect(requests.some((req) => req.url?.endsWith('/models'))).toBe(false)
})

it('requires a valid key, its model and a supported file and sends a single authenticated upload', async () => {
  const { user, requests } = library({
    available: [...keys, { id: 9, name: 'Cinema', enabled: true }],
  })
  await screen.findByText('Headshot')
  await user.click(screen.getByRole('button', { name: 'Upload asset' }))
  const upload = screen.getByRole('button', { name: 'Upload' })
  expect(upload).toBeDisabled()
  const key = screen.getByRole('combobox', { name: 'API key' })
  const model = screen.getByRole('combobox', { name: 'Model' })
  expect(model).toBeDisabled()
  await user.click(key)
  expect(
    screen.queryByRole('option', { name: 'Disabled #8' })
  ).not.toBeInTheDocument()
  await user.click(await screen.findByRole('option', { name: 'Studio #7' }))
  await waitFor(() => expect(model).toBeEnabled())
  await user.click(model)
  await user.click(await screen.findByRole('option', { name: 'studio-video' }))
  await user.click(key)
  await user.click(await screen.findByRole('option', { name: 'Cinema #9' }))
  expect(model).toHaveValue('')
  expect(upload).toBeDisabled()
  await waitFor(() => expect(model).toBeEnabled())
  await user.click(model)
  await user.click(await screen.findByRole('option', { name: 'cinema-video' }))
  const file = screen.getByLabelText('File')
  await user.upload(file, new File([], 'empty.jpg', { type: 'image/jpeg' }))
  expect(
    await screen.findByText('Check the file format and size.')
  ).toBeVisible()
  expect(file).toHaveAttribute('aria-invalid', 'true')
  await user.upload(file, new File(['a'], 'pic.jpg', { type: 'image/jpeg' }))
  await user.click(upload)
  await waitFor(() =>
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
  )
  const writes = requests.filter((req) => req.method === 'post')
  expect(writes).toHaveLength(1)
  expect(writes[0].url).toBe(base)
  expect(writes[0].skipAuthRefresh).toBe(true)
  expect(JSON.parse(writes[0].data)).toEqual({
    token_id: 9,
    model: 'cinema-video',
    url: 'data:image/jpeg;base64,YQ==',
    asset_type: 'Image',
  })
})

it('requires explicit confirmation before binding an unassigned asset to an enabled key', async () => {
  const { user, requests } = library({ items: [{ ...asset, token_id: null }] })
  await user.click(
    await screen.findByRole('button', { name: 'Actions for Headshot' })
  )
  await user.click(
    await screen.findByRole('menuitem', { name: 'Assign API key' })
  )
  expect(screen.getByRole('button', { name: 'Continue' })).toBeDisabled()
  await user.click(screen.getByRole('combobox', { name: 'API key' }))
  await user.click(await screen.findByRole('option', { name: 'Studio #7' }))
  await user.click(screen.getByRole('button', { name: 'Continue' }))
  const dialog = await screen.findByRole('alertdialog')
  expect(dialog).toHaveTextContent('Headshot')
  expect(dialog).toHaveTextContent('Studio #7')
  expect(requests.some((req) => req.method === 'post')).toBe(false)
  await user.click(
    within(dialog).getByRole('button', { name: 'Confirm assignment' })
  )
  await waitFor(() =>
    expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument()
  )
  const request = requests.find((req) => req.method === 'post')
  expect(request?.url).toBe(`${base}/ast_abcd/bind`)
  expect(JSON.parse(request?.data)).toEqual({ token_id: 7 })
})

it('validates a rename and sends the trimmed name after keyboard submission', async () => {
  const { user, requests } = library()
  await user.click(
    await screen.findByRole('button', { name: 'Actions for Headshot' })
  )
  await user.click(await screen.findByRole('menuitem', { name: 'Rename' }))
  const field = await screen.findByRole('textbox', { name: 'Asset name' })
  await user.clear(field)
  await user.type(field, '   {Enter}')
  expect(await screen.findByText('Enter an asset name')).toBeVisible()
  expect(requests.some((req) => req.method === 'patch')).toBe(false)
  await user.type(field, 'Clouds {Enter}')
  await waitFor(() =>
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
  )
  const patch = requests.find((req) => req.method === 'patch')
  expect(patch?.url).toBe(`${base}/ast_abcd`)
  expect(JSON.parse(patch?.data)).toEqual({ name: 'Clouds' })
})

it('refreshes a processing asset only after an explicit request', async () => {
  const { user, requests } = library({
    items: [{ ...asset, status: 'Processing' }],
  })
  expect(await screen.findByRole('button', { name: 'Details' })).toBeVisible()
  await user.click(screen.getByRole('button', { name: 'Actions for Headshot' }))
  await user.click(
    await screen.findByRole('menuitem', { name: 'Refresh status' })
  )
  await waitFor(() =>
    expect(requests.find((req) => req.method === 'post')?.url).toBe(
      `${base}/ast_abcd/refresh`
    )
  )
  expect(requests.some((req) => req.url?.endsWith('/preview'))).toBe(false)
})

it('keeps the delete dialog open after a failed write and never replays the request', async () => {
  const { user, requests } = library({ failWrite: true })
  await user.click(
    await screen.findByRole('button', { name: 'Actions for Headshot' })
  )
  await user.click(await screen.findByRole('menuitem', { name: 'Delete' }))
  const dialog = await screen.findByRole('alertdialog')
  expect(requests.some((req) => req.method === 'delete')).toBe(false)
  const confirm = within(dialog).getByRole('button', { name: 'Delete' })
  await user.click(confirm)
  await waitFor(() =>
    expect(requests.filter((req) => req.method === 'delete')).toHaveLength(1)
  )
  await waitFor(() => expect(confirm).toBeEnabled())
  expect(dialog).toBeVisible()
  expect(requests.find((req) => req.method === 'delete')?.url).toBe(
    `${base}/ast_abcd`
  )
})
