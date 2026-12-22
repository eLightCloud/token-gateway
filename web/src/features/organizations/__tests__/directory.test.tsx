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
import { OrganizationInvoicePage } from '../invoice'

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

test('an empty organization keeps the shared page title and layout', async () => {
  vi.spyOn(api, 'get').mockResolvedValue({
    data: { success: true, data: null },
  })
  await renderDirectory(OrganizationMembersPage)

  expect(
    await screen.findByRole('heading', {
      level: 1,
      name: 'Organization members',
    })
  ).toBeVisible()
  expect(await screen.findByText('No organization')).toBeVisible()
  expect(screen.getByRole('main')).toHaveClass('lighting-section')
})

test('invoice without a current organization shows membership guidance, not access denial', async () => {
  vi.spyOn(api, 'get').mockResolvedValue({
    data: { success: true, data: null },
  })
  await renderDirectory(OrganizationInvoicePage)

  expect(await screen.findByText('No organization')).toBeVisible()
  expect(
    screen.getByText('Ask an administrator to add you first.')
  ).toBeVisible()
  expect(screen.queryByText('Organization admin access required')).toBeNull()
})

test('a failed organization context offers retry instead of claiming no organization', async () => {
  const user = userEvent.setup()
  let contextAttempts = 0
  vi.spyOn(api, 'get').mockImplementation(async (url) => {
    if (url === '/api/organization/self') {
      contextAttempts += 1
      if (contextAttempts === 1) throw new Error('Context unavailable')
      return {
        data: {
          success: true,
          data: { organization: { name: 'Aurora' }, member: { role: 'admin' } },
        },
      }
    }
    return { data: { success: true, data: [] } }
  })
  await renderDirectory(OrganizationMembersPage)

  expect(await screen.findByText('Context unavailable')).toBeVisible()
  expect(screen.queryByText('No organization')).toBeNull()
  await user.click(screen.getByRole('button', { name: 'Retry' }))
  expect(
    await screen.findByRole('heading', {
      level: 1,
      name: /Organization members.*Aurora/,
    })
  ).toBeVisible()
})

test('a failed members query offers retry instead of an empty member table', async () => {
  const user = userEvent.setup()
  let memberAttempts = 0
  vi.spyOn(api, 'get').mockImplementation(async (url) => {
    if (url === '/api/organization/self') {
      return {
        data: {
          success: true,
          data: { organization: { name: 'Aurora' }, member: { role: 'admin' } },
        },
      }
    }
    memberAttempts += 1
    if (memberAttempts === 1) throw new Error('Members unavailable')
    return { data: { success: true, data: [] } }
  })
  await renderDirectory(OrganizationMembersPage)

  expect(await screen.findByText('Members unavailable')).toBeVisible()
  expect(screen.queryByText('No data')).toBeNull()
  await user.click(screen.getByRole('button', { name: 'Retry' }))
  expect(await screen.findByText('No data')).toBeVisible()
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
  expect(screen.getByRole('main')).toHaveClass('lighting-section')
  expect(
    screen.getByRole('heading', { level: 2, name: 'Organization list' })
  ).toBeVisible()
  expect(screen.getByRole('table')).toBeVisible()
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
