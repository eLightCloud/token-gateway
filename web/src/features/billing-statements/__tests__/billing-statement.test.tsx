import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import {
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from '@testing-library/react'
import { createInstance } from 'i18next'
import { I18nextProvider } from 'react-i18next'
import { afterEach, expect, test, vi } from 'vitest'

import { downloadBillingReport } from '@/features/billing-export/download'
import { api } from '@/lib/api'
import { useAuthStore } from '@/stores/auth-store'

import { BillingStatement } from '../billing-statement'

vi.mock('@/features/billing-export/download', async (load) => ({
  ...(await load<typeof import('@/features/billing-export/download')>()),
  downloadBillingReport: vi.fn(),
}))

afterEach(() => {
  useAuthStore.getState().auth.reset()
  vi.restoreAllMocks()
})

test.each(['agent', 'platform'] as const)(
  '%s shows the finance refund beside its original request and exports the previewed version',
  async (view) => {
    useAuthStore.getState().auth.setUser({
      id: 3,
      username: view,
      role: view === 'platform' ? 100 : 1,
    })
    vi.spyOn(api, 'get').mockResolvedValue({
      data: {
        success: true,
        data: {
          as_of: 1791068400,
          recorded_until: 1791068400,
          version: 'fixture-version',
          logging_enabled: true,
          totals: { confirmed: 90, refund: 36, net: 54 },
          items: [
            {
              at: 1790985600,
              request_id: 'original',
              refund_number: 'FIN-01',
              kind: 'refund',
              quota: -36,
              wallet_delta: 36,
            },
          ],
        },
      },
    })
    const i18n = createInstance()
    await i18n.init({ lng: 'en', resources: { en: { translation: {} } } })
    render(
      <I18nextProvider i18n={i18n}>
        <QueryClientProvider client={new QueryClient()}>
          <BillingStatement
            view={view}
            initial={{
              start: '2026-10-01',
              end: '2026-10-03',
              request: 'original',
            }}
          />
        </QueryClientProvider>
      </I18nextProvider>
    )
    const refund = await screen.findByRole('row', { name: /FIN-01/ })
    expect(within(refund).getByText('original')).toBeVisible()
    expect(
      within(refund).getByText('Platform approved wallet refund')
    ).toBeVisible()
    if (view === 'platform') {
      expect(
        screen.getByRole('columnheader', { name: 'Wallet movement amount' })
      ).toBeVisible()
      expect(within(refund).getByText('$0.000072')).toBeVisible()
    } else {
      expect(
        screen.queryByRole('columnheader', { name: 'Wallet movement amount' })
      ).not.toBeInTheDocument()
    }
    fireEvent.click(screen.getByRole('button', { name: /^Export$/ }))
    fireEvent.click(screen.getByRole('button', { name: 'Start export' }))
    await waitFor(() =>
      expect(downloadBillingReport).toHaveBeenCalledWith(
        expect.stringContaining(
          'request_id=original&as_of=1791068400&version=fixture-version'
        ),
        expect.any(AbortSignal),
        undefined
      )
    )
  }
)

test('statement errors retry and the shared cursor pager preserves page ownership', async () => {
  useAuthStore.getState().auth.setUser({ id: 3, username: 'alice', role: 1 })
  let attempts = 0
  const get = vi.spyOn(api, 'get').mockImplementation(async () => {
    attempts += 1
    if (attempts === 1) {
      return { data: { success: false, message: 'Statement unavailable' } }
    }
    return {
      data: {
        success: true,
        data: {
          as_of: 1791068400,
          recorded_until: 1791068400,
          logging_enabled: true,
          totals: { confirmed: 0, refund: 0, net: 0 },
          items: [],
          next: attempts === 2,
        },
      },
    }
  })
  const i18n = createInstance()
  await i18n.init({ lng: 'en', resources: { en: { translation: {} } } })
  render(
    <I18nextProvider i18n={i18n}>
      <QueryClientProvider
        client={
          new QueryClient({ defaultOptions: { queries: { retry: false } } })
        }
      >
        <BillingStatement
          view='self'
          initial={{ start: '2026-10-01', end: '2026-10-03' }}
        />
      </QueryClientProvider>
    </I18nextProvider>
  )

  expect(await screen.findByText('Statement unavailable')).toBeVisible()
  fireEvent.click(screen.getByRole('button', { name: 'Retry' }))
  const next = await screen.findByRole('button', { name: 'Next page' })
  await waitFor(() => expect(next).toBeEnabled())
  expect(screen.getByRole('button', { name: 'Previous page' })).toBeDisabled()
  fireEvent.click(next)
  await waitFor(() =>
    expect(get).toHaveBeenLastCalledWith(
      expect.stringContaining('page=2'),
      expect.any(Object)
    )
  )
  await waitFor(() =>
    expect(screen.getByRole('button', { name: 'Previous page' })).toBeEnabled()
  )
  expect(screen.getByRole('button', { name: 'Next page' })).toBeDisabled()
})
