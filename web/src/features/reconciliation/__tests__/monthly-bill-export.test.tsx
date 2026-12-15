import { Blob, Buffer } from 'node:buffer'

import { render, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'

import { api } from '@/lib/api'
import { ROLE } from '@/lib/roles'
import { useAuthStore } from '@/stores/auth-store'

import { MonthlyBillExportButton } from '../components/monthly-bill-export-button'

const current = Date.parse('2026-12-31T16:00:00Z') / 1000
const previous = Date.parse('2026-11-30T16:00:00Z') / 1000
const endpoint = '/api/reconciliation/transactions/monthly-export'
const archive = new Blob(
  [
    Buffer.from(
      'UEsDBBQAAAAAAAAAIQAQts6UBAAAAAQAAAAMAAAAc3VtbWFyeS54bHN4eGxzeFBLAQIUABQAAAAAAAAAIQAQts6UBAAAAAQAAAAMAAAAAAAAAAAAAACAAQAAAABzdW1tYXJ5Lnhsc3hQSwUGAAAAAAEAAQA6AAAALgAAAAAA',
      'base64'
    ),
  ],
  { type: 'application/zip' }
)
const headers = {
  'content-disposition': `attachment; filename="2026-12-channel-monthly-bill.zip"; filename*=UTF-8''${encodeURIComponent('2026-12-渠道账单.zip')}`,
}
const download = vi.fn()
const originalUser = useAuthStore.getState().auth.user
const root = { id: 1, username: 'root', role: ROLE.SUPER_ADMIN }

beforeEach(() => {
  vi.spyOn(Date, 'now').mockReturnValue(Date.parse('2027-01-14T16:01:00Z'))
  useAuthStore.getState().auth.setUser(root)
  vi.stubGlobal(
    'URL',
    class extends URL {
      static createObjectURL = vi.fn(() => 'blob:bill')
      static revokeObjectURL = vi.fn()
    }
  )
  vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(function (
    this: HTMLAnchorElement
  ) {
    download(this.download)
  })
})

afterEach(() => {
  useAuthStore.getState().auth.setUser(originalUser)
  vi.unstubAllGlobals()
})

it.each([ROLE.USER, ROLE.ADMIN])(
  'hides monthly exports for non-root role %i',
  (role) => {
    useAuthStore.getState().auth.setUser({ ...root, role })
    render(<MonthlyBillExportButton kind='channel' from={previous} />)
    expect(screen.queryByRole('button')).toBeNull()
  }
)

it('defaults to the selected month and page, then exports all channels for the chosen prior year month', async () => {
  const user = userEvent.setup()
  const get = vi.spyOn(api, 'get').mockResolvedValue({ data: archive, headers })
  render(<MonthlyBillExportButton kind='customer' from={current} />)
  await user.click(screen.getByRole('button', { name: 'Export monthly bill' }))
  const dialog = within(screen.getByRole('dialog'))
  expect(dialog.getByText(/Page filters do not apply/)).toBeVisible()
  expect(dialog.getByText(/2027-01-01 – 2027-01-15/)).toBeVisible()
  expect(
    dialog.getByRole('option', { name: 'Customer bill · ZIP' })
  ).toHaveProperty('selected', true)
  await user.click(dialog.getByRole('button', { name: 'Previous month' }))
  expect(
    dialog.getByRole('button', { name: 'Previous month', pressed: true })
  ).toBeVisible()
  expect(dialog.getByText(/2026-12-01 – 2026-12-31/)).toBeVisible()
  await user.selectOptions(
    dialog.getByRole('combobox', { name: 'File' }),
    'Channel bill · ZIP'
  )
  expect(get).not.toHaveBeenCalled()
  await user.click(dialog.getByRole('button', { name: 'Start export' }))
  await waitFor(() =>
    expect(download).toHaveBeenCalledWith('2026-12-渠道账单.zip')
  )
  expect(get).toHaveBeenCalledWith(
    `${endpoint}?kind=channel&period=previous`,
    expect.objectContaining({
      responseType: 'blob',
      signal: expect.any(AbortSignal),
    })
  )
  expect(URL.createObjectURL).toHaveBeenCalledWith(archive)
  await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull())
})

it('blocks truncated ZIP and failed server responses and allows retry and cancellation', async () => {
  const user = userEvent.setup()
  const error =
    'Another monthly bill export is in progress. Please try again later.'
  const get = vi
    .spyOn(api, 'get')
    .mockResolvedValueOnce({
      data: archive.slice(0, -1, archive.type),
      headers,
    })
    .mockResolvedValueOnce({
      data: new Blob([JSON.stringify({ success: false, message: error })], {
        type: 'application/json',
      }),
    })
    .mockImplementationOnce(
      (_url, options) =>
        new Promise((_resolve, reject) => {
          options?.signal?.addEventListener?.(
            'abort',
            () => reject(new Error('Canceled')),
            { once: true }
          )
        })
    )
  render(<MonthlyBillExportButton kind='channel' from={previous} />)
  await user.click(screen.getByRole('button', { name: 'Export monthly bill' }))
  const dialog = within(screen.getByRole('dialog'))
  expect(
    dialog.getByRole('option', { name: 'Channel bill · ZIP' })
  ).toHaveProperty('selected', true)
  expect(
    dialog.getByRole('button', { name: 'Previous month', pressed: true })
  ).toBeVisible()
  await user.click(dialog.getByRole('button', { name: 'Current month' }))
  await user.selectOptions(dialog.getByRole('combobox'), 'Customer bill · ZIP')
  await user.click(dialog.getByRole('button', { name: 'Start export' }))
  expect(await dialog.findByRole('alert')).toHaveTextContent(
    'Unable to generate the export'
  )
  await user.click(dialog.getByRole('button', { name: 'Retry' }))
  expect(await dialog.findByRole('alert')).toHaveTextContent(error)
  await user.click(dialog.getByRole('button', { name: 'Retry' }))
  expect(dialog.getByRole('status')).toBeVisible()
  expect(dialog.getByRole('combobox')).toBeDisabled()
  expect(dialog.getByRole('button', { name: 'Previous month' })).toBeDisabled()
  expect(dialog.getByRole('button', { name: 'Start export' })).toBeDisabled()
  expect(get.mock.lastCall?.[0]).toEqual(
    `${endpoint}?kind=customer&period=current`
  )
  await user.click(dialog.getByRole('button', { name: 'Cancel export' }))
  expect(get.mock.lastCall?.[1]?.signal?.aborted).toBe(true)
  expect(download).not.toHaveBeenCalled()
  expect(dialog.queryByRole('alert')).toBeNull()
})

it('does not request older months or silently switch months across Beijing midnight', async () => {
  const user = userEvent.setup()
  const get = vi.spyOn(api, 'get')
  render(<MonthlyBillExportButton kind='customer' from={1793462400} />)
  await user.click(screen.getByRole('button', { name: 'Export monthly bill' }))
  const dialog = within(screen.getByRole('dialog'))
  expect(
    dialog.getByRole('button', { name: 'Current month', pressed: true })
  ).toBeVisible()
  expect(dialog.queryByDisplayValue('2026-11')).toBeNull()
  vi.mocked(Date.now).mockReturnValue(Date.parse('2027-01-31T16:00:00Z'))
  await user.click(dialog.getByRole('button', { name: 'Start export' }))
  expect(await dialog.findByRole('alert')).toHaveTextContent(
    'The billing month changed'
  )
  expect(get).not.toHaveBeenCalled()
})
