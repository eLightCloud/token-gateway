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
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { expect, test, vi, afterEach, beforeEach } from 'vitest'

import { ModelAnnouncement } from '@/components/announcements/product-updates'
import { STATUS_QUERY_KEY } from '@/lib/status-query'
import { useNotificationStore } from '@/stores/notification-store'

import { NotificationPopover } from '../notification-popover'

beforeEach(() => {
  Object.defineProperty(Element.prototype, 'getAnimations', {
    configurable: true,
    value: vi.fn(() => []),
  })
})

afterEach(() => {
  Reflect.deleteProperty(Element.prototype, 'getAnimations')
  useNotificationStore.setState({
    readAnnouncementKeys: [],
    lastReadNotice: '',
  })
  vi.restoreAllMocks()
})

test('announcement feed renders each update and closes without marking updates read', async () => {
  const user = userEvent.setup()
  const onOpenChange = vi.fn()

  render(
    <NotificationPopover
      open
      onOpenChange={onOpenChange}
      unreadCount={2}
      notice=''
      announcements={[
        {
          id: 1,
          type: 'success',
          content: 'Maintenance complete',
          publishDate: new Date().toISOString(),
        },
        {
          id: 2,
          type: 'info',
          content: 'New models available',
          extra: 'Review the model catalog for details.',
          publishDate: new Date(Date.now() - 86400000).toISOString(),
        },
      ]}
      loading={false}
    />
  )

  expect(
    await screen.findByRole('heading', { name: 'Platform announcements' })
  ).toBeVisible()
  expect(screen.queryByRole('tab')).toBeNull()
  expect(screen.getAllByRole('article')).toHaveLength(2)
  expect(screen.getByText('Maintenance complete')).toBeVisible()
  expect(screen.getByText('New models available')).toBeVisible()
  expect(
    screen.getByRole('link', { name: /Maintenance complete/ })
  ).toHaveAttribute('href', '/announcements/id%3A1')
  expect(
    screen.getByRole('link', { name: /New models available/ })
  ).toHaveAttribute('href', '/announcements/id%3A2')

  await user.click(screen.getByRole('button', { name: 'Close' }))
  expect(onOpenChange).toHaveBeenCalledWith(false)
  expect(useNotificationStore.getState().readAnnouncementKeys).toEqual([])
})

test('empty announcement feed keeps a clear empty state and close action', async () => {
  render(
    <NotificationPopover
      open
      onOpenChange={vi.fn()}
      unreadCount={0}
      notice=''
      announcements={[]}
      loading={false}
    />
  )

  expect(await screen.findByText('No system announcements')).toBeVisible()
  expect(screen.getByRole('button', { name: 'Close' })).toBeEnabled()
})

test('keeps an active alert first, merges duplicate notices and searches older translations', async () => {
  const user = userEvent.setup()
  render(
    <NotificationPopover
      open
      onOpenChange={vi.fn()}
      loading={false}
      unreadCount={2}
      notice=' New endpoint '
      announcements={[
        { id: 11, content: 'New endpoint' },
        {
          id: 12,
          content: '旧版',
          titleEn: 'Legacy API',
          contentEn: 'Earlier release',
          publishDate: '2020-01-01',
        },
        {
          id: 13,
          content: '维护',
          contentEn: 'Maintenance window',
          type: 'warning',
          publishDate: '2020-01-02',
        },
      ]}
    />
  )
  const rows = await screen.findAllByRole('article')
  expect(rows).toHaveLength(2)
  expect(rows[0]).toHaveTextContent('Maintenance window')
  expect(screen.queryByText('Legacy API')).toBeNull()
  await user.click(screen.getByRole('button', { name: 'Mark all as read' }))
  expect(useNotificationStore.getState().readAnnouncementKeys).toEqual([
    'id:13',
    'id:11',
  ])
  await user.click(
    screen.getByRole('button', { name: 'View all announcements' })
  )
  await user.type(await screen.findByRole('searchbox'), '旧版')
  await user.click(await screen.findByRole('link', { name: 'Legacy API' }))
  expect(await screen.findByText('Earlier release')).toBeVisible()
  expect(useNotificationStore.getState().isAnnouncementRead('id:12')).toBe(true)
})

test('reads an independent notice separately from the publication list', async () => {
  const user = userEvent.setup()
  render(
    <NotificationPopover
      open
      onOpenChange={vi.fn()}
      loading={false}
      unreadCount={1}
      notice='Independent notice'
      announcements={[]}
    />
  )
  await user.click(
    await screen.findByRole('button', { name: 'Independent notice' })
  )
  expect(useNotificationStore.getState().lastReadNotice).toBe(
    'Independent notice'
  )
  expect(useNotificationStore.getState().readAnnouncementKeys).toEqual([])
})

test('older notices are still searchable without promoting them as new', async () => {
  const user = userEvent.setup()
  render(
    <NotificationPopover
      open
      onOpenChange={vi.fn()}
      loading={false}
      unreadCount={0}
      notice='Past event'
      announcements={[{ content: 'Past event', publishDate: '2020-01-01' }]}
    />
  )
  expect(await screen.findByText('No new announcements')).toBeVisible()
  expect(screen.queryByText('Past event')).toBeNull()
  await user.click(
    screen.getByRole('button', { name: 'View all announcements' })
  )
  expect(await screen.findByRole('link', { name: 'Past event' })).toBeVisible()
})
test('a partial outage keeps the available notice visible', async () => {
  render(
    <NotificationPopover
      open
      onOpenChange={vi.fn()}
      failed
      loading={false}
      unreadCount={1}
      notice='Still available'
      announcements={[]}
    />
  )
  expect(
    await screen.findByText('Some announcements could not be loaded.')
  ).toBeVisible()
  expect(screen.getByRole('button', { name: 'Still available' })).toBeVisible()
})

test('model details only surface active, important notices for that exact model', async () => {
  const client = new QueryClient()
  client.setQueryData(STATUS_QUERY_KEY, {
    announcements_enabled: true,
    announcements: [
      {
        id: 32,
        modelId: 'team/code-pro',
        type: 'warning',
        content: 'Other product',
      },
      {
        id: 33,
        modelId: 'team/code',
        type: 'warning',
        expiresAt: '2020-01-10',
        content: 'Expired maintenance',
      },
      {
        id: 34,
        modelId: 'team/code',
        pinned: true,
        content: 'Current maintenance',
      },
    ],
  })
  render(
    <QueryClientProvider client={client}>
      <ModelAnnouncement name='team/code' />
    </QueryClientProvider>
  )
  expect(screen.getByText('Current maintenance')).toBeVisible()
  expect(screen.queryByText('Other product')).toBeNull()
  expect(screen.queryByText('Expired maintenance')).toBeNull()
  await userEvent.click(
    screen.getByRole('button', { name: 'Read announcement' })
  )
  expect(await screen.findByRole('dialog')).toHaveTextContent(
    'Current maintenance'
  )
})
