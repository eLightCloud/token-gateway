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
import { afterEach, expect, test, vi } from 'vitest'

import { api } from '@/lib/api'
import { Route } from '@/routes/_authenticated/chat2link'
import { useAuthStore } from '@/stores/auth-store'

const resolveChatUrl = vi.hoisted(() => vi.fn())

vi.mock('@/features/chat/lib/chat-links', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@/features/chat/lib/chat-links')>()),
  resolveChatUrl,
}))

afterEach(() => {
  localStorage.clear()
  useAuthStore.getState().auth.reset()
  vi.restoreAllMocks()
  resolveChatUrl.mockReset()
})

async function renderChat2Link() {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false }, mutations: { retry: false } },
  })
  const root = createRootRoute()
  const chat = createRoute({
    getParentRoute: () => root,
    path: '/chat2link',
    component: Route.options.component,
  })
  const router = createRouter({
    routeTree: root.addChildren([chat]),
    history: createMemoryHistory({ initialEntries: ['/chat2link'] }),
  })
  await router.load()
  render(
    <QueryClientProvider client={client}>
      <RouterProvider router={router} />
    </QueryClientProvider>
  )
}

test('a missing Web preset shows an error and dashboard navigation instead of a spinner', async () => {
  vi.spyOn(api, 'get').mockResolvedValue({
    data: {
      success: true,
      data: { chats: [{ Terminal: 'custom-protocol://open' }] },
    },
  })
  await renderChat2Link()

  expect(await screen.findByText('No available Web chat links')).toBeVisible()
  expect(
    screen.getByRole('button', { name: 'Return to dashboard' })
  ).toHaveAttribute('href', '/dashboard')
  expect(document.querySelector('.animate-spin')).not.toBeInTheDocument()
})

test('an empty resolved chat URL shows an error without exposing the API key', async () => {
  useAuthStore.getState().auth.setUser({ id: 7, username: 'alice', role: 1 })
  resolveChatUrl.mockReturnValue('')
  vi.spyOn(api, 'get').mockImplementation(async (url) => {
    if (url === '/api/status') {
      return {
        data: {
          success: true,
          data: { chats: [{ Web: 'https://chat.example/?key={key}' }] },
        },
      }
    }
    return {
      data: {
        success: true,
        data: { items: [{ id: 7, status: 1 }] },
      },
    }
  })
  vi.spyOn(api, 'post').mockResolvedValue({
    data: { success: true, data: { key: 'secret-chat-key' } },
  })
  await renderChat2Link()

  expect(await screen.findByText('Unable to open chat')).toBeVisible()
  expect(
    screen.getByText(
      'Unable to generate chat link. Please contact your administrator.'
    )
  ).toBeVisible()
  expect(
    screen.getByRole('button', { name: 'Return to dashboard' })
  ).toHaveAttribute('href', '/dashboard')
  expect(screen.queryByText(/secret-chat-key/)).not.toBeInTheDocument()
  expect(document.querySelector('.animate-spin')).not.toBeInTheDocument()
})
