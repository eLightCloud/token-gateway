import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { expect, test, vi } from 'vitest'

import { useSystemConfigStore } from '@/stores/system-config-store'

import { WalletStatsCard } from '../components/wallet-stats-card'

const user = {
  id: 1,
  username: 'alice',
  quota: 0,
  used_quota: 0,
  request_count: 0,
  aff_quota: 0,
  aff_history_quota: 0,
  aff_count: 0,
  group: 'default',
}

test('wallet keeps the exact USD debit and remaining balance for a small request', () => {
  render(<WalletStatsCard user={{ ...user, quota: 4999987, used_quota: 13 }} />)
  expect(screen.getByText('$9.999974')).toBeVisible()
  expect(screen.getByText('$0.000026')).toBeVisible()
})

test('a local currency wallet shows the USD amounts used by the query API', () => {
  const store = useSystemConfigStore.getState()
  const currency = store.config.currency
  try {
    store.setConfig({
      currency: { ...currency, quotaDisplayType: 'CNY', quotaPerUnit: 500000 },
    })
    render(
      <WalletStatsCard
        user={{ ...user, quota: 6250000, used_quota: 40000000 }}
      />
    )
    expect(screen.getByText('$12.5 USD')).toBeVisible()
    expect(screen.getByText('$80 USD')).toBeVisible()
  } finally {
    store.setConfig({ currency })
  }
})

test('a failed wallet query shows retry instead of zero balances', async () => {
  const retry = vi.fn()
  const { rerender } = render(
    <WalletStatsCard user={null} error='Wallet unavailable' onRetry={retry} />
  )

  expect(screen.getByText('Wallet unavailable')).toBeVisible()
  expect(screen.queryByText('Current Balance')).toBeNull()
  await userEvent.click(screen.getByRole('button', { name: 'Retry' }))
  expect(retry).toHaveBeenCalledOnce()

  rerender(<WalletStatsCard user={user} onRetry={retry} />)
  expect(screen.getByText('Current Balance')).toBeVisible()
})
