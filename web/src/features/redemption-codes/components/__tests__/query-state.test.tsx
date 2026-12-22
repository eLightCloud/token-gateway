import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, expect, test, vi } from 'vitest'

import { api } from '@/lib/api'

import { RedemptionsProvider } from '../redemptions-provider'
import { RedemptionsTable } from '../redemptions-table'

vi.mock('@tanstack/react-router', async (load) => ({
  ...(await load<typeof import('@tanstack/react-router')>()),
  getRouteApi: () => ({
    useSearch: () => ({}),
    useNavigate: () => vi.fn(),
  }),
}))

afterEach(() => vi.restoreAllMocks())

test('a failed redemption query offers retry instead of an empty code list', async () => {
  const user = userEvent.setup()
  vi.spyOn(api, 'get')
    .mockRejectedValueOnce(new Error('Redemptions unavailable'))
    .mockResolvedValueOnce({
      data: { success: true, data: { items: [], total: 0 } },
    })
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  })
  render(
    <QueryClientProvider client={client}>
      <RedemptionsProvider>
        <RedemptionsTable />
      </RedemptionsProvider>
    </QueryClientProvider>
  )

  expect(await screen.findByText('Redemptions unavailable')).toBeVisible()
  expect(screen.queryByText('No Redemption Codes Found')).toBeNull()
  await user.click(screen.getByRole('button', { name: 'Retry' }))
  expect(await screen.findByText('No Redemption Codes Found')).toBeVisible()
})
