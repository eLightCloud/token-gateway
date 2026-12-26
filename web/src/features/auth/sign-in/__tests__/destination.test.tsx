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
import { afterEach, expect, it, vi } from 'vitest'

import { STATUS_QUERY_KEY } from '@/lib/status-query'

import { SignIn } from '..'

function showLogin(redirect: string, registration = false) {
  vi.spyOn(window, 'scrollTo').mockImplementation(() => {})
  const client = new QueryClient()
  client.setQueryData(STATUS_QUERY_KEY, {
    register_enabled: registration,
    password_login_enabled: true,
  })
  const root = createRootRoute()
  const auth = createRoute({ getParentRoute: () => root, id: '(auth)' })
  const login = createRoute({
    getParentRoute: () => auth,
    path: 'sign-in',
    component: SignIn,
  })
  const router = createRouter({
    routeTree: root.addChildren([auth.addChildren([login])]),
    history: createMemoryHistory({
      initialEntries: [`/sign-in?redirect=${encodeURIComponent(redirect)}`],
    }),
  })
  return render(
    <QueryClientProvider client={client}>
      <RouterProvider router={router} />
    </QueryClientProvider>
  )
}
afterEach(() => vi.restoreAllMocks())

it('preserves the selected model when going back and keeps the password hidden by default', async () => {
  const model = '/pricing/team%2Fmodel?tab=price&tokenUnit=1M'
  showLogin(model)
  expect(
    await screen.findByRole('link', { name: 'Back to models and pricing' })
  ).toHaveAttribute('href', model)
  expect(screen.getByText(/Return to models and pricing/)).toBeVisible()
  expect(screen.getByLabelText('Password')).toHaveAttribute('type', 'password')
  expect(screen.queryByRole('link', { name: 'Create an account' })).toBeNull()
  await userEvent.click(screen.getByRole('button', { name: 'Show password' }))
  expect(screen.getByLabelText('Password')).toHaveAttribute('type', 'text')
})

it.each([
  ['/keys', /manage API keys and finish setting up/],
  ['/usage-logs', /view requests, usage and costs/],
  ['//untrusted.example/pricing', /Manage API keys and check usage/],
])(
  'explains the validated destination for %s and respects registration settings',
  async (redirect, copy) => {
    showLogin(redirect, true)
    expect(await screen.findByText(copy)).toBeVisible()
    expect(screen.getByRole('link', { name: 'Back to home' })).toHaveAttribute(
      'href',
      '/'
    )
    expect(
      screen.getByRole('link', { name: 'Create an account' })
    ).toHaveAttribute('href', '/sign-up')
  }
)
