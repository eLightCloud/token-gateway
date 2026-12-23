import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { expect, test, vi } from 'vitest'

import { api } from '@/lib/api'

import { ChannelTestHistory } from '../dialogs/channel-test-history'

const endpoint = '/api/reconciliation/transactions/channel-bill'
const entry = {
  key: 1,
  at: 1793462400,
  model: 'Model A',
  attempt_id: 'attempt-a',
  outcome: 'test_completed',
  prompt_tokens: 1262,
  completion_tokens: 3,
  request_id: 'local-a',
  upstream_request_id: 'upstream-a',
  amount: '0.000000015',
  cost: { source: 'provider', original_amount: '0.000000015', currency: 'USD' },
}

function renderHistory() {
  vi.spyOn(Date, 'now').mockReturnValue(Date.parse('2026-11-15T00:00:00Z'))
  const user = userEvent.setup()
  render(
    <QueryClientProvider client={new QueryClient()}>
      <ChannelTestHistory channelId={9} />
    </QueryClientProvider>
  )
  return user
}

test('shows reported and confirmed amounts without treating missing evidence as zero', async () => {
  const entries = [
    entry,
    {
      ...entry,
      key: 2,
      model: 'Model B',
      amount: '0',
      cost: { source: 'reconciled', original_amount: '0', currency: 'USD' },
    },
    {
      ...entry,
      key: 3,
      model: 'Model C',
      amount: '',
      cost: undefined,
      outcome: 'upstream_error',
      prompt_tokens: 0,
      completion_tokens: 0,
    },
    {
      ...entry,
      key: 4,
      model: 'Model D',
      amount: '',
      prompt_tokens: 0,
      completion_tokens: 0,
      cost: { source: 'estimate', original_amount: '0.0012', currency: 'CNY' },
    },
  ]
  vi.spyOn(api, 'get').mockResolvedValue({
    data: { success: true, data: { as_of: entry.at, entries } },
  })
  const user = renderHistory()
  const first = within(await screen.findByRole('row', { name: /Model A/ }))
  expect(first.getByText('1,262 / 3')).toBeVisible()
  expect(first.getByText('$0.000000015')).toBeVisible()
  expect(first.getByText('Provider reported')).toBeVisible()
  const zero = within(screen.getByRole('row', { name: /Model B/ }))
  expect(zero.getByText('$0.00')).toBeVisible()
  expect(zero.getByText('Reconciled')).toBeVisible()
  const failed = screen.getByRole('row', { name: /Model C/ })
  expect(failed).toHaveTextContent('Failed')
  expect(failed).toHaveTextContent('Not reported')
  expect(failed).not.toHaveTextContent(/\$|0 \/ 0/)
  const estimated = within(screen.getByRole('row', { name: /Model D/ }))
  expect(estimated.queryByText('0 / 0')).toBeNull()
  expect(estimated.getByText('0.0012 CNY')).toBeVisible()
  expect(estimated.getByText('Estimated cost')).toBeVisible()
  await user.click(
    first.getByRole('button', { name: 'Copy Upstream Request ID' })
  )
  expect(await navigator.clipboard.readText()).toBe('upstream-a')
})

test('pages through the selected channel test snapshot and resets on a new Beijing month', async () => {
  const get = vi
    .spyOn(api, 'get')
    .mockResolvedValueOnce({
      data: {
        success: true,
        data: { entries: [entry], more: true, version: 'v1', as_of: entry.at },
      },
    })
    .mockResolvedValueOnce({
      data: {
        success: true,
        data: { entries: [{ ...entry, model: 'Second page' }] },
      },
    })
    .mockResolvedValueOnce({
      data: { success: true, data: { entries: [], pending: true } },
    })
  const user = renderHistory()
  await user.click(await screen.findByRole('button', { name: 'Next page' }))
  expect(await screen.findByText('Second page')).toBeVisible()
  expect(get).toHaveBeenLastCalledWith(
    endpoint,
    expect.objectContaining({
      params: {
        source: 'tests',
        view: 'entries',
        channel_id: 9,
        from: 1793462400,
        until: 1796054400,
        page: 2,
        version: 'v1',
        as_of: entry.at,
      },
    })
  )
  await user.click(screen.getByRole('button', { name: 'Previous month' }))
  expect(await screen.findByRole('status')).toHaveTextContent(
    'Test history is updating'
  )
  expect(screen.queryByRole('table')).toBeNull()
  expect(screen.queryByText('No channel tests in this period')).toBeNull()
  expect(get).toHaveBeenLastCalledWith(
    endpoint,
    expect.objectContaining({
      params: {
        source: 'tests',
        view: 'entries',
        channel_id: 9,
        from: 1790784000,
        until: 1793462400,
        page: 1,
      },
    })
  )
})

test('hides stale results after refresh fails and retries the selected channel', async () => {
  vi.spyOn(api, 'get')
    .mockResolvedValueOnce({
      data: { success: true, data: { entries: [entry], as_of: entry.at } },
    })
    .mockResolvedValueOnce({ data: { success: false, message: 'unavailable' } })
    .mockResolvedValueOnce({ data: { success: true, data: { entries: [] } } })
  const user = renderHistory()
  expect(await screen.findByText('Model A')).toBeVisible()
  await user.click(screen.getByRole('button', { name: 'Refresh' }))
  expect(await screen.findByRole('alert')).toHaveTextContent(
    'Could not load usage log'
  )
  expect(screen.queryByRole('table')).toBeNull()
  await user.click(screen.getByRole('button', { name: 'Retry' }))
  expect(
    await screen.findByText('No channel tests in this period')
  ).toBeVisible()
})

test('pending snapshots keep the published cutoff until an explicit refresh', async () => {
  const firstPage = {
    data: {
      success: true,
      data: { entries: [entry], more: true, pending: true, as_of: entry.at },
    },
  }
  const get = vi
    .spyOn(api, 'get')
    .mockResolvedValueOnce(firstPage)
    .mockResolvedValueOnce({
      data: {
        success: true,
        data: {
          entries: [{ ...entry, model: 'Earlier test' }],
          pending: true,
          as_of: entry.at,
        },
      },
    })
    .mockResolvedValueOnce(firstPage)
    .mockResolvedValueOnce({
      data: {
        success: true,
        data: { entries: [{ ...entry, model: 'Latest test' }] },
      },
    })
  const user = renderHistory()
  await user.click(await screen.findByRole('button', { name: 'Next page' }))
  expect(await screen.findByText('Earlier test')).toBeVisible()
  expect(get).toHaveBeenLastCalledWith(
    endpoint,
    expect.objectContaining({
      params: expect.objectContaining({ page: 2, as_of: entry.at }),
    })
  )
  await user.click(screen.getByRole('button', { name: 'Previous page' }))
  expect(await screen.findByText('Model A')).toBeVisible()
  expect(get).toHaveBeenLastCalledWith(
    endpoint,
    expect.objectContaining({
      params: expect.objectContaining({ page: 1, as_of: entry.at }),
    })
  )
  await user.click(screen.getByRole('button', { name: 'Refresh' }))
  expect(await screen.findByText('Latest test')).toBeVisible()
  expect(get.mock.lastCall?.[1]?.params).toEqual(get.mock.calls[0][1]?.params)
})
