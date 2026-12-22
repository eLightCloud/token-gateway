import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, expect, test, vi } from 'vitest'

import { api } from '@/lib/api'

import { MarketplaceSourcesDialog } from '../components/marketplace-sources-dialog'

afterEach(() => vi.restoreAllMocks())

test('a failed source load cannot save an empty draft and retry enables editing', async () => {
  const user = userEvent.setup()
  let sourcesUnavailable = true
  vi.spyOn(api, 'get').mockImplementation(async () => {
    if (sourcesUnavailable) throw new Error('Sources unavailable')
    return {
      data: {
        success: true,
        data: [
          { name: 'Official', index_url: 'https://example.com/index.json' },
        ],
      },
    }
  })
  const put = vi.spyOn(api, 'put')
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  })

  render(
    <QueryClientProvider client={client}>
      <MarketplaceSourcesDialog open onOpenChange={() => undefined} />
    </QueryClientProvider>
  )

  expect(await screen.findByText('Sources unavailable')).toBeVisible()
  expect(screen.queryByText('No marketplace sources configured.')).toBeNull()
  expect(screen.getByRole('button', { name: 'Add source' })).toBeDisabled()
  await user.click(screen.getByRole('button', { name: 'Save' }))
  expect(put).not.toHaveBeenCalled()

  sourcesUnavailable = false
  await user.click(screen.getByRole('button', { name: 'Retry' }))
  expect(await screen.findByDisplayValue('Official')).toBeEnabled()
  expect(screen.getByRole('button', { name: 'Save' })).toBeEnabled()
})
