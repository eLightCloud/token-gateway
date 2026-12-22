import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { expect, test, vi } from 'vitest'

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
