/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/
import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { expect, test, vi, afterEach, beforeEach } from 'vitest'

import { NotificationPopover } from '../notification-popover'

beforeEach(() => {
  Object.defineProperty(Element.prototype, 'getAnimations', {
    configurable: true,
    value: vi.fn(() => []),
  })
})

afterEach(() => {
  Reflect.deleteProperty(Element.prototype, 'getAnimations')
  vi.restoreAllMocks()
})

test('announcement timeline renders each update and closes from the footer', async () => {
  const user = userEvent.setup()
  const onOpenChange = vi.fn()

  render(
    <NotificationPopover
      open
      onOpenChange={onOpenChange}
      unreadCount={2}
      activeTab='announcements'
      onTabChange={vi.fn()}
      notice=''
      announcements={[
        {
          id: 1,
          type: 'success',
          content: 'Maintenance complete',
          publishDate: '2026-12-16T08:00:00Z',
        },
        {
          id: 2,
          type: 'info',
          content: 'New models available',
          extra: 'Review the model catalog for details.',
          publishDate: '2026-12-15T08:00:00Z',
        },
      ]}
      loading={false}
    />
  )

  expect(
    await screen.findByRole('heading', { name: 'System Announcements' })
  ).toBeVisible()
  expect(screen.getAllByRole('article')).toHaveLength(2)
  expect(screen.getByText('Maintenance complete')).toBeVisible()
  expect(screen.getByText('New models available')).toBeVisible()

  await user.click(screen.getByRole('button', { name: 'Close' }))
  expect(onOpenChange).toHaveBeenCalledWith(false)
})

test('empty announcement timeline keeps a clear empty state and close action', async () => {
  render(
    <NotificationPopover
      open
      onOpenChange={vi.fn()}
      unreadCount={0}
      activeTab='announcements'
      onTabChange={vi.fn()}
      notice=''
      announcements={[]}
      loading={false}
    />
  )

  expect(await screen.findByText('No system announcements')).toBeVisible()
  expect(screen.getByRole('button', { name: 'Close' })).toBeEnabled()
})
