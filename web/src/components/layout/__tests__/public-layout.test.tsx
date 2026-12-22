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
import { render, screen } from '@testing-library/react'
import { expect, test, vi } from 'vitest'

import { PublicLayout } from '../components/public-layout'

vi.mock('../components/public-header', () => ({
  PublicHeader: () => <header>Public header</header>,
}))

test('full-width public content reserves space for the fixed header', () => {
  const view = render(
    <PublicLayout showMainContainer={false}>
      <div>Full-width content</div>
    </PublicLayout>
  )

  expect(view.container.firstElementChild).toHaveClass('pt-16')
  expect(screen.getByText('Full-width content')).toBeVisible()
})

test('a public page can opt out without adding a wrapper around its content', () => {
  const view = render(
    <PublicLayout showMainContainer={false} className='pt-0'>
      <main>Portal content</main>
    </PublicLayout>
  )

  expect(view.container.firstElementChild).toHaveClass('pt-0')
  expect(view.container.firstElementChild).not.toHaveClass('pt-16')
  expect(screen.getByRole('main').parentElement).toBe(
    view.container.firstElementChild
  )
})

test('the standard public container keeps its existing header offset', () => {
  const view = render(
    <PublicLayout>
      <div>Contained content</div>
    </PublicLayout>
  )

  expect(view.container.firstElementChild).not.toHaveClass('pt-16')
  expect(screen.getByRole('main')).toHaveClass('container', 'pt-20')
})
