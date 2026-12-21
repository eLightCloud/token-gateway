import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import {
  createRootRoute,
  createRouter,
  createMemoryHistory,
  RouterProvider,
} from '@tanstack/react-router'
import { render, screen } from '@testing-library/react'
import { expect, test } from 'vitest'

import { STATUS_QUERY_KEY } from '@/lib/status-query'

import { AccessHeading } from '../access-heading'

test.each([
  [true, false, true],
  [false, false, false],
  [true, true, false],
])(
  'registration=%s, self use=%s controls the sign-up link',
  async (register, selfUse, visible) => {
    const client = new QueryClient()
    client.setQueryData(STATUS_QUERY_KEY, {
      register_enabled: register,
      self_use_mode_enabled: selfUse,
    })
    const router = createRouter({
      routeTree: createRootRoute({ component: AccessHeading }),
      history: createMemoryHistory(),
    })
    await router.load()
    render(
      <QueryClientProvider client={client}>
        <RouterProvider router={router} />
      </QueryClientProvider>
    )
    expect(screen.getByRole('heading', { name: 'Welcome back' })).toBeVisible()
    if (visible) {
      expect(
        screen.getByRole('link', { name: 'Account sign in' })
      ).toHaveAttribute('href', '/sign-in')
    } else {
      expect(
        screen.queryByRole('navigation', { name: 'Account access' })
      ).not.toBeInTheDocument()
    }
    expect(
      Boolean(screen.queryByRole('link', { name: 'Create an account' }))
    ).toBe(visible)
  }
)
