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
import { afterEach, expect, test, vi } from 'vitest'

import { Home } from '../index'

const homeContent = vi.hoisted(() => ({
  content: '',
  isLoaded: true,
  isUrl: false,
}))

vi.mock('../hooks', () => ({
  useHomePageContent: () => homeContent,
}))
vi.mock('@/context/theme-provider', () => ({
  useTheme: () => ({ resolvedTheme: 'light' }),
}))
vi.mock('@/components/layout/components/public-header', () => ({
  PublicHeader: () => <header>Public header</header>,
}))
vi.mock('@/components/rich-content', () => ({
  RichContent: (props: { content: string }) => (
    <div data-testid='rich-content'>{props.content}</div>
  ),
}))
vi.mock('../components/enterprise-home', () => ({
  EnterpriseHome: () => <div>Enterprise home</div>,
}))
vi.mock('../components/home-navigation', () => ({
  HomeNavigation: () => <nav>Home navigation</nav>,
}))
vi.mock('../components', () => ({
  HomeFooter: () => <footer>Home footer</footer>,
}))

afterEach(() => {
  homeContent.content = ''
  homeContent.isLoaded = true
  homeContent.isUrl = false
})

test('a custom home URL fits below the fixed public header', () => {
  homeContent.content = 'https://example.com/home'
  homeContent.isUrl = true
  const view = render(<Home />)

  expect(view.container.firstElementChild).toHaveClass('pt-16')
  expect(screen.getByTitle('Custom Home Page')).toHaveClass(
    'h-[calc(100svh-4rem)]',
    'w-full'
  )
})

test('custom home HTML starts below the fixed public header', () => {
  homeContent.content = '<h1>Custom HTML</h1>'
  const view = render(<Home />)

  expect(view.container.firstElementChild).toHaveClass('pt-16')
  expect(screen.getByTestId('rich-content')).toHaveTextContent(
    '<h1>Custom HTML</h1>'
  )
})

test('the default portal home keeps its structure and remains flush with the viewport', () => {
  const view = render(<Home />)
  const main = screen.getByRole('main')

  expect(view.container.firstElementChild).toHaveClass('pt-0')
  expect(view.container.firstElementChild).not.toHaveClass('pt-16')
  expect(main).toHaveClass('portal-home')
  expect(main.parentElement).toBe(view.container.firstElementChild)
})
