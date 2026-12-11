import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { render, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { expect, test, vi } from 'vitest'

import { api } from '@/lib/api'

import { FailureReportSettings } from '../failure-report-settings'

test('shows the server retention deadline after capture is stopped', () => {
  const client = new QueryClient()
  const view = render(
    <QueryClientProvider client={client}>
      <FailureReportSettings
        value={{
          mode: 'off',
          oss: { bucket: 'previous' },
          oss_change_after: 4_102_444_800,
        }}
      />
    </QueryClientProvider>
  )
  try {
    expect(
      screen.getByText(/You can change the OSS destination after/)
    ).toBeVisible()
  } finally {
    view.unmount()
    client.clear()
  }
})

test('removing a retired archive does not submit pending directory changes', async () => {
  const user = userEvent.setup()
  const put = vi
    .spyOn(api, 'put')
    .mockResolvedValue({ data: { success: true } })
  const queryClient = new QueryClient()
  const view = render(
    <QueryClientProvider client={queryClient}>
      <FailureReportSettings
        value={{ directory: '/active', retired: ['/retired'] }}
      />
    </QueryClientProvider>
  )
  try {
    const directory = screen.getByLabelText('Archive directory')
    await user.clear(directory)
    await user.type(directory, '/next')
    await user.click(screen.getByRole('button', { name: 'Remove' }))
    expect(put).not.toHaveBeenCalled()
    const dialog = await screen.findByRole('alertdialog')
    await user.click(within(dialog).getByRole('button', { name: 'Remove' }))
    await waitFor(() =>
      expect(put).toHaveBeenCalledExactlyOnceWith('/api/option/', {
        key: 'failure_report_setting.archive',
        value: JSON.stringify({ forget_retired: '/retired' }),
      })
    )
    expect(directory).toHaveValue('/next')
  } finally {
    view.unmount()
    queryClient.clear()
    put.mockRestore()
  }
})
