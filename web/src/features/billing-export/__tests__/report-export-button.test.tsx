import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { createInstance } from 'i18next'
import { I18nextProvider } from 'react-i18next'
import { expect, test, vi } from 'vitest'

import { downloadBillingReport } from '../download'
import { BillingExportButton } from '../report-export-button'

vi.mock('../download', async (load) => ({
  ...(await load<typeof import('../download')>()),
  downloadBillingReport: vi.fn(),
}))

test('keeping a failed export open allows retry and cancel without changing the selected date', async () => {
  const i18n = createInstance()
  await i18n.init({ lng: 'en', resources: { en: { translation: {} } } })
  const download = vi.mocked(downloadBillingReport)
  download.mockRejectedValueOnce(new Error('Source load failed'))
  download.mockImplementationOnce(
    (_url, signal) =>
      new Promise((_resolve, reject) => {
        signal.addEventListener('abort', () => reject(new Error('Canceled')), {
          once: true,
        })
      })
  )
  render(
    <I18nextProvider i18n={i18n}>
      <BillingExportButton
        report={{
          title: 'Export usage',
          file: 'Summary',
          range: '2026-10-14',
          url: '/fixture.csv',
        }}
      />
    </I18nextProvider>
  )

  fireEvent.click(screen.getByRole('button', { name: /^Export$/ }))
  fireEvent.click(screen.getByRole('button', { name: 'Start export' }))
  expect(await screen.findByRole('alert')).toHaveTextContent(
    'Source load failed'
  )
  fireEvent.click(screen.getByRole('button', { name: 'Retry' }))
  const cancel = await screen.findByRole('button', { name: 'Cancel export' })
  expect(screen.getByRole('button', { name: 'Start export' })).toBeDisabled()
  fireEvent.click(cancel)
  const signal = download.mock.calls[1]?.[1]
  expect(signal?.aborted).toBe(true)
  await waitFor(() =>
    expect(screen.getByRole('button', { name: 'Start export' })).toBeEnabled()
  )
  expect(screen.getByText(/2026-10-14/)).toBeVisible()
})

test('selecting official issuance runs its confirmed action and keeps original downloads read-only', async () => {
  const i18n = createInstance()
  await i18n.init({ lng: 'en', resources: { en: { translation: {} } } })
  const download = vi.mocked(downloadBillingReport)
  download.mockClear()
  const review = vi.fn(async () => {})
  const issue = vi.fn(async () => {})
  render(
    <I18nextProvider i18n={i18n}>
      <BillingExportButton
        report={{
          title: 'Export bill',
          file: 'Review copy',
          range: '2026-10-14',
          url: '/review.csv',
          run: review,
          files: [
            { file: 'Review copy', url: '/review.csv', run: review },
            { file: 'Issue official invoice', url: '/issue', run: issue },
            { file: 'Original', url: '/original.csv', original: true },
          ],
        }}
      />
    </I18nextProvider>
  )

  fireEvent.click(screen.getByRole('button', { name: /^Export$/ }))
  fireEvent.change(screen.getByRole('combobox', { name: 'File' }), {
    target: { value: '1' },
  })
  expect(issue).not.toHaveBeenCalled()
  fireEvent.click(screen.getByRole('button', { name: 'Start export' }))
  await waitFor(() => expect(issue).toHaveBeenCalledOnce())
  expect(download).not.toHaveBeenCalled()

  await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull())
  fireEvent.click(screen.getByRole('button', { name: /^Export$/ }))
  fireEvent.change(screen.getByRole('combobox', { name: 'File' }), {
    target: { value: '2' },
  })
  fireEvent.click(screen.getByRole('button', { name: 'Start export' }))
  await waitFor(() =>
    expect(download).toHaveBeenCalledWith(
      '/original.csv',
      expect.any(AbortSignal),
      true
    )
  )
  expect(issue).toHaveBeenCalledOnce()
  expect(review).not.toHaveBeenCalled()
})
