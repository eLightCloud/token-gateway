import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import {
  createMemoryHistory,
  createRootRoute,
  createRouter,
  RouterProvider,
} from '@tanstack/react-router'
import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { test, expect, vi } from 'vitest'

import { api } from '@/lib/api'

import { AdminOrganizationsPage, OrganizationMembersPage } from '../index'

async function renderDirectory(component: typeof AdminOrganizationsPage) {
  const router = createRouter({
    routeTree: createRootRoute({ component }),
    history: createMemoryHistory(),
  })
  await router.load()
  render(
    <QueryClientProvider
      client={
        new QueryClient({ defaultOptions: { queries: { retry: false } } })
      }
    >
      <RouterProvider router={router} />
    </QueryClientProvider>
  )
}

test('the members heading identifies the active organization', async () => {
  vi.spyOn(api, 'get').mockImplementation(async (url) => ({
    data: {
      success: true,
      data:
        url === '/api/organization/self'
          ? { organization: { name: 'Aurora' }, member: { role: 'admin' } }
          : [],
    },
  }))
  await renderDirectory(OrganizationMembersPage)
  expect(
    await screen.findByRole('heading', {
      level: 1,
      name: /Organization members.*Aurora/,
    })
  ).toBeVisible()
})

test('a failed directory query offers retry and restores the organization list', async () => {
  const user = userEvent.setup()
  vi.spyOn(api, 'get')
    .mockResolvedValueOnce({ data: { success: false, message: 'Unavailable' } })
    .mockResolvedValue({
      data: {
        success: true,
        data: {
          items: [{ id: 1, name: 'Aurora', status: 1, updated_at: 1234567890 }],
          page: 1,
          page_size: 20,
          total: 1,
        },
      },
    })
  await renderDirectory(AdminOrganizationsPage)
  await user.click(await screen.findByRole('button', { name: 'Retry' }))
  expect(await screen.findByText('Aurora')).toBeVisible()
  expect(
    screen.getByRole('searchbox', { name: 'Search organizations' })
  ).toBeVisible()
})

test('creation labels the organization field and cancellation closes without submitting', async () => {
  const user = userEvent.setup()
  vi.spyOn(api, 'get').mockResolvedValue({
    data: { success: true, data: { items: [], total: 0 } },
  })
  await renderDirectory(AdminOrganizationsPage)
  await user.click(
    await screen.findByRole('button', { name: 'Create organization' })
  )
  const name = screen.getByRole('textbox', { name: 'Organization name' })
  expect(screen.getByRole('button', { name: 'Create' })).toBeDisabled()
  await user.type(name, 'Aurora')
  expect(screen.getByRole('button', { name: 'Create' })).toBeEnabled()
  await user.click(screen.getByRole('button', { name: 'Cancel' }))
  expect(screen.queryByRole('dialog')).toBeNull()
})
