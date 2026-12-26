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
import { render, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import i18next from 'i18next'
import { afterEach, beforeEach, expect, it, onTestFinished, vi } from 'vitest'

import { TooltipProvider } from '@/components/ui/tooltip'
import { api } from '@/lib/api'
import { Route as UsersRoute } from '@/routes/_authenticated/users/index'
import { useAuthStore } from '@/stores/auth-store'

import { UsersProvider } from '../users-provider'
import { UsersTable } from '../users-table'

const clients: QueryClient[] = []
const premiumSearchUrl =
  '/api/user/search?keyword=&group=premium&p=1&page_size=20'

beforeEach(() => {
  vi.spyOn(window, 'scrollTo').mockImplementation(() => {})
  localStorage.clear()
  useAuthStore.getState().auth.setUser({ id: 1, username: 'admin', role: 100 })
})

afterEach(() => {
  clients.splice(0).forEach((client) => client.clear())
  localStorage.clear()
  useAuthStore.getState().auth.reset()
})

async function renderUsers(initialEntry = '/users/') {
  const get = vi.spyOn(api, 'get').mockImplementation(async (url) => {
    if (url === '/api/group/') {
      return { data: { success: true, data: ['default', 'image', 'premium'] } }
    }
    if (url.startsWith('/api/admin/organizations?')) {
      const page = Number(new URL(url, location.origin).searchParams.get('p'))
      const items =
        page === 1
          ? Array.from({ length: 100 }, (_, index) => ({
              id: index + 1,
              name: index === 0 ? 'Northwind' : `Studio ${index}`,
            }))
          : [{ id: 101, name: 'Northwind' }]
      return {
        data: {
          success: true,
          data: { items, total: 101, page, page_size: 100 },
        },
      }
    }
    return {
      data: {
        success: true,
        data: {
          items: [
            {
              id: 2,
              username: 'premium-user',
              display_name: '',
              role: 1,
              status: 1,
              quota: 0,
              used_quota: 0,
              request_count: 0,
              group: 'premium',
            },
          ],
          total: 1,
        },
      },
    }
  })
  const root = createRootRoute()
  const auth = createRoute({ getParentRoute: () => root, id: '_authenticated' })
  const users = createRoute({
    getParentRoute: () => auth,
    path: 'users/',
    validateSearch: UsersRoute.options.validateSearch,
    component: () => (
      <TooltipProvider>
        <UsersProvider>
          <UsersTable />
        </UsersProvider>
      </TooltipProvider>
    ),
  })
  const router = createRouter({
    routeTree: root.addChildren([auth.addChildren([users])]),
    history: createMemoryHistory({ initialEntries: [initialEntry] }),
  })
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  })
  clients.push(client)
  await router.load()
  render(
    <QueryClientProvider client={client}>
      <RouterProvider router={router} />
    </QueryClientProvider>
  )
  await screen.findByText('premium-user')
  return { get, router }
}

// The User Group column header is a sort menu with the same name; the
// filter chip is the one that opens a dialog.
function getGroupFilterTrigger() {
  const trigger = screen
    .getAllByRole('button', { name: /^User Group/ })
    .find((button) => button.getAttribute('aria-haspopup') === 'dialog')
  expect(trigger).toBeDefined()
  return trigger as HTMLElement
}

it('searches only the selected user group and lists all users again after the filter is cleared', async () => {
  const user = userEvent.setup()
  const { get, router } = await renderUsers()
  expect(get).toHaveBeenCalledWith('/api/user/', {
    params: { p: 1, page_size: 20 },
  })

  await user.click(getGroupFilterTrigger())
  await user.click(await screen.findByRole('option', { name: /^premium/ }))

  await waitFor(() => expect(get).toHaveBeenLastCalledWith(premiumSearchUrl))
  expect(router.state.location.search).toMatchObject({ group: ['premium'] })
  expect(getGroupFilterTrigger()).toHaveTextContent('premium')

  await user.click(screen.getByRole('option', { name: 'Clear filters' }))

  await waitFor(() =>
    expect(get).toHaveBeenLastCalledWith('/api/user/', {
      params: { p: 1, page_size: 20 },
    })
  )
  expect(router.state.location.search).not.toHaveProperty('group')
})

