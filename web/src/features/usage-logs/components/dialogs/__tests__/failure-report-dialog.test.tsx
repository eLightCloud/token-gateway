import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { AxiosError } from 'axios'
import { toast } from 'sonner'
import { expect, test, vi } from 'vitest'

import { api } from '@/lib/api'
import { createAppQueryClient } from '@/lib/query-client'

import { FailureReportDialog } from '../failure-report-dialog'

test('shows both directions per upstream attempt and opens the selected response', async () => {
  const user = userEvent.setup()
  const captured = { status: 'captured', length: 12 }
  const first = { ...captured, attempt: 1, channel: 37 }
  const retry = { ...captured, attempt: 2, channel: 42 }
  const get = vi
    .spyOn(api, 'get')
    .mockResolvedValueOnce({
      data: {
        id: 'failed-request',
        parts: [
          { ...captured, direction: 'client_request', offset: 0 },
          { ...first, direction: 'upstream_request', offset: 12 },
          {
            ...first,
            direction: 'upstream_response',
            offset: 24,
            http_status: 503,
          },
          { ...retry, direction: 'upstream_request', offset: 36 },
          {
            ...retry,
            direction: 'upstream_response',
            offset: 48,
            http_status: 400,
          },
          { ...captured, direction: 'client_response', offset: 60 },
        ],
      },
    })
    .mockResolvedValueOnce({
      data: new TextEncoder().encode('{"code":400}').buffer,
    })
  const queryClient = new QueryClient()
  const view = render(
    <QueryClientProvider client={queryClient}>
      <FailureReportDialog requestId='failed-request' />
    </QueryClientProvider>
  )
  try {
    await user.click(screen.getByRole('button', { name: 'Failure report' }))
    await screen.findByText('failed-request')
    for (const name of [
      'Client to gateway',
      'Gateway to upstream · Attempt 1 · #37',
      'Upstream to gateway · Attempt 1 · #37',
      'Gateway to upstream · Attempt 2 · #42',
      'Gateway to client',
    ]) {
      expect(screen.getByRole('heading', { name })).toBeVisible()
    }
    const response = within(
      screen.getByRole('region', {
        name: 'Upstream to gateway · Attempt 2 · #42',
      })
    )
    expect(response.getByText('Available · 400')).toBeVisible()
    await user.click(response.getByRole('button', { name: 'View' }))
    expect(await response.findByText('{"code":400}')).toBeVisible()
    expect(get.mock.calls[1]?.[1]?.params).toMatchObject({ part: 4 })
  } finally {
    view.unmount()
    queryClient.clear()
    get.mockRestore()
  }
})

test('requests the original body only after the explicit action', async () => {
  const user = userEvent.setup()
  const raw = '{"stream":true,"prompt":"private body"}'
  const redacted = '{"stream":true}'
  const encode = (text: string) => new TextEncoder().encode(text).buffer
  const get = vi
    .spyOn(api, 'get')
    .mockResolvedValueOnce({
      data: {
        id: 'failed-request',
        reasons: ['task_failed'],
        parts: [
          {
            direction: 'client_response',
            status: 'captured',
            length: raw.length,
          },
        ],
      },
    })
    .mockResolvedValueOnce({ data: encode(redacted) })
    .mockResolvedValueOnce({ data: encode(raw) })
  const queryClient = new QueryClient()
  const view = render(
    <QueryClientProvider client={queryClient}>
      <FailureReportDialog requestId='original-operation' />
    </QueryClientProvider>
  )
  try {
    expect(get).not.toHaveBeenCalled()
    await user.click(screen.getByRole('button', { name: 'Failure report' }))
    expect(await screen.findByText('Task failed')).toBeVisible()
    await user.click(screen.getByRole('button', { name: 'View' }))
    expect(await screen.findByText(redacted)).toBeVisible()
    expect(screen.queryByText(raw)).toBeNull()
    expect(get.mock.calls[1]?.[1]?.params).not.toMatchObject({ raw: 1 })
    await user.click(screen.getByRole('button', { name: 'View original' }))
    expect(await screen.findByText(raw)).toBeVisible()
    expect(get.mock.calls[2]?.[1]?.params).toMatchObject({ raw: 1 })
    expect(get.mock.calls.map(([url]) => url)).toEqual([
      '/api/failure-reports/original-operation',
      '/api/failure-reports/failed-request',
      '/api/failure-reports/failed-request',
    ])
  } finally {
    view.unmount()
    queryClient.clear()
    get.mockRestore()
  }
})

test.each(['log details', 'search'])(
  'retries a missing report from %s after upload',
  async (entry) => {
    const user = userEvent.setup()
    const id = 'pending-upload'
    const fromDetails = entry === 'log details'
    const error = Object.assign(
      new AxiosError('Request failed with status code 404'),
      {
        response: { status: 404 },
      }
    )
    const get = vi
      .spyOn(api, 'get')
      .mockRejectedValueOnce(error)
      .mockResolvedValueOnce({ data: { id, parts: [] } })
    const notifyError = vi.spyOn(toast, 'error')
    const queryClient = createAppQueryClient()
    const view = render(
      <QueryClientProvider client={queryClient}>
        <FailureReportDialog requestId={fromDetails ? id : undefined} />
      </QueryClientProvider>
    )
    try {
      await user.click(screen.getByRole('button', { name: 'Failure report' }))
      if (!fromDetails) {
        await user.type(screen.getByRole('textbox', { name: 'Request ID' }), id)
        await user.click(screen.getByRole('button', { name: 'Search' }))
      }
      expect(await screen.findByText('No report available')).toBeVisible()
      expect(notifyError).not.toHaveBeenCalled()
      await user.click(
        screen.getByRole('button', { name: fromDetails ? 'Retry' : 'Search' })
      )
      expect(await screen.findByText(id)).toBeVisible()
      expect(get.mock.calls.map(([url]) => url)).toEqual([
        '/api/failure-reports/pending-upload',
        '/api/failure-reports/pending-upload',
      ])
    } finally {
      view.unmount()
      queryClient.clear()
      notifyError.mockRestore()
      get.mockRestore()
    }
  }
)
