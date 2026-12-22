import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, beforeEach, expect, test } from 'vitest'

import type { Publication } from '@/lib/publications'
import { STATUS_QUERY_KEY } from '@/lib/status-query'
import { useNotificationStore } from '@/stores/notification-store'

import { AnnouncementSpotlight } from '../announcement-spotlight'

beforeEach(() => {
  window.localStorage.clear()
  window.sessionStorage.clear()
  useNotificationStore.setState({
    readAnnouncementKeys: [],
    shownReminderKeys: [],
  })
})

afterEach(() => {
  window.localStorage.clear()
  window.sessionStorage.clear()
  useNotificationStore.setState({
    readAnnouncementKeys: [],
    shownReminderKeys: [],
  })
})

function renderSpotlight(items: Publication[]) {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  })
  client.setQueryData(STATUS_QUERY_KEY, {
    announcements_enabled: true,
    announcements: items,
  })
  return render(
    <QueryClientProvider client={client}>
      <AnnouncementSpotlight />
    </QueryClientProvider>
  )
}

test('ordinary announcements appear before any click and dismissing one reveals the next', async () => {
  const user = userEvent.setup()
  renderSpotlight([
    {
      id: 41,
      title: 'Maintenance window',
      summary: 'Routing will be read-only for five minutes.',
      content: 'Full maintenance details',
      type: 'warning',
      publishDate: '2026-12-20T10:00:00Z',
    },
    { id: 42, title: 'New model available', content: 'Model details' },
  ])

  const spotlight = screen.getByRole('alert', { name: 'Latest announcement' })
  expect(spotlight).toHaveTextContent('Maintenance window')
  expect(spotlight).toHaveTextContent(
    'Routing will be read-only for five minutes.'
  )
  expect(screen.getByRole('link', { name: 'View details' })).toHaveAttribute(
    'href',
    '/announcements/id%3A41'
  )
  expect(
    screen.getByRole('link', { name: 'View all 2 announcements' })
  ).toHaveAttribute('href', '#announcements')
  expect(screen.queryByRole('dialog')).toBeNull()

  await user.click(screen.getByRole('button', { name: 'Dismiss announcement' }))
  expect(
    screen.getByRole('alert', { name: 'Latest announcement' })
  ).toHaveTextContent('New model available')

  await user.click(screen.getByRole('button', { name: 'Dismiss announcement' }))
  expect(
    screen.queryByRole('alert', { name: 'Latest announcement' })
  ).toBeNull()
})

test('dashboard opens a popup announcement automatically and supports Escape', async ({
  onTestFinished,
}) => {
  Object.defineProperty(Element.prototype, 'getAnimations', {
    configurable: true,
    value: () => [],
  })
  onTestFinished(() => {
    Reflect.deleteProperty(Element.prototype, 'getAnimations')
  })
  const user = userEvent.setup()
  renderSpotlight([
    {
      id: 51,
      title: 'Urgent maintenance',
      content: 'Upgrade your client before Friday.',
      popup: true,
    },
  ])

  expect(
    await screen.findByRole('dialog', { name: 'Urgent maintenance' })
  ).toHaveTextContent('Upgrade your client before Friday.')
  await user.keyboard('{Escape}')
  await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull())
  expect(useNotificationStore.getState().readAnnouncementKeys).toEqual([])
})

test('automatic reminder history is session-scoped while read history stays persistent', async () => {
  window.localStorage.setItem(
    'notification-storage',
    JSON.stringify({
      state: {
        readAnnouncementKeys: ['id:read'],
        shownReminderKeys: ['id:old-session'],
      },
      version: 0,
    })
  )

  await useNotificationStore.persist.rehydrate()
  expect(useNotificationStore.getState().readAnnouncementKeys).toEqual([
    'id:read',
  ])
  expect(useNotificationStore.getState().shownReminderKeys).toEqual([])

  useNotificationStore.getState().markReminderShown('id:new-session')
  const saved = JSON.parse(
    window.localStorage.getItem('notification-storage') || '{}'
  ) as { state?: Record<string, unknown> }
  expect(saved.state?.readAnnouncementKeys).toEqual(['id:read'])
  expect(saved.state?.shownReminderKeys).toBeUndefined()
  expect(
    JSON.parse(window.sessionStorage.getItem('notification-reminders') || '[]')
  ).toEqual(['id:new-session'])
})
