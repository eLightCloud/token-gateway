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
  RouterProvider,
} from '@tanstack/react-router'
import { render, screen } from '@testing-library/react'
import { expect, test, vi } from 'vitest'

import { Route } from '../oauth'

const wechatLoginByCode = vi.hoisted(() => vi.fn())

vi.mock('@/features/auth/api', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@/features/auth/api')>()),
  wechatLoginByCode,
}))
vi.mock('@/features/auth/auth-layout', () => ({
  AuthLayout: (props: { children: React.ReactNode }) => (
    <main>{props.children}</main>
  ),
}))

test('the legacy WeChat OAuth route shows pending feedback without exposing the callback code', async () => {
  wechatLoginByCode.mockReturnValue(new Promise(() => undefined))
  const root = createRootRoute()
  const auth = createRoute({ getParentRoute: () => root, id: '(auth)' })
  const oauth = createRoute({
    getParentRoute: () => auth,
    path: 'oauth',
    component: Route.options.component,
  })
  const router = createRouter({
    routeTree: root.addChildren([auth.addChildren([oauth])]),
    history: createMemoryHistory({
      initialEntries: ['/oauth?provider=wechat&code=opaque-callback-code'],
    }),
  })
  await router.load()
  render(<RouterProvider router={router} />)

  expect(
    await screen.findByRole('heading', {
      name: 'Signing you in with WeChat',
    })
  ).toBeVisible()
  expect(screen.getByText('Processing OAuth response...')).toBeVisible()
  expect(wechatLoginByCode).toHaveBeenCalledWith('opaque-callback-code')
  expect(screen.queryByText(/opaque-callback-code/)).not.toBeInTheDocument()
})
