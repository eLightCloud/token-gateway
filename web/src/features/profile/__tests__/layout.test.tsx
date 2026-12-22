import { render, screen } from '@testing-library/react'
import { expect, test } from 'vitest'

import { ProfileHeader } from '../components/profile-header'
import type { UserProfile } from '../types'

const profile: UserProfile = {
  id: 1,
  username: 'alice',
  display_name: 'Alice',
  role: 1,
  group: 'default',
  quota: 1000000,
  used_quota: 0,
  request_count: 0,
  status: 1,
  aff_count: 0,
  aff_quota: 0,
  aff_history_quota: 0,
  created_time: 0,
}

test('the account card uses a section heading below the shared page title', () => {
  render(<ProfileHeader profile={profile} loading={false} />)

  expect(screen.getByRole('heading', { level: 2, name: 'Alice' })).toBeVisible()
  expect(screen.queryByRole('heading', { level: 1 })).toBeNull()
})
