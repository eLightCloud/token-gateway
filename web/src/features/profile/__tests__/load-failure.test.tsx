import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, expect, test, vi } from 'vitest'

import { api } from '@/lib/api'
import { useAuthStore } from '@/stores/auth-store'

import { Profile } from '..'

const profile = {
  id: 1,
  username: 'alice',
  display_name: 'Alice',
  role: 1,
  group: 'default',
  quota: 100,
  used_quota: 0,
  request_count: 0,
  status: 1,
  aff_count: 0,
  aff_quota: 0,
  aff_history_quota: 0,
  created_time: 0,
}

afterEach(() => {
  useAuthStore.getState().auth.reset()
  vi.restoreAllMocks()
})

test('an initial profile failure hides editable defaults and retry restores settings', async () => {
  const user = userEvent.setup()
  let profileAttempts = 0
  let profileUnavailable = true
  vi.spyOn(api, 'get').mockImplementation(async (url) => {
    if (url === '/api/user/self') {
      profileAttempts += 1
      if (profileUnavailable) throw new Error('Profile unavailable')
      return { data: { success: true, data: profile } }
    }
    return { data: { success: true, data: {} } }
  })
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  })
  render(
    <QueryClientProvider client={client}>
      <Profile />
    </QueryClientProvider>
  )

  expect(await screen.findByText('Profile unavailable')).toBeVisible()
  expect(screen.queryByText('Settings & Preferences')).toBeNull()
  const failedAttempts = profileAttempts
  profileUnavailable = false
  await user.click(screen.getByRole('button', { name: 'Retry' }))
  expect(await screen.findByText('Settings & Preferences')).toBeVisible()
  expect(profileAttempts).toBeGreaterThan(failedAttempts)
})