it('shows and searches a user group named like a translated unit key verbatim', async () => {
  i18next.addResourceBundle('en', 'translation', { image: '张' }, true, true)
  onTestFinished(() => {
    i18next.removeResourceBundle('en', 'translation')
    i18next.addResourceBundle('en', 'translation', {})
  })
  const user = userEvent.setup()
  const { get } = await renderUsers()

  await user.click(getGroupFilterTrigger())
  const option = await screen.findByRole('option', { name: /^image/ })
  expect(within(option).getByTitle('image')).toHaveTextContent('image')
  await user.click(option)

  await waitFor(() =>
    expect(get).toHaveBeenLastCalledWith(
      '/api/user/search?keyword=&group=image&p=1&page_size=20'
    )
  )
  expect(getGroupFilterTrigger()).toHaveTextContent('image')
  expect(screen.queryByText('张')).not.toBeInTheDocument()
})

it('restores the user group filter from the page URL on load', async () => {
  const { get } = await renderUsers('/users/?group=%5B%22premium%22%5D')

  expect(get).toHaveBeenCalledWith(premiumSearchUrl)
  expect(get).not.toHaveBeenCalledWith('/api/user/', expect.anything())
  expect(getGroupFilterTrigger()).toHaveTextContent('premium')
})

it('finds a same-name organization on the second page and filters users by its ID', async () => {
  const user = userEvent.setup()
  const { get, router } = await renderUsers()
  const filter = screen.getByRole('button', { name: 'Current organization' })
  await user.click(filter)
  await user.type(
    screen.getByPlaceholderText('Current organization'),
    'Northwind'
  )
  expect(
    await screen.findByRole('option', { name: 'Northwind #1' })
  ).toBeVisible()
  expect(screen.queryByRole('option', { name: 'Studio 1' })).toBeNull()
  await user.click(screen.getByRole('option', { name: 'Northwind #101' }))
  await waitFor(() =>
    expect(get).toHaveBeenLastCalledWith('/api/user/search', {
      params: expect.objectContaining({ organization_id: '101' }),
    })
  )
  expect(router.state.location.search).toMatchObject({
    organization_id: ['101'],
  })
  expect(filter).toHaveTextContent('Northwind #101')
})

it('replaces an unknown organization with unassigned users and clears the filter', async () => {
  const user = userEvent.setup()
  const { get, router } = await renderUsers(
    '/users/?organization_id=%5B%22404%22%5D'
  )
  const filter = screen.getByRole('button', { name: /^Current organization/ })
  expect(filter).toHaveTextContent('Organization #404')
  await user.click(filter)
  await user.click(
    await screen.findByRole('option', { name: 'No organization' })
  )
  await waitFor(() =>
    expect(get).toHaveBeenLastCalledWith('/api/user/search', {
      params: expect.objectContaining({ organization_id: '0' }),
    })
  )
  expect(router.state.location.search).toMatchObject({ organization_id: ['0'] })
  await user.click(screen.getByRole('option', { name: 'Clear filters' }))
  await waitFor(() =>
    expect(get).toHaveBeenLastCalledWith('/api/user/', {
      params: { p: 1, page_size: 20 },
    })
  )
  expect(router.state.location.search).not.toHaveProperty('organization_id')
})

it('exports from page one with the applied filters and balance sort', async () => {
  const user = userEvent.setup()
  const search = new URLSearchParams({
    group: '["premium"]',
    organization_id: '["101"]',
    filter: 'premium',
    reseller_kind: 'agent_customer',
    agent_id: '"251"',
  })
  const { get } = await renderUsers(`/users/?${search}`)
  await user.click(
    screen.getByRole('button', { name: 'Available Balance ($)' })
  )
  await user.click(screen.getByRole('menuitem', { name: 'Desc' }))
  const filters = {
    group: 'premium',
    organization_id: '101',
    keyword: 'premium',
    reseller_kind: 'agent_customer',
    agent_id: '251',
    sort_by: 'quota',
    sort_order: 'desc',
  }
  await waitFor(() =>
    expect(get).toHaveBeenCalledWith('/api/user/search', {
      params: expect.objectContaining({ ...filters, p: 1, page_size: 20 }),
    })
  )

  await user.click(screen.getByRole('button', { name: 'Export' }))
  get.mockResolvedValueOnce({
    data: { success: false, message: 'User list unavailable' },
  })
  await user.click(screen.getByRole('button', { name: 'Start export' }))
  expect(await screen.findByRole('alert')).toHaveTextContent(
    'User list unavailable'
  )
  expect(get).toHaveBeenLastCalledWith(
    '/api/user/search',
    expect.objectContaining({
      params: expect.objectContaining({ ...filters, p: 1, page_size: 100 }),
    })
  )
})
