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
  createRouter,
  RouterProvider,
} from '@tanstack/react-router'
import { render, screen } from '@testing-library/react'
import { expect, test } from 'vitest'

import { AuthLayout } from '../auth-layout'

test('authentication layout keeps the sign-in content beside an accessible platform introduction', async () => {
  const router = createRouter({
    routeTree: createRootRoute({
      component: () => (
        <AuthLayout>
          <form aria-label='Sign in'>
            <input aria-label='Username or Email' />
          </form>
        </AuthLayout>
      ),
    }),
    history: createMemoryHistory({ initialEntries: ['/sign-in'] }),
  })
  await router.load()

  render(
    <QueryClientProvider client={new QueryClient()}>
      <RouterProvider router={router} />
    </QueryClientProvider>
  )

  expect(
    screen.getByRole('complementary', { name: 'Platform highlights' })
  ).toBeVisible()
  expect(
    screen.getByRole('heading', {
      name: 'One secure gateway for every model.',
    })
  ).toBeVisible()
  expect(
    screen.getByRole('region', { name: 'Account access' })
  ).toContainElement(screen.getByLabelText('Username or Email'))
})
