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
import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, expect, test, vi } from 'vitest'

import { api } from '@/lib/api'

import { About } from '../index'

vi.mock('@/components/layout/components/public-header', () => ({
  PublicHeader: () => <header>Public header</header>,
}))
vi.mock('@/components/rich-content', () => ({
  RichContent: (props: { content: string }) => (
    <div data-testid='rich-content'>{props.content}</div>
  ),
}))

afterEach(() => {
  vi.restoreAllMocks()
})

function renderAbout() {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  })
  return render(
    <QueryClientProvider client={client}>
      <About />
    </QueryClientProvider>
  )
}

test('an about request failure offers retry instead of showing the unconfigured state', async () => {
  vi.spyOn(api, 'get')
    .mockRejectedValueOnce(new Error('network unavailable'))
    .mockResolvedValueOnce({
      data: { success: true, message: '', data: 'Recovered about' },
    })
  renderAbout()

  expect(await screen.findByText('Failed to load')).toBeVisible()
  expect(screen.queryByText('No About Content Set')).not.toBeInTheDocument()
  await userEvent.click(screen.getByRole('button', { name: 'Retry' }))
  expect(await screen.findByTestId('rich-content')).toHaveTextContent(
    'Recovered about'
  )
})

test('an empty about response remains an unconfigured state without retry', async () => {
  vi.spyOn(api, 'get').mockResolvedValue({
    data: { success: true, message: '', data: '' },
  })
  renderAbout()

  expect(await screen.findByText('No About Content Set')).toBeVisible()
  expect(screen.queryByText('Failed to load')).not.toBeInTheDocument()
  expect(
    screen.queryByRole('button', { name: 'Retry' })
  ).not.toBeInTheDocument()
})

test('an about URL fits below the fixed public header', async () => {
  vi.spyOn(api, 'get').mockResolvedValue({
    data: { success: true, message: '', data: 'https://example.com/about' },
  })
  const view = renderAbout()

  expect(await screen.findByTitle('About')).toHaveClass(
    'h-[calc(100svh-4rem)]',
    'w-full'
  )
  expect(view.container.firstElementChild).toHaveClass('pt-16')
})

test('about HTML starts below the fixed public header', async () => {
  vi.spyOn(api, 'get').mockResolvedValue({
    data: { success: true, message: '', data: '<h1>About us</h1>' },
  })
  const view = renderAbout()

  expect(await screen.findByTestId('rich-content')).toHaveTextContent(
    '<h1>About us</h1>'
  )
  expect(view.container.firstElementChild).toHaveClass('pt-16')
})
