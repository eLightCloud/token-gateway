import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { toast } from 'sonner'
import { expect, it, vi } from 'vitest'

import { api } from '@/lib/api'
import { copyToClipboard } from '@/lib/copy-to-clipboard'

import { ViewDetailsDialog } from '../view-details-dialog'
import { ViewLogsDialog } from '../view-logs-dialog'

vi.mock('@/lib/copy-to-clipboard', () => ({ copyToClipboard: vi.fn() }))

function renderWithClient(component: React.ReactNode) {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  })
  render(<QueryClientProvider client={client}>{component}</QueryClientProvider>)
}

it('copies the deployment ID and reports clipboard success and failure', async () => {
  vi.spyOn(api, 'get').mockImplementation(async (url) => ({
    data: url.endsWith('/containers')
      ? { success: true, data: { containers: [] } }
      : { success: true, data: { status: 'running' } },
  }))
  vi.mocked(copyToClipboard)
    .mockResolvedValueOnce(true)
    .mockResolvedValueOnce(false)
  const success = vi.spyOn(toast, 'success')
  const failure = vi.spyOn(toast, 'error')
  const user = userEvent.setup()
  renderWithClient(
    <ViewDetailsDialog
      open
      deploymentId='deployment-42'
      onOpenChange={vi.fn()}
    />
  )

  const copy = screen.getByRole('button', { name: 'Copy' })
  await user.click(copy)
  await waitFor(() =>
    expect(copyToClipboard).toHaveBeenLastCalledWith('deployment-42')
  )
  expect(success).toHaveBeenCalledWith('Copied to clipboard')

  await user.click(copy)
  await waitFor(() =>
    expect(failure).toHaveBeenCalledWith('Failed to copy to clipboard')
  )
})

it('renders deployment logs with semantic foreground colors', async () => {
  vi.spyOn(api, 'get').mockImplementation(async (url) => {
    if (url.endsWith('/containers')) {
      return {
        data: {
          success: true,
          data: { containers: [{ container_id: 'container-1' }] },
        },
      }
    }
    return { data: { success: true, data: 'first log line' } }
  })
  renderWithClient(
    <ViewLogsDialog open deploymentId='deployment-42' onOpenChange={vi.fn()} />
  )

  const line = await screen.findByText('first log line')
  expect(line).toHaveClass('text-foreground')
  expect(line).not.toHaveClass('text-gray-200')
  expect(line.parentElement?.parentElement).toHaveClass('bg-muted')
})
