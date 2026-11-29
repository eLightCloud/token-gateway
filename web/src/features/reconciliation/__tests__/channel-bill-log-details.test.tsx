import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { render, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, expect, it, vi } from 'vitest'

import { api } from '@/lib/api'

import type { ChannelBillEntry } from '../channel-bill-api'
import { ChannelBillEntries } from '../components/channel-bill-tables'

vi.mock('@lobehub/icons', () => ({}))

afterEach(() => vi.restoreAllMocks())

const entry: ChannelBillEntry = {
  key: 104,
  at: 1795665600,
  channel_id: 17,
  channel: 'Gateway',
  model: 'model-a',
  amount: '0.012345',
  records: 1,
  prompt_tokens: 125,
  completion_tokens: 42,
  request_id: 'local-id',
  upstream_request_id: 'provider-id',
}

const log = {
  id: 8,
  user_id: 12,
  created_at: entry.at,
  type: 2,
  content: '',
  channel: entry.channel_id,
  model_name: entry.model,
  request_id: entry.request_id,
  upstream_request_id: entry.upstream_request_id,
  prompt_tokens: entry.prompt_tokens,
  completion_tokens: entry.completion_tokens,
  token_id: 10,
  token_name: 'Linked token',
}

function renderEntries(...rows: ChannelBillEntry[]) {
  const client = new QueryClient()
  render(
    <QueryClientProvider client={client}>
      <ChannelBillEntries rows={rows} filtered={false} />
    </QueryClientProvider>
  )
  return userEvent.setup()
}

it('loads the selected row’s usage log on keyboard activation and returns focus on close', async () => {
  const get = vi.spyOn(api, 'get').mockResolvedValue({
    data: {
      success: true,
      data: {
        page: 1,
        page_size: 20,
        total: 2,
        items: [
          { ...log, prompt_tokens: 100, token_name: 'Other usage log' },
          log,
        ],
      },
    },
  })
  const user = renderEntries(entry, { ...entry, key: 105, request_id: 'other' })
  const buttons = screen.getAllByRole('button', { name: 'Details' })
  expect(buttons).toHaveLength(2)
  expect(get).not.toHaveBeenCalled()

  await user.tab()
  expect(buttons[0]).toHaveFocus()
  await user.keyboard('{Enter}')

  const dialog = await screen.findByRole('dialog', {
    name: 'Consumption details',
  })
  expect(
    await within(dialog).findByText('Linked token', {}, { timeout: 10_000 })
  ).toBeVisible()
  expect(within(dialog).queryByText('Other usage log')).toBeNull()
  const request = new URL(get.mock.calls[0][0], 'http://localhost')
  expect(request.pathname).toBe('/api/log')
  expect(Object.fromEntries(request.searchParams)).toMatchObject({
    type: '2',
    channel: '17',
    start_timestamp: String(entry.at),
    end_timestamp: String(entry.at),
    request_id: 'local-id',
    upstream_request_id: 'provider-id',
  })

  await user.keyboard('{Escape}')
  await waitFor(() => expect(buttons[0]).toHaveFocus())
  expect(screen.queryByRole('dialog')).toBeNull()
})

it('finds an upstream-only log across pages for an unassigned channel', async () => {
  const get = vi
    .spyOn(api, 'get')
    .mockResolvedValueOnce({
      data: {
        success: true,
        data: { page: 1, page_size: 1, total: 2, items: [log] },
      },
    })
    .mockResolvedValueOnce({
      data: {
        success: true,
        data: {
          page: 2,
          page_size: 1,
          total: 2,
          items: [{ ...log, channel: 0, request_id: undefined }],
        },
      },
    })
  const user = renderEntries({ ...entry, channel_id: 0, request_id: '' })
  await user.click(screen.getByRole('button', { name: 'Details' }))

  const dialog = await screen.findByRole('dialog')
  expect(
    await within(dialog).findByText('Linked token', {}, { timeout: 10_000 })
  ).toBeVisible()
  const request = new URL(get.mock.calls[1][0], 'http://localhost')
  expect(request.searchParams.get('p')).toBe('2')
  expect(request.searchParams.get('upstream_request_id')).toBe('provider-id')
  expect(request.searchParams.has('request_id')).toBe(false)
})

it('keeps details available for a row without request IDs and skips the log search', async () => {
  const get = vi.spyOn(api, 'get')
  const user = renderEntries({
    ...entry,
    request_id: '',
    upstream_request_id: '',
  })
  await user.click(screen.getByRole('button', { name: 'Details' }))

  const dialog = await screen.findByRole('dialog')
  expect(within(dialog).getByRole('status')).toHaveTextContent(
    'No matching usage log available'
  )
  expect(get).not.toHaveBeenCalled()
})

it('shows loading and cancels the lookup when the user closes the dialog', async () => {
  const get = vi
    .spyOn(api, 'get')
    .mockImplementationOnce(() => new Promise(() => {}))
  const user = renderEntries(entry)
  await user.click(screen.getByRole('button', { name: 'Details' }))

  const dialog = await screen.findByRole('dialog')
  expect(within(dialog).getByRole('status')).toHaveTextContent('Loading...')
  const signal = get.mock.calls[0][1]?.signal
  expect(signal?.aborted).toBe(false)
  await user.keyboard('{Escape}')
  await waitFor(() => expect(signal?.aborted).toBe(true))
})

it('allows retry after a failed lookup and shows when the log is missing', async () => {
  vi.spyOn(api, 'get')
    .mockResolvedValueOnce({
      data: { success: false, message: 'Lookup failed' },
    })
    .mockResolvedValueOnce({ data: { success: true, data: { items: [] } } })
  const user = renderEntries(entry)
  await user.click(screen.getByRole('button', { name: 'Details' }))

  const dialog = await screen.findByRole('dialog')
  expect(await within(dialog).findByRole('alert')).toHaveTextContent(
    'Could not load usage log'
  )
  await user.click(within(dialog).getByRole('button', { name: 'Retry' }))
  expect(
    await within(dialog).findByText('No matching usage log available')
  ).toBeVisible()
})
