import { render, screen } from '@testing-library/react'
import { expect, test } from 'vitest'

import { USER_STATUS } from '../../constants'
import { UserListSummary } from '../user-list-summary'

test('separates the filtered total from visible users and counts deleted accounts only once', () => {
  const active = {
    id: 1,
    username: 'alice',
    display_name: 'Alice',
    group: 'default',
    role: 1,
    status: USER_STATUS.ENABLED,
    quota: 0,
    used_quota: 0,
    request_count: 0,
  }
  const rows = [
    active,
    { ...active, id: 2, DeletedAt: '2026-01-01' },
    { ...active, id: 3, status: USER_STATUS.DISABLED },
  ]
  const { rerender } = render(<UserListSummary rows={rows} total={48} />)
  expect(screen.getByText('48')).toBeVisible()
  const page = screen.getByRole('group', { name: 'On this page' })
  expect(page).toHaveTextContent('On this page 3')
  expect(page).toHaveTextContent('Enabled 1')
  expect(page).toHaveTextContent('Disabled 1')
  expect(page).toHaveTextContent('Deleted 1')
  rerender(<UserListSummary rows={rows} total={48} pending />)
  expect(screen.queryByText('48')).toBeNull()
  expect(page).not.toBeInTheDocument()
})
