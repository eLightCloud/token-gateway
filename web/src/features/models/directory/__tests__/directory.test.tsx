import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import {
  cleanup,
  render,
  screen,
  within,
  waitFor,
} from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, expect, it, vi } from 'vitest'

import { api } from '@/lib/api'

import type { Directory, Supplier } from '../data'
import { Related } from '../related'
import { SupplierEditor } from '../supplier-editor'

afterEach(() => {
  cleanup()
  vi.restoreAllMocks()
})
it('opens the complete list before navigating even for one channel', async () => {
  const select = vi.fn()
  const user = userEvent.setup()
  render(<Related title='Channels' items={[{ label: 'JD', select }]} />)
  await user.click(screen.getByRole('button', { name: /JD/ }))
  expect(select).not.toHaveBeenCalled()
  await user.click(
    within(screen.getByRole('dialog')).getByRole('button', { name: /JD/ })
  )
  expect(select).toHaveBeenCalledTimes(1)
})
it('keeps shared URLs unchanged until the affected channels are confirmed', async () => {
  const supplier: Supplier = {
    id: 'vendor',
    name: 'Test supplier',
    alias: '',
    console: '',
    remark: '',
    addresses: [
      { id: 'main', name: 'Main', url: 'https://one.example' },
      { id: 'backup', name: 'Backup', url: 'https://two.example' },
    ],
  }
  const data: Directory = {
    catalog: {
      channels: ['Alpha', 'Bravo', 'Charlie'].map((name, id) => ({
        id,
        name,
        enabled: true,
        models: [],
      })),
      models: {},
      manufacturers: [],
    },
    visibility: { domestic_only: true, discounted_only: true },
    supply: {
      revision: 'rev',
      suppliers: [supplier],
      bindings: {
        0: { supplier: 'vendor', address: 'main' },
        1: { supplier: 'vendor', address: 'main' },
        2: { supplier: 'vendor', address: 'backup' },
      },
    },
  }
  const save = vi
    .spyOn(api, 'put')
    .mockResolvedValue({ data: { success: true } })
  const user = userEvent.setup()
  const client = new QueryClient()
  render(
    <QueryClientProvider client={client}>
      <SupplierEditor
        editable
        data={data}
        supplier={supplier}
        close={() => {}}
      />
    </QueryClientProvider>
  )
  expect(screen.getByRole('button', { name: 'Delete' })).toBeDisabled()
  const input = screen.getAllByLabelText('API address')[0]
  await user.clear(input)
  await user.type(input, 'https://changed.example')
  await user.click(screen.getByRole('button', { name: 'Save' }))
  const confirm = await screen.findByRole('alertdialog')
  expect(confirm).toHaveTextContent('Alpha')
  expect(confirm).toHaveTextContent('Bravo')
  expect(confirm).not.toHaveTextContent('Charlie')
  await user.click(within(confirm).getByRole('button', { name: 'Cancel' }))
  expect(save).not.toHaveBeenCalled()
  await user.click(screen.getByRole('button', { name: 'Save' }))
  await user.click(await screen.findByRole('button', { name: 'Continue' }))
  await waitFor(() =>
    expect(save).toHaveBeenCalledWith(
      '/api/channel/suppliers',
      expect.objectContaining({
        confirm: [0, 1],
        revision: 'rev',
        remove: false,
      })
    )
  )
  client.clear()
})
