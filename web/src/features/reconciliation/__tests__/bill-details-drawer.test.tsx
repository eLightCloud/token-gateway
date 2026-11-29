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
import { render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, expect, it, vi } from 'vitest'

import { api } from '@/lib/api'

import { BillDetailsDrawer } from '../components/bill-details-drawer'

afterEach(() => vi.restoreAllMocks())

it('shows recorded amounts first and reveals reconciliation fields on demand', async () => {
  const user = userEvent.setup()
  const requestId = 'local-request-2026112700000000-example-with-long-id'
  const selected = {
    key: 'user:23',
    label: 'Demo customer',
    user_id: 23,
    record_count: 1,
    prompt_tokens: 5,
    completion_tokens: 2,
    quota: 1200,
  }
  const get = vi.spyOn(api, 'get').mockImplementation(async (path) => ({
    data: {
      success: true,
      data: {
        page: 1,
        page_size: 20,
        total: path.endsWith('/entries') ? 3 : 1,
        items: path.endsWith('/entries')
          ? [
              {
                id: 1,
                user_id: 23,
                created_at: 1795135965,
                type: 'consume',
                request_id: requestId,
                model_name: 'example-model',
                prompt_tokens: 5,
                completion_tokens: 2,
                quota: 25496,
                money_snapshot: {
                  exchange_rate: '6.7632',
                  quota_per_unit: '500000',
                  amount: '0.34486909',
                },
                channel_api_address: 'https://api.example.test',
              },
              {
                id: 2,
                created_at: 1795135964,
                type: 'refund',
                model_name: 'refunded-model',
                quota: -50_000,
                money_snapshot: {
                  exchange_rate: '8',
                  quota_per_unit: '500000',
                  amount: '-0.80000000',
                },
              },
              {
                id: 3,
                created_at: 1795135963,
                type: 'consume',
                model_name: 'legacy-model',
                quota: 50,
              },
            ]
          : [
              {
                ...selected,
                key: 'model:example-model',
                model_name: 'example-model',
              },
            ],
      },
    },
  }))
  const client = new QueryClient()
  const view = render(
    <QueryClientProvider client={client}>
      <BillDetailsDrawer
        filters={{
          startTimestamp: 1790784000,
          endTimestamp: 1791043200,
          perspective: 'customer',
          dimension: 'user',
          billType: 'all',
          page: 1,
          pageSize: 20,
        }}
        dimension='user'
        selected={selected}
        onOpenChange={vi.fn()}
      />
    </QueryClientProvider>
  )
  const drawer = within(screen.getByRole('dialog', { name: /Demo customer/ }))
  expect(drawer.getByRole('tab', { name: 'Bill records' })).toHaveAttribute(
    'aria-selected',
    'true'
  )
  const headings = await drawer.findAllByRole('columnheader')
  expect(headings.map((cell) => cell.textContent)).toEqual([
    'Model',
    'Amount',
    'Time (Beijing time)',
    'Details',
  ])
  const record = drawer.getByRole('row', { name: /example-model/ })
  expect(
    within(record).getByText(/Historical CNY amount.*¥0\.34486909/)
  ).toBeVisible()
  expect(within(record).getByText('$0.050992')).toBeVisible()
  expect(within(record).getByText('2026-11-20')).toBeVisible()
  expect(within(record).getByText('08:52:45')).toBeVisible()
  expect(drawer.getByText(/Historical CNY amount.*-0\.8/)).toBeVisible()
  expect(drawer.getByText('$0.0001')).toBeVisible()
  expect(drawer.getByText('Historical exchange rate unavailable')).toBeVisible()
  expect(drawer.queryByText('1 USD = 6.7632 CNY')).not.toBeInTheDocument()
  expect(
    drawer.queryByRole('button', { name: 'Next page' })
  ).not.toBeInTheDocument()

  const details = within(record).getByRole('button', { name: 'View details' })
  expect(details).toHaveAttribute('aria-expanded', 'false')
  details.focus()
  await user.keyboard('{Enter}')
  expect(details).toHaveAttribute('aria-expanded', 'true')
  expect(drawer.getByText('1 USD = 6.7632 CNY')).toBeVisible()
  expect(drawer.queryByText('1 USD = 8 CNY')).not.toBeInTheDocument()
  expect(drawer.getByText('https://api.example.test')).toBeVisible()
  await user.click(
    drawer.getByRole('button', { name: 'Copy Local request ID' })
  )
  expect(await navigator.clipboard.readText()).toBe(requestId)

  await user.click(details)
  expect(details).toHaveAttribute('aria-expanded', 'false')
  expect(drawer.queryByText('1 USD = 6.7632 CNY')).not.toBeInTheDocument()

  await user.click(drawer.getByRole('tab', { name: 'By model' }))
  expect(drawer.getByRole('tab', { name: 'By model' })).toHaveAttribute(
    'aria-selected',
    'true'
  )
  expect(
    drawer.queryByRole('button', { name: 'View details' })
  ).not.toBeInTheDocument()
  expect(await drawer.findByText('example-model')).toBeVisible()
  expect(
    drawer.getAllByRole('columnheader').map((cell) => cell.textContent)
  ).toEqual([
    'Model',
    'Recorded net expense',
    'Customer discount',
    'Records',
    'Total tokens',
  ])
  expect(get).toHaveBeenCalledWith(
    '/api/reconciliation/groups',
    expect.objectContaining({
      params: expect.objectContaining({ dimension: 'user_model', user_id: 23 }),
    })
  )
  view.unmount()
  client.clear()
})
