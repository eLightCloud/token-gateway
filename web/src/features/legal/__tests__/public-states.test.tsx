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
import { expect, test, vi } from 'vitest'

import { LegalDocument } from '../legal-document'
import type { LegalDocumentResponse } from '../types'

vi.mock('@/components/layout/components/public-header', () => ({
  PublicHeader: () => <header>Public header</header>,
}))
vi.mock('@/components/rich-content', () => ({
  RichContent: (props: { content: string }) => (
    <div data-testid='rich-content'>{props.content}</div>
  ),
}))

function renderDocument(fetchDocument: () => Promise<LegalDocumentResponse>) {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  })
  return render(
    <QueryClientProvider client={client}>
      <LegalDocument
        title='Privacy Policy'
        queryKey='privacy-test'
        fetchDocument={fetchDocument}
        emptyMessage='No privacy policy has been configured.'
      />
    </QueryClientProvider>
  )
}

test('a legal document request failure can be retried', async () => {
  const fetchDocument = vi
    .fn()
    .mockRejectedValueOnce(new Error('network unavailable'))
    .mockResolvedValueOnce({ success: true, data: 'Recovered policy' })
  renderDocument(fetchDocument)

  expect(await screen.findByText('Failed to load')).toBeVisible()
  expect(
    screen.queryByText('No privacy policy has been configured.')
  ).not.toBeInTheDocument()
  await userEvent.click(screen.getByRole('button', { name: 'Retry' }))
  expect(await screen.findByTestId('rich-content')).toHaveTextContent(
    'Recovered policy'
  )
  expect(fetchDocument).toHaveBeenCalledTimes(2)
})

test('a rejected legal document response is a recoverable failure', async () => {
  const fetchDocument = vi.fn().mockResolvedValue({
    success: false,
    message: 'Document temporarily unavailable',
  })
  renderDocument(fetchDocument)

  expect(await screen.findByText('Failed to load')).toBeVisible()
  expect(screen.getByText('Document temporarily unavailable')).toBeVisible()
  expect(screen.getByRole('button', { name: 'Retry' })).toBeEnabled()
})

test('an empty legal document remains an unconfigured state', async () => {
  renderDocument(vi.fn().mockResolvedValue({ success: true, data: '' }))

  expect(
    await screen.findByText('No privacy policy has been configured.')
  ).toBeVisible()
  expect(screen.queryByText('Failed to load')).not.toBeInTheDocument()
  expect(
    screen.queryByRole('button', { name: 'Retry' })
  ).not.toBeInTheDocument()
})

test('a legal document URL keeps the contained layout and opens a safe external destination', async () => {
  const view = renderDocument(
    vi.fn().mockResolvedValue({
      success: true,
      data: 'https://example.com/privacy',
    })
  )

  const link = await screen.findByRole('button', { name: 'View document' })
  expect(link).toHaveAttribute('href', 'https://example.com/privacy')
  expect(link).toHaveAttribute('rel', 'noopener noreferrer')
  expect(screen.getByRole('main')).toHaveClass('container', 'pt-20')
  expect(view.container.firstElementChild).not.toHaveClass('pt-16')
})

test('legal HTML starts below the fixed public header', async () => {
  const view = renderDocument(
    vi.fn().mockResolvedValue({
      success: true,
      data: '<h1>Privacy policy</h1>',
    })
  )

  expect(await screen.findByTestId('rich-content')).toBeVisible()
  expect(view.container.firstElementChild).toHaveClass('pt-16')
})
