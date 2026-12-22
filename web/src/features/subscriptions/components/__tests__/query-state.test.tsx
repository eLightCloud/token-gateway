import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, expect, test, vi } from 'vitest'

import { api } from '@/lib/api'

import { SubscriptionsProvider } from '../subscriptions-provider'
import { SubscriptionsTable } from '../subscriptions-table'

afterEach(() => vi.restoreAllMocks())

test('a failed plan query offers retry instead of an empty plan list', async () => {
  const user = userEvent.setup()
  let planAttempts = 0
  vi.spyOn(api, 'get').mockImplementation(async (url) => {
    if (url !== '/api/subscription/admin/plans') {
      return { data: { success: true, data: [] } }
    }
    planAttempts += 1
    if (planAttempts === 1) throw new Error('Plans unavailable')
    return { data: { success: true, data: [] } }
  })
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  })
  render(
    <QueryClientProvider client={client}>
      <SubscriptionsProvider>
        <SubscriptionsTable />
      </SubscriptionsProvider>
    </QueryClientProvider>
  )

  expect(await screen.findByText('Plans unavailable')).toBeVisible()
  expect(screen.queryByText('No subscription plans yet')).toBeNull()
  await user.click(screen.getByRole('button', { name: 'Retry' }))
  expect(await screen.findByText('No subscription plans yet')).toBeVisible()
})
