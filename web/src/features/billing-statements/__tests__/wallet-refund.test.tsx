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
import { expect, test, vi } from 'vitest'

import { api } from '@/lib/api'

import { BillingDailyPilot } from '../billing-daily-pilot'
import { PlatformWalletRefund } from '../platform-wallet-refund'

const { verify } = vi.hoisted(() => ({ verify: vi.fn() }))
vi.mock('@/features/auth/secure-verification', () => ({
  SecureVerificationDialog: () => null,
  useSecureVerification: () => ({
    requestVerification: verify,
    dialogProps: {},
  }),
}))

test('refreshes daily coverage after refund approval and shows the same refund as already posted on retry', async () => {
  const terms = {
    request_id: 'original-2026-001',
    refund_number: 'FIN-001',
    remaining_base: 60,
    effective_at: Date.parse('2021-10-02T00:05:00+08:00') / 1000,
    request_version: 2,
  }
  const quote = {
    ...terms,
    customer_id: 42,
    previous_base: 100,
    refund_quota: 36,
  }
  const onApproved = vi.fn()
  let changed = false
  const daily = vi.spyOn(api, 'get').mockImplementation(async (url) => ({
    data: {
      success: true,
      data: url.includes('?')
        ? {
            report: {
              days: [
                { date: '2021-10-02', status: changed ? 'stale' : 'ready' },
              ],
              items: [],
              total: { confirmed: 90, refund: 0, records: 1 },
              as_of: terms.effective_at,
              next: false,
              version: changed ? undefined : 'ready-version',
            },
          }
        : { enabled: true },
    },
  }))
  const request = vi
    .spyOn(api, 'post')
    .mockResolvedValueOnce({ data: { success: true, data: quote } })
    .mockImplementationOnce(async () => {
      changed = true
      return { data: { success: true, data: { log_pending: false } } }
    })
    .mockResolvedValueOnce({
      data: { success: true, data: { ...quote, approved_at: 1633105000 } },
    })
  verify.mockResolvedValue({ proof_token: 'wallet-proof' })
  const i18n = createInstance()
  await i18n.init({ lng: 'en', resources: { en: { translation: {} } } })
  render(
    <I18nextProvider i18n={i18n}>
      <QueryClientProvider client={new QueryClient()}>
        <PlatformWalletRefund onApproved={onApproved} />
        <section aria-label='Daily pilot'>
          <BillingDailyPilot />
        </section>
      </QueryClientProvider>
    </I18nextProvider>
  )
  const pilot = within(screen.getByRole('region', { name: 'Daily pilot' }))
  fireEvent.click(await pilot.findByRole('button', { name: 'Filters' }))
  fireEvent.click(pilot.getByRole('button', { name: 'By day' }))
  fireEvent.change(pilot.getByLabelText('Billing date (Beijing time)'), {
    target: { value: '2021-10-02' },
  })
  fireEvent.click(pilot.getByRole('button', { name: 'Query' }))
  expect(
    await pilot.findByText('Net consumption', { selector: 'dt' })
  ).toBeVisible()
  const button = (name: string) => screen.getByRole('button', { name })
  fireEvent.click(button('Wallet refund approval'))
  fireEvent.change(screen.getByLabelText('Original Request ID'), {
    target: { value: terms.request_id },
  })
  fireEvent.change(screen.getByLabelText('Refund number'), {
    target: { value: terms.refund_number.toLowerCase() },
  })
  fireEvent.change(screen.getByLabelText('Remaining base quota'), {
    target: { value: '60' },
  })
  fireEvent.change(screen.getByLabelText('Effective time (Beijing time)'), {
    target: { value: '2021-10-02T00:05:00' },
  })
  fireEvent.click(button('Preview wallet refund'))
  const approve = await screen.findByRole('button', {
    name: 'Approve wallet refund',
  })
  expect(screen.getByText('36')).toBeVisible()
  expect(verify).not.toHaveBeenCalled()
  fireEvent.click(approve)
  await waitFor(() => expect(onApproved).toHaveBeenCalledOnce())
  expect(await pilot.findByText(/2021-10-02.*Data changed/)).toBeVisible()
  expect(
    pilot.queryByText('Net consumption', { selector: 'dt' })
  ).not.toBeInTheDocument()
  expect(pilot.getByRole('button', { name: 'Export' })).toBeDisabled()
  expect(verify).toHaveBeenCalledWith(
    expect.objectContaining({
      scope: 'billing.wallet_refund.approve',
      context: terms,
    })
  )
  expect(request).toHaveBeenNthCalledWith(
    2,
    '/api/reconciliation/transactions/wallet-refund/approve',
    terms,
    expect.objectContaining({
      headers: { 'X-Security-Proof': 'wallet-proof' },
      singleUseAuthorization: true,
    })
  )
  fireEvent.click(button('Preview wallet refund'))
  expect(await screen.findByText('Wallet refund already posted')).toBeVisible()
  expect(
    screen.queryByRole('button', { name: 'Approve wallet refund' })
  ).toBeNull()
  expect(verify).toHaveBeenCalledOnce()
  request.mockRestore()
  daily.mockRestore()
})
