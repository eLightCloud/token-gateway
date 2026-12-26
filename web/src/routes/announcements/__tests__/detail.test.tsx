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
import {
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
  RouterProvider,
} from '@tanstack/react-router'
import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, expect, test, vi } from 'vitest'

import { api } from '@/lib/api'

import { Route } from '../$id'

vi.mock('@/components/layout/components/public-header', () => ({
  PublicHeader: () => <header>Public header</header>,
}))
vi.mock('@/components/announcements/announcement-detail-content', () => ({
  AnnouncementDetailContent: (props: {
    announcement: { summary?: string; content?: string }
    showSummary?: boolean
  }) => (
    <>
      {props.showSummary !== false && props.announcement.summary && (
        <p>{props.announcement.summary}</p>
      )}
      <p>{props.announcement.content}</p>
    </>
  ),
  AnnouncementTypeBadge: () => <span>Announcement</span>,
}))

afterEach(() => {
  localStorage.clear()
  vi.restoreAllMocks()
})

async function renderAnnouncement() {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  })
  const root = createRootRoute()
  const announcement = createRoute({
    getParentRoute: () => root,
    path: '/announcements/$id',
    component: Route.options.component,
  })
  const router = createRouter({
    routeTree: root.addChildren([announcement]),
    history: createMemoryHistory({
      initialEntries: ['/announcements/id:42'],
    }),
  })
  await router.load()
  render(
    <QueryClientProvider client={client}>
      <RouterProvider router={router} />
    </QueryClientProvider>
  )
}

test('an announcement status failure offers retry and does not claim expiration', async () => {
  vi.spyOn(api, 'get')
    .mockRejectedValueOnce(new Error('network unavailable'))
    .mockResolvedValueOnce({
      data: {
        success: true,
        data: {
          announcements_enabled: true,
          announcements: [
            { id: 42, title: 'Update', content: 'Service restored' },
          ],
        },
      },
    })
  await renderAnnouncement()

  expect(await screen.findByText('Failed to load')).toBeVisible()
  expect(
    screen.queryByText('This announcement is unavailable or has expired.')
  ).not.toBeInTheDocument()
  await userEvent.click(screen.getByRole('button', { name: 'Retry' }))
  expect(await screen.findByText('Service restored')).toBeVisible()
})

test('an announcement without a title uses its summary and omits redundant home navigation', async () => {
  vi.spyOn(api, 'get').mockResolvedValue({
    data: {
      success: true,
      data: {
        announcements_enabled: true,
        announcements: [
          {
            id: 42,
            summary: 'GPT-5.6 API pricing update',
            content: 'Input and output pricing has changed.',
          },
        ],
      },
    },
  })
  await renderAnnouncement()

  expect(
    await screen.findByRole('heading', {
      level: 1,
      name: 'GPT-5.6 API pricing update',
    })
  ).toBeVisible()
  expect(screen.getAllByText('GPT-5.6 API pricing update')).toHaveLength(1)
  expect(screen.queryByRole('link', { name: /Home/ })).not.toBeInTheDocument()
})

test('an expired announcement stays an unavailable state without retry', async () => {
  vi.spyOn(api, 'get').mockResolvedValue({
    data: {
      success: true,
      data: {
        announcements_enabled: true,
        announcements: [
          {
            id: 42,
            content: 'Old announcement',
            expiresAt: '2020-01-01T00:00:00Z',
          },
        ],
      },
    },
  })
  await renderAnnouncement()

  expect(
    await screen.findByText('This announcement is unavailable or has expired.')
  ).toBeVisible()
  expect(screen.queryByText('Failed to load')).not.toBeInTheDocument()
  expect(
    screen.queryByRole('button', { name: 'Retry' })
  ).not.toBeInTheDocument()
})
