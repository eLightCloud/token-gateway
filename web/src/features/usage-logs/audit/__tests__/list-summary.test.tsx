import { render, screen } from '@testing-library/react'
import { expect, it } from 'vitest'

import type { AuditLog } from '../api'
import { AuditListSummary } from '../components/audit-list-summary'

const entry: AuditLog = {
  event_id: 'event-1',
  user_id: 1,
  username: 'alice',
  actor_role: 1,
  created_at: 0,
  category: 'security',
  action: 'token.create',
  token_ref: 'token',
  ip: '127.0.0.1',
  user_agent: 'browser',
  method: 'POST',
  route: '/api/token',
  status: 200,
  success: true,
  request_id: 'request-1',
  content: '',
  other: null,
}

it('separates the server total from current-page audit outcomes', () => {
  render(
    <AuditListSummary
      rows={[
        entry,
        { ...entry, event_id: 'event-2', success: false, status: 403 },
      ]}
      total={31}
    />
  )

  expect(screen.getByText('31')).toBeVisible()
  const page = screen.getByRole('group', { name: 'On this page' })
  expect(page).toHaveTextContent('On this page 2')
  expect(page).toHaveTextContent('Success 1')
  expect(page).toHaveTextContent('Failed 1')
})
