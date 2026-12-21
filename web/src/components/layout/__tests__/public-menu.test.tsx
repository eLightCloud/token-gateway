import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import {
  createMemoryHistory,
  createRootRoute,
  createRouter,
  RouterProvider,
} from '@tanstack/react-router'
import { render, screen, within, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { test, expect, vi, beforeEach, afterEach } from 'vitest'

import { api } from '@/lib/api'
import { useSystemConfigStore } from '@/stores/system-config-store'

import { PublicHeader } from '../components/public-header'

beforeEach(() => {
  useSystemConfigStore.getState().setLoading(false)
})

afterEach(() => {
  useSystemConfigStore.getState().setLoading(true)
  vi.restoreAllMocks()
})

test('homepage can disable the folded navigation while keeping sign-in available', async () => {
  vi.spyOn(api, 'get').mockImplementation(async (url) => ({
    data: { success: true, data: url === '/api/status' ? {} : '' },
  }))
  const router = createRouter({
    routeTree: createRootRoute({
      component: () => <PublicHeader showMobileMenu={false} />,
    }),
    history: createMemoryHistory({ initialEntries: ['/'] }),
  })
  await router.load()
  render(
    <QueryClientProvider client={new QueryClient()}>
      <RouterProvider router={router} />
    </QueryClientProvider>
  )

  expect(
    await screen.findByRole('button', { name: 'Sign in' })
  ).toHaveAttribute('href', '/sign-in')
  expect(
    screen.queryByRole('button', { name: 'Toggle navigation menu' })
  ).not.toBeInTheDocument()
  expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
})

test('closed mobile navigation excludes hidden links and Escape restores focus', async () => {
  const user = userEvent.setup()
  vi.spyOn(api, 'get').mockImplementation(async (url) => ({
    data: { success: true, data: url === '/api/status' ? {} : '' },
  }))
  const router = createRouter({
    routeTree: createRootRoute({ component: PublicHeader }),
    history: createMemoryHistory({ initialEntries: ['/'] }),
  })
  await router.load()
  render(
    <QueryClientProvider client={new QueryClient()}>
      <RouterProvider router={router} />
    </QueryClientProvider>
  )
  const trigger = await screen.findByRole('button', {
    name: 'Toggle navigation menu',
  })
  expect(screen.getAllByRole('link', { name: 'Home' })).toHaveLength(1)
  await user.click(trigger)
  const panel = await screen.findByRole('dialog')
  expect(within(panel).getByRole('link', { name: 'Home' })).toBeVisible()
  expect(
    within(panel).getByRole('button', { name: 'Sign in' })
  ).toHaveAttribute('href', '/sign-in')
  await user.keyboard('{Escape}')
  await waitFor(() => expect(trigger).toHaveFocus())
  expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
})
