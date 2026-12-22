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
import {
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
  Outlet,
  RouterProvider,
} from '@tanstack/react-router'
import { render, screen } from '@testing-library/react'
import { expect, test, vi } from 'vitest'

import { ConsoleHeader } from '@/components/lighting/console-frame'
import { Route as InternalServerErrorRoute } from '@/routes/(errors)/500'
import { Route as AuthenticatedErrorRoute } from '@/routes/_authenticated/errors/$error'

import { MaintenanceError } from '../maintenance-error'

vi.mock('@/components/lighting/console-frame', () => ({
  ConsoleHeader: () => <header>Console header</header>,
}))

test('authenticated error pages use only the console header and fit its remaining viewport', async () => {
  const root = createRootRoute({
    component: () => (
      <>
        <ConsoleHeader />
        <Outlet />
      </>
    ),
  })
  const authenticated = createRoute({
    getParentRoute: () => root,
    id: '_authenticated',
  })
  const error = createRoute({
    getParentRoute: () => authenticated,
    path: 'errors/$error',
    component: AuthenticatedErrorRoute.options.component,
  })
  const router = createRouter({
    routeTree: root.addChildren([authenticated.addChildren([error])]),
    history: createMemoryHistory({
      initialEntries: ['/errors/internal-server-error'],
    }),
  })
  await router.load()
  render(<RouterProvider router={router} />)

  expect(await screen.findAllByRole('banner')).toHaveLength(1)
  expect(screen.getByRole('heading', { name: '500' })).toBeVisible()
  const errorRegion = screen.getByRole('banner').nextElementSibling
  expect(errorRegion).toHaveClass('min-h-0', 'flex-1', 'overflow-auto')
  expect(document.querySelector('.h-svh')).not.toBeInTheDocument()
})

test('directly visiting the 500 route displays the 500 status', async () => {
  const root = createRootRoute()
  const error = createRoute({
    getParentRoute: () => root,
    path: '/500',
    component: InternalServerErrorRoute.options.component,
  })
  const router = createRouter({
    routeTree: root.addChildren([error]),
    history: createMemoryHistory({ initialEntries: ['/500'] }),
  })
  await router.load()
  render(<RouterProvider router={router} />)

  expect(await screen.findByRole('heading', { name: '500' })).toBeVisible()
})

test('maintenance Learn more navigates to the public about page', async () => {
  const root = createRootRoute()
  const maintenance = createRoute({
    getParentRoute: () => root,
    path: '/503',
    component: MaintenanceError,
  })
  const router = createRouter({
    routeTree: root.addChildren([maintenance]),
    history: createMemoryHistory({ initialEntries: ['/503'] }),
  })
  await router.load()
  render(<RouterProvider router={router} />)

  expect(
    await screen.findByRole('button', { name: 'Learn more' })
  ).toHaveAttribute('href', '/about')
})
