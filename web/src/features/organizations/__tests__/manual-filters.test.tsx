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
  QueryClient,
  QueryClientProvider,
  focusManager,
  onlineManager,
} from '@tanstack/react-query'
import {
  act,
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from '@testing-library/react'
import { createInstance } from 'i18next'
import { I18nextProvider } from 'react-i18next'
import { afterEach, beforeEach, describe, expect, test, vi } from 'vitest'

import en from '@/i18n/locales/en.json'
import { api } from '@/lib/api'
import { useAuthStore } from '@/stores/auth-store'
import { useSystemConfigStore } from '@/stores/system-config-store'

import {
  AdminOrganizationDetailPage,
  OrganizationLogsPage,
  OrganizationUsagePage,
} from '../index'
import { OrganizationInvoicePanel } from '../invoice'

const payload = {
  total_quota: 0,
  request_count: 0,
  prompt_tokens: 0,
  completion_tokens: 0,
  member_count: 1,
  active_member_count: 1,
  usage_user_count: 1,
  trend: [],
  members: [
    { user_id: 7, username: 'alice', total_quota: 0, request_count: 1 },
  ],
  models: [{ model_name: 'gpt-4', total_quota: 0, request_count: 1 }],
  channels: [
    { channel_id: 3, channel_name: 'main', total_quota: 0, request_count: 1 },
  ],
  models_truncated: false,
  channels_truncated: false,
  covered_until: 1792252800,
  range_start: 1790784000,
  range_end: 1792252800,
  generated_at: 1792252800,
  calculation_version: 1,
}

const legacyLog = {
  id: 1,
  created_at: 1792166401,
  model_name: 'legacy-model',
  quota: 264,
  pricing_status: 'missing',
}

type OrganizationResponse = { data: { success: boolean; data: unknown } }

function deferredOrganizationResponse() {
  let resolveResponse: (response: OrganizationResponse) => void
  const promise = new Promise<OrganizationResponse>((resolve) => {
    resolveResponse = resolve
  })
  return {
    promise,
    resolve: (response: OrganizationResponse) => resolveResponse(response),
  }
}

function openCustomPeriod() {
  const filters = screen.queryByRole('button', { name: /^Filters/ })
  if (filters?.getAttribute('aria-expanded') === 'false') {
    fireEvent.click(filters)
  }
  fireEvent.click(screen.getByRole('button', { name: 'Custom' }))
}

async function renderPage(
  page: string,
  initialResponse?:
    | 'building'
    | 'invoice generating'
    | 'invoice timeout'
    | 'invoice partial'
    | 'invoice unavailable'
    | 'invoice stalled'
    | 'truncated log preview'
    | 'legacy logs'
    | 'priced logs',
  invoiceExportFormat?: string
) {
  let initialUsagePending = initialResponse === 'building'
  let invoiceRequests = 0
  let statusRequests = 0
  const requests: URL[] = []
  const get = vi.spyOn(api, 'get').mockImplementation(async (path) => {
    const url = new URL(path, 'http://localhost')
    if (
      url.pathname.includes('/billing/') ||
      url.pathname.endsWith('/invoice') ||
      url.pathname.endsWith('/invoice/status')
    ) {
      requests.push(url)
    }
    let data: unknown = { id: 1, name: 'Test organization', status: 1 }
    if (url.pathname === '/api/organization/self') {
      data = { organization: data, member: { role: 'admin' } }
    } else if (url.pathname.endsWith('/members')) {
      data = [{ user_id: 8, username: 'member-without-usage' }]
    } else if (url.pathname.includes('/billing/usage')) {
      const building = initialUsagePending
      initialUsagePending = false
      data = {
        status: building ? 'building' : 'ready',
        range_start: payload.range_start,
        snapshot_id: 1,
        revision: 3,
        range_end: payload.range_end,
        payload_generation: 1,
        payload: building ? undefined : payload,
      }
    } else if (url.pathname.includes('/billing/logs/')) {
      let items: unknown[] = []
      if (initialResponse === 'legacy logs') items = [legacyLog]
      if (initialResponse === 'priced logs') {
        items = [
          legacyLog,
          {
            id: 2,
            created_at: 1792166402,
            model_name: 'discounted-model',
            quota: 450,
            pricing_status: 'verified',
            pricing: {
              ratio: '0.9',
              base_quota: 500,
              discount_quota: 50,
              markup_quota: 0,
            },
            money_snapshot: {
              amount: '0.0063',
              exchange_rate: '7',
              quota_per_unit: '500000',
            },
          },
          {
            id: 3,
            created_at: 1792166403,
            model_name: 'full-price-model',
            quota: 500,
            pricing_status: 'verified',
            pricing: {
              ratio: '1',
              base_quota: 500,
              discount_quota: 0,
              markup_quota: 0,
            },
          },
        ]
      }
      data = {
        items,
        has_more: initialResponse !== 'truncated log preview',
        next_cursor:
          initialResponse === 'truncated log preview' ? undefined : 'page-2',
        preview_truncated: initialResponse === 'truncated log preview',
        range_start: Number(
          url.searchParams.get('start_timestamp') ?? 1790784000
        ),
        range_end: Number(url.searchParams.get('end_timestamp') ?? 1792252800),
      }
    } else if (url.pathname.endsWith('/invoice/status')) {
      statusRequests += 1
      data = {
        generating:
          initialResponse === 'invoice stalled' ||
          (initialResponse === 'invoice generating' && statusRequests === 1),
        version: 'published-v1',
        build: { status: 'generating', stage: 'usage', progress: 25 },
      }
    } else if (url.pathname.endsWith('/invoice/originals')) {
      data =
        initialResponse === 'invoice partial'
          ? [{ number: 'INV-101', version: 'issued-v1', issued_at: 1790000000 }]
          : []
    } else if (url.pathname.endsWith('/invoice')) {
      invoiceRequests += 1
      if (initialResponse === 'invoice timeout' && invoiceRequests === 1) {
        return {
          data: {
            success: true,
            data: {
              generation_status: 'failed',
              coverage: {
                status: 'none',
                covered_intervals: [],
                missing_intervals: [['2026-11-01', '2026-11-30']],
                as_of: 0,
              },
              failure_reason: 'deadline',
              recalculation_token: 'failed-generation',
              period: { start_date: '2026-11-01', end_date: '2026-11-30' },
              accounts: [],
              category_rows: [],
              model_rows: [],
            },
          },
        }
      }
      const generating =
        (initialResponse === 'invoice generating' ||
          initialResponse === 'invoice stalled') &&
        invoiceRequests === 1
      const partial = initialResponse === 'invoice partial'
      const period = {
        start_date: url.searchParams.get('start_date'),
        end_date: url.searchParams.get('end_date'),
      }
      if (initialResponse === 'invoice unavailable' || generating) {
        return {
          data: {
            success: true,
            data: {
              generation_status: generating ? 'generating' : 'unavailable',
              progress_version: 'published-v1',
              build: generating
                ? { status: 'generating', stage: 'pending' }
                : undefined,
              period,
              recalculation_token: 'missing-dates',
              coverage: {
                status: 'none',
                covered_intervals: [],
                missing_intervals: [[period.start_date, period.end_date]],
                as_of: 0,
              },
            },
          },
        }
      }
      data = {
        generation_status: 'ready',
        overview_only: true,
        failure_reason: partial ? 'data' : undefined,
        progress_version: 'published-v1',
        pending_settlement_count: partial ? 2 : 0,
        coverage: partial
          ? {
              status: 'partial',
              covered_intervals: [
                ['2026-10-01', '2026-10-04'],
                ['2026-10-06', '2026-10-12'],
              ],
              missing_intervals: [
                ['2026-10-05', '2026-10-05'],
                ['2026-10-13', '2026-10-17'],
              ],
              as_of: 1791820799,
            }
          : {
              status: 'complete',
              covered_intervals: [[period.start_date, period.end_date]],
              missing_intervals: [],
              as_of: 1792252799,
            },
        export: {
          version: 'fixture-version',
          format: invoiceExportFormat,
          kind: 'review',
          quota_per_usd: '500000',
          balance_observed_at: 1790000000,
          can_issue: partial,
          issuance_enabled: partial,
        },
        gross_total_amount_usd: partial ? '' : '0.0577',
        gross_total_quota: partial ? null : 28850,
        covered_subtotal_amount_usd: partial ? '0.0577' : undefined,
        covered_subtotal_quota: partial ? 28850 : undefined,
        recalculation_token: 'observed-invoice-generation',
        period,
        accounts: [],
        category_rows: partial
          ? [
              {
                category_key: 'gpt',
                category_name: 'GPT',
                models: ['gpt-4o'],
                gross_amount_usd: '0.0577',
              },
            ]
          : [],
        model_rows: partial
          ? [
              {
                model_name: 'gpt-4o',
                gross_amount_usd: '0.0577',
                share_percent: '100.0',
              },
            ]
          : [],
        expense_coverage: {
          status: 'complete',
          pending_tasks: 0,
          unknown_rows: 0,
        },
      }
    }
    return { data: { success: true, data } }
  })
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  })
  const i18n = createInstance()
  await i18n.init({ lng: 'en', resources: { en } })
  let element = <OrganizationUsagePage />
  if (page.startsWith('admin')) element = <AdminOrganizationDetailPage id={1} />
  else if (page === 'current logs') element = <OrganizationLogsPage />
  else if (page.includes('invoice')) {
    element = (
      <OrganizationInvoicePanel
        organizationId={page === 'invoice admin' ? 1 : undefined}
      />
    )
  }
  const view = render(
    <I18nextProvider i18n={i18n}>
      <QueryClientProvider client={client}>{element}</QueryClientProvider>
    </I18nextProvider>
  )
  if (page.startsWith('admin')) {
    fireEvent.click(
      await screen.findByRole('tab', {
        name: page.endsWith('logs') ? 'Logs' : 'Billing',
      })
    )
  }
  if (page.startsWith('admin') || page === 'invoice admin') {
    await screen.findByRole('group', { name: 'Period mode' })
  } else {
    fireEvent.click(await screen.findByRole('button', { name: /^Filters/ }))
  }
  await waitFor(() => expect(client.isFetching()).toBe(0))
  return { requests, get, client, i18n, ...view }
}

describe('manually submitted organization filters', () => {
  beforeEach(() => {
    vi.spyOn(Date, 'now').mockReturnValue(Date.parse('2026-10-18T08:00:00Z'))
    useAuthStore
      .getState()
      .auth.setUser({ id: 1, username: 'tester', role: 100 })
  })
  afterEach(() => {
    vi.useRealTimers()
    vi.restoreAllMocks()
    useAuthStore.getState().auth.setUser(null)
    focusManager.setFocused(undefined)
    onlineManager.setOnline(true)
  })

  test.each(['admin billing', 'invoice admin'])(
    '%s shows only the date controls and applies the selected month on Query',
    async (page) => {
      const view = await renderPage(page)
      expect(
        screen.queryByRole('button', { name: /^Filters/ })
      ).not.toBeInTheDocument()
      expect(screen.queryByRole('combobox')).not.toBeInTheDocument()
      expect(screen.getByRole('button', { name: 'By month' })).toHaveAttribute(
        'aria-pressed',
        'true'
      )
      expect(screen.getByRole('button', { name: 'By day' })).toBeVisible()
      expect(screen.getByRole('button', { name: 'Custom' })).toBeVisible()
      expect(
        screen.getByRole('button', { name: 'Current month' })
      ).toBeVisible()

      view.requests.length = 0
      fireEvent.click(screen.getByRole('button', { name: 'Previous month' }))
      expect(screen.getByLabelText('Month (Beijing time)')).toHaveValue(
        '2026-09'
      )
      expect(view.requests).toEqual([])
      fireEvent.click(screen.getByRole('button', { name: 'Query' }))
      await waitFor(() => expect(view.client.isFetching()).toBe(0))
      expect(view.requests).toHaveLength(1)
      const { searchParams } = view.requests[0]
      if (page === 'invoice admin') {
        expect(searchParams.get('start_date')).toBe('2026-09-01')
        expect(searchParams.get('end_date')).toBe('2026-09-30')
      } else {
        expect(searchParams.get('start_timestamp')).toBe(
          String(Date.parse('2026-09-01T00:00:00+08:00') / 1000)
        )
        expect(searchParams.get('end_timestamp')).toBe(
          String(Date.parse('2026-10-01T00:00:00+08:00') / 1000)
        )
      }
      expect(searchParams.has('user_id')).toBe(false)
      expect(searchParams.has('model_name')).toBe(false)
      expect(searchParams.has('channel')).toBe(false)
      view.unmount()
      view.client.clear()
    }
  )

  test.each(['admin logs', 'current logs'])(
    '%s queries and exports the same Beijing minute for the selected model',
    async (page) => {
      const view = await renderPage(page)
      const startTime = screen.getByLabelText(/^Start Time/)
      const endTime = screen.getByLabelText(/^End Time/)
      expect(startTime).toBeDisabled()
      expect(endTime).toBeDisabled()
      for (const label of [/^Start date/, /^End date/]) {
        fireEvent.change(screen.getByLabelText(label), {
          target: { value: '2026-10-17' },
        })
      }
      expect(startTime).toHaveValue('00:00')
      expect(endTime).toHaveValue('23:59')
      fireEvent.change(screen.getByRole('combobox', { name: 'Model' }), {
        target: { value: 'gpt-4' },
      })
      view.requests.length = 0
      fireEvent.change(startTime, { target: { value: '09:47' } })
      fireEvent.change(endTime, { target: { value: '09:47' } })
      expect(view.requests).toEqual([])
      expect(screen.getByRole('button', { name: 'Export' })).toBeDisabled()
      fireEvent.click(screen.getByRole('button', { name: 'Query' }))
      await waitFor(() => expect(view.client.isFetching()).toBe(0))
      const cursor = view.requests.find((url) =>
        url.pathname.endsWith('/cursor')
      )
      const start = Date.parse('2026-10-17T09:47:00+08:00') / 1000
      expect(cursor?.searchParams.get('start_timestamp')).toBe(String(start))
      expect(cursor?.searchParams.get('end_timestamp')).toBe(String(start + 60))
      expect(cursor?.searchParams.get('model_name')).toBe('gpt-4')
      const directory = view.requests.find((url) =>
        url.pathname.endsWith('/usage')
      )
      expect(directory?.searchParams.get('start_timestamp')).toBe('1792166400')
      expect(directory?.searchParams.get('end_timestamp')).toBe('1792252800')

      fireEvent.click(screen.getByRole('button', { name: 'Export' }))
      const dialog = within(await screen.findByRole('dialog'))
      expect(
        dialog.getByText(/2026-10-17 09:47:00 – 2026-10-17 09:47:59/)
      ).toBeVisible()
      expect(dialog.queryByText('Data as of')).toBeNull()
      view.get.mockRejectedValueOnce(new Error('Export unavailable'))
      fireEvent.click(dialog.getByRole('button', { name: 'Start export' }))
      expect(await dialog.findByRole('alert')).toHaveTextContent(
        'Export unavailable'
      )
      const download = new URL(
        view.get.mock.lastCall?.[0] ?? '',
        'http://localhost'
      )
      const prefix =
        page === 'admin logs'
          ? '/api/admin/organizations/1'
          : '/api/organization/current'
      expect(download.pathname).toBe(`${prefix}/billing/logs/display-export`)
      expect(download.searchParams.get('start_timestamp')).toBe(String(start))
      expect(download.searchParams.get('end_timestamp')).toBe(
        String(start + 59)
      )
      expect(download.searchParams.get('timezone_offset')).toBe('-480')
      expect(download.searchParams.get('model_name')).toBe('gpt-4')
      view.unmount()
      view.client.clear()
    }
  )

  test('splitting today at noon starts a new cursor without overlapping or dropping a minute', async () => {
    const view = await renderPage('admin logs')
    for (const label of [/^Start date/, /^End date/]) {
      fireEvent.change(screen.getByLabelText(label), {
        target: { value: '2026-10-18' },
      })
    }
    const query = screen.getByRole('button', { name: 'Query' })
    const end = screen.getByLabelText(/^End Time/)
    fireEvent.change(end, { target: { value: '11:59' } })
    view.requests.length = 0
    fireEvent.click(query)
    await waitFor(() => expect(view.client.isFetching()).toBe(0))
    const morning = view.requests.find((url) =>
      url.pathname.endsWith('/cursor')
    )
    const noon = String(Date.parse('2026-10-18T12:00:00+08:00') / 1000)
    expect(morning?.searchParams.get('end_timestamp')).toBe(noon)
    fireEvent.click(screen.getByRole('button', { name: 'Next' }))
    await waitFor(() =>
      expect(screen.getByRole('button', { name: 'Previous' })).toBeEnabled()
    )

    view.requests.length = 0
    fireEvent.change(end, { target: { value: '23:59' } })
    fireEvent.change(screen.getByLabelText(/^Start Time/), {
      target: { value: '12:00' },
    })
    expect(screen.getByRole('button', { name: 'Export' })).toBeDisabled()
    fireEvent.click(query)
    await waitFor(() => expect(view.client.isFetching()).toBe(0))
    const afternoon = view.requests.filter((url) =>
      url.pathname.endsWith('/cursor')
    )
    expect(afternoon).toHaveLength(1)
    expect(afternoon[0].searchParams.has('cursor')).toBe(false)
    expect(afternoon[0].searchParams.get('start_timestamp')).toBe(noon)
    expect(afternoon[0].searchParams.get('end_timestamp')).toBe(
      String(Date.parse('2026-10-19T00:00:00+08:00') / 1000)
    )
    view.unmount()
    view.client.clear()
  })

  test('clearing or reversing times blocks actions until the range is corrected across midnight', async () => {
    const view = await renderPage('current logs')
    const start = screen.getByLabelText(/^Start Time/)
    const end = screen.getByLabelText(/^End Time/)
    const query = screen.getByRole('button', { name: 'Query' })
    for (const label of [/^Start date/, /^End date/]) {
      fireEvent.change(screen.getByLabelText(label), {
        target: { value: '2026-10-17' },
      })
    }
    fireEvent.change(start, { target: { value: '' } })
    expect(query).toBeDisabled()
    expect(start).toHaveAttribute('aria-invalid', 'true')
    fireEvent.change(start, { target: { value: '23:59' } })
    fireEvent.change(end, { target: { value: '00:00' } })
    expect(end).toHaveAccessibleDescription(
      'Start time cannot be after end time'
    )
    expect(query).toBeDisabled()
    expect(screen.getByRole('button', { name: 'Export' })).toBeDisabled()
    fireEvent.change(screen.getByLabelText(/^End date/), {
      target: { value: '2026-10-18' },
    })
    expect(screen.queryByRole('alert')).toBeNull()
    view.requests.length = 0
    fireEvent.click(query)
    await waitFor(() => expect(view.client.isFetching()).toBe(0))
    const cursor = view.requests.find((url) => url.pathname.endsWith('/cursor'))
    expect(cursor?.searchParams.get('start_timestamp')).toBe('1792252740')
    expect(cursor?.searchParams.get('end_timestamp')).toBe('1792252860')
    expect(
      screen.getByText(/2026-10-17 23:59 – 2026-10-18 00:00/)
    ).toBeVisible()
    fireEvent.change(end, { target: { value: '00:01' } })
    expect(screen.getByRole('button', { name: 'Export' })).toBeDisabled()
    view.unmount()
    view.client.clear()
  })

  test.each(['By day', 'By month'])(
    'switching to %s clears custom log minutes',
    async (mode) => {
      const view = await renderPage('admin logs')
      fireEvent.change(screen.getByLabelText(/^Start date/), {
        target: { value: '2026-10-17' },
      })
      fireEvent.change(screen.getByLabelText(/^Start Time/), {
        target: { value: '12:30' },
      })
      fireEvent.click(screen.getByRole('button', { name: mode }))
      expect(screen.queryByLabelText(/^Start Time/)).toBeNull()
      view.requests.length = 0
      fireEvent.click(screen.getByRole('button', { name: 'Query' }))
      await waitFor(() => expect(view.client.isFetching()).toBe(0))
      const cursor = view.requests.find((url) =>
        url.pathname.endsWith('/cursor')
      )
      const start = mode === 'By day' ? '2026-10-17' : '2026-10-01'
      expect(cursor?.searchParams.get('start_timestamp')).toBe(
        String(Date.parse(`${start}T00:00:00+08:00`) / 1000)
      )
      openCustomPeriod()
      expect(screen.getByLabelText(/^Start Time/)).toHaveValue('00:00')
      expect(screen.getByLabelText(/^End Time/)).toHaveValue('23:59')
      view.unmount()
      view.client.clear()
    }
  )

  test.each(['admin logs', 'current logs'])(
    '%s labels a truncated preview and still offers export',
    async (page) => {
      await renderPage(page, 'truncated log preview')
      expect(
        screen.getByText(
          'Only the latest records are shown. Export the selected range for more.'
        )
      ).toBeVisible()
      expect(screen.getByRole('button', { name: 'Export' })).toBeEnabled()
    }
  )

  test.each([
    ['admin billing', '2026-10-18T16:30:00Z', '2026-10-01', '2026-10-19'],
    ['current billing', '2026-10-18T16:30:00Z', '2026-10-01', '2026-10-19'],
    ['current billing', '2026-12-31T16:30:00Z', '2027-01-01', '2027-01-01'],
  ])(
    '%s initially displays and requests the Beijing month-to-date range at %s',
    async (page, now, startDate, endDate) => {
      vi.mocked(Date.now).mockReturnValue(Date.parse(now))
      const view = await renderPage(page)
      openCustomPeriod()
      expect(screen.getByLabelText(/^Start date/)).toHaveValue(startDate)
      expect(screen.getByLabelText(/^End date/)).toHaveValue(endDate)
      expect(view.requests).toHaveLength(1)
      expect(view.requests[0].searchParams.get('start_timestamp')).toBe(
        String(Date.parse(`${startDate}T00:00:00+08:00`) / 1000)
      )
      expect(view.requests[0].searchParams.get('end_timestamp')).toBe(
        String(Date.parse(`${endDate}T00:00:00+08:00`) / 1000 + 86400)
      )
      expect(
        screen.queryByText('Filters changed. Click Query to apply.')
      ).not.toBeInTheDocument()
      expect(screen.getByRole('button', { name: 'Export' })).toBeEnabled()
      view.unmount()
      view.client.clear()
    }
  )

  test.each([
    'admin billing',
    'current billing',
    'invoice current',
    'invoice admin',
  ])(
    '%s separates cached Query from confirmed recalculation and preserves the published result',
    async (page) => {
      vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval'] })
      const view = await renderPage(page)
      const invoice = page.includes('invoice')
      const pending = deferredOrganizationResponse()
      const post = vi
        .spyOn(api, 'post')
        .mockImplementation(() => pending.promise)
      fireEvent.click(screen.getByRole('button', { name: 'Query' }))
      await waitFor(() => expect(view.client.isFetching()).toBe(0))
      expect(
        view.requests.every((url) => !url.searchParams.has('refresh'))
      ).toBe(true)
      expect(post).not.toHaveBeenCalled()
      view.requests.length = 0
      fireEvent.click(
        screen.getByRole('button', { name: 'Force recalculation' })
      )
      await screen.findByRole('alertdialog')
      expect(post).not.toHaveBeenCalled()
      fireEvent.click(screen.getByRole('button', { name: 'Cancel' }))
      await waitFor(() =>
        expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument()
      )
      expect(post).not.toHaveBeenCalled()
      fireEvent.click(
        screen.getByRole('button', { name: 'Force recalculation' })
      )
      fireEvent.click(
        await screen.findByRole('button', { name: 'Confirm recalculation' })
      )
      await waitFor(() => expect(post).toHaveBeenCalledTimes(1))
      const [path, body] = post.mock.calls[0]
      expect(path).toContain(
        invoice ? '/invoice/recalculate?' : '/billing/usage/recalculate?'
      )
      expect(body).toEqual(
        invoice
          ? { expected_token: 'observed-invoice-generation' }
          : { expected_snapshot_id: 1, expected_revision: 3 }
      )
      expect(
        screen.getByRole('button', { name: 'Query', hidden: true })
      ).toBeDisabled()
      fireEvent.click(
        screen.getByRole('button', { name: 'Confirm recalculation' })
      )
      expect(post).toHaveBeenCalledTimes(1)
      await act(async () =>
        pending.resolve({
          data: {
            success: true,
            data: invoice
              ? {
                  generation_status: 'ready',
                  progress_version: 'published-v1',
                  build: { status: 'generating' },
                  coverage: { status: 'complete', as_of: 1792252799 },
                  gross_total_amount_usd: '0.0577',
                  previous_publication: true,
                  period: { start_date: '2026-10-01', end_date: '2026-10-17' },
                  accounts: [],
                  category_rows: [],
                  model_rows: [],
                }
              : {
                  status: 'building',
                  range_start: payload.range_start,
                  range_end: payload.range_end,
                  snapshot_id: 1,
                  revision: 4,
                  payload_generation: 3,
                  payload,
                },
          },
        })
      )
      await waitFor(() =>
        expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument()
      )
      expect(
        screen.getByText(
          invoice
            ? 'Showing the last published result'
            : 'Showing the last published generation for this range.',
          { exact: false }
        )
      ).toBeVisible()
      expect(view.requests).toEqual([])
      expect(
        screen.getByRole('button', { name: 'Force recalculation' })
      ).toBeDisabled()
      if (!invoice) {
        await act(async () => {
          await vi.advanceTimersByTimeAsync(6000)
        })
        await screen.findByText('Usage trend')
        expect(view.requests).toHaveLength(1)
        expect(view.requests[0].searchParams.get('end_timestamp')).toBe(
          String(payload.range_end)
        )
        expect(view.requests[0].searchParams.get('snapshot_id')).toBe('1')
        expect(post).toHaveBeenCalledTimes(1)
        expect(
          screen.getByRole('button', { name: 'Force recalculation' })
        ).toBeEnabled()
      }
      view.unmount()
      view.client.clear()
    }
  )

  test.each(['current billing', 'admin logs', 'current logs'])(
    '%s follows only submitted conditions while filters remain drafts',
    async (page) => {
      vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval'] })
      const view = await renderPage(page)
      const original = view.get.getMockImplementation()
      if (!original) throw new Error('Request fixture is missing')
      let preparing = true
      view.get.mockImplementation(async (...args) => {
        const response = await original(...args)
        if (String(args[0]).includes('/billing/usage') && preparing) {
          return {
            data: {
              success: true,
              data: {
                status: 'building',
                snapshot_id: 7,
                revision: 1,
                range_start: payload.range_start,
                range_end: payload.range_end,
                slice_done: 0,
                slice_total: 1,
                payload,
              },
            },
          }
        }
        return response
      })
      fireEvent.click(screen.getByRole('button', { name: 'Query' }))
      await waitFor(() => expect(view.client.isFetching()).toBe(0))
      view.requests.length = 0
      openCustomPeriod()
      fireEvent.change(screen.getByLabelText(/^Start date/), {
        target: { value: '2026-10-10' },
      })
      fireEvent.change(screen.getByLabelText(/^End date/), {
        target: { value: '2026-10-12' },
      })
      fireEvent.change(screen.getByRole('combobox', { name: 'User' }), {
        target: { value: '7' },
      })
      fireEvent.change(screen.getByRole('combobox', { name: 'Model' }), {
        target: { value: 'gpt-4' },
      })
      preparing = false
      await act(async () => {
        await vi.advanceTimersByTimeAsync(6000)
      })
      await waitFor(() => expect(view.client.isFetching()).toBe(0))
      expect(view.requests).toHaveLength(1)
      expect(view.requests[0].searchParams.get('start_timestamp')).toBe(
        String(payload.range_start)
      )
      expect(view.requests[0].searchParams.get('end_timestamp')).toBe(
        String(payload.range_end)
      )
      expect(view.requests[0].searchParams.has('user_id')).toBe(false)
      expect(view.requests[0].searchParams.has('model_name')).toBe(false)
      view.requests.length = 0
      fireEvent.click(screen.getByRole('button', { name: 'Query' }))
      await waitFor(() => expect(view.client.isFetching()).toBe(0))
      expect(view.requests).toHaveLength(2)
      expect(
        view.requests
          .find((url) => url.searchParams.has('user_id'))
          ?.searchParams.get('user_id')
      ).toBe('7')
      view.unmount()
      view.client.clear()
    }
  )

  test.each(['current logs', 'current billing'])(
    '%s explicitly retries failed directory preparation',
    async (page) => {
      const view = await renderPage(page)
      if (page.includes('billing')) {
        fireEvent.change(screen.getByRole('combobox', { name: 'Model' }), {
          target: { value: 'gpt-4' },
        })
      }
      const original = view.get.getMockImplementation()
      if (!original) throw new Error('Request fixture is missing')
      let failed = true
      view.get.mockImplementation(async (...args) => {
        const response = await original(...args)
        const url = new URL(String(args[0]), 'http://localhost')
        if (
          url.pathname.endsWith('/billing/usage') &&
          !url.searchParams.has('model_name')
        ) {
          if (failed) {
            return {
              data: {
                success: true,
                data: {
                  status: 'failed',
                  failure_kind: 'capacity',
                  error: 'directory capacity unavailable',
                },
              },
            }
          }
        }
        return response
      })
      fireEvent.click(screen.getByRole('button', { name: 'Query' }))
      await screen.findByText('directory capacity unavailable')
      await waitFor(() => expect(view.client.isFetching()).toBe(0))
      failed = false
      view.requests.length = 0
      fireEvent.click(screen.getAllByRole('button', { name: 'Retry' })[0])
      await waitFor(() =>
        expect(
          screen.queryByText('directory capacity unavailable')
        ).not.toBeInTheDocument()
      )
      const directory = view.requests.find(
        (url) =>
          url.pathname.endsWith('/billing/usage') &&
          !url.searchParams.has('model_name')
      )
      expect(directory?.searchParams.has('refresh')).toBe(false)
      expect(screen.getByRole('combobox', { name: 'Model' })).toBeEnabled()
      view.unmount()
      view.client.clear()
    }
  )

  test.each([
    'admin billing',
    'current billing',
    'admin logs',
    'current logs',
    'invoice current',
    'invoice admin',
  ])(
    '%s ignores cache invalidation and focus changes while editing and waits for Query',
    async (page) => {
      const view = await renderPage(page)
      view.requests.length = 0
      openCustomPeriod()
      fireEvent.change(screen.getByLabelText(/^Start date/), {
        target: { value: '2026-10-10' },
      })
      await act(async () => {
        await view.client.invalidateQueries()
      })
      act(() => {
        focusManager.setFocused(true)
        onlineManager.setOnline(false)
        onlineManager.setOnline(true)
      })
      await waitFor(() => expect(view.client.isFetching()).toBe(0))
      expect(view.requests).toEqual([])
      fireEvent.click(screen.getByRole('button', { name: 'Query' }))
      await waitFor(() => expect(view.requests.length).toBeGreaterThan(0))
      await waitFor(() => expect(view.client.isFetching()).toBe(0))
      view.unmount()
      view.client.clear()
    }
  )

  test('unmounting the last observer aborts its HTTP read', async () => {
    const view = await renderPage('current billing')
    const pending = deferredOrganizationResponse()
    view.get.mockReturnValueOnce(pending.promise)
    fireEvent.click(screen.getByRole('button', { name: 'Query' }))
    await waitFor(() => expect(view.client.isFetching()).toBe(1))
    const signal = view.get.mock.calls.at(-1)?.[1]?.signal
    expect(signal).toBeInstanceOf(AbortSignal)
    expect(signal?.aborted).toBe(false)
    view.unmount()
    expect(signal?.aborted).toBe(true)
    pending.resolve({
      data: { success: true, data: { status: 'ready', payload } },
    })
    view.client.clear()
  })

  test.each(['current billing', 'admin logs', 'current logs'])(
    '%s submits all selected filters only on Query and preserves displayed data while editing',
    async (page) => {
      const view = await renderPage(page)
      if (page.endsWith('billing')) expect(view.requests).toHaveLength(1)
      view.requests.length = 0
      openCustomPeriod()
      fireEvent.change(screen.getByLabelText(/^Start date/), {
        target: { value: '2026-10-10' },
      })
      fireEvent.change(screen.getByLabelText(/^End date/), {
        target: { value: '2026-10-12' },
      })
      fireEvent.change(screen.getByRole('combobox', { name: 'User' }), {
        target: { value: '7' },
      })
      fireEvent.change(screen.getByRole('combobox', { name: 'Model' }), {
        target: { value: 'gpt-4' },
      })
      if (page.endsWith('billing')) {
        fireEvent.change(screen.getByRole('combobox', { name: 'Channel' }), {
          target: { value: '3' },
        })
      }
      await act(async () => {})
      expect(view.requests).toEqual([])
      expect(screen.getByRole('status')).toHaveTextContent(
        'Filters changed. Click Query to apply.'
      )
      expect(screen.getByRole('button', { name: 'Export' })).toBeDisabled()
      fireEvent.click(screen.getByRole('button', { name: 'Query' }))
      await waitFor(() => expect(view.client.isFetching()).toBe(0))
      expect(view.requests).toHaveLength(2)
      expect(
        view.requests.every(
          (url) =>
            url.searchParams.get('start_timestamp') === '1791561600' &&
            url.searchParams.get('end_timestamp') === '1791820800'
        )
      ).toBe(true)
      const result = view.requests.find((url) =>
        url.searchParams.has('user_id')
      )
      expect(result?.searchParams.get('user_id')).toBe('7')
      expect(result?.searchParams.get('model_name')).toBe('gpt-4')
      expect(
        screen.queryByText('Filters changed. Click Query to apply.')
      ).not.toBeInTheDocument()
      view.unmount()
      view.client.clear()
    }
  )

  test.each(['invoice current', 'invoice admin'])(
    '%s presets wait for Query and there is one submit button',
    async (page) => {
      const view = await renderPage(page)
      expect(screen.getByRole('button', { name: 'Export' })).toBeEnabled()
      const publishedRange = screen.getByText('2026-10-01 – 2026-10-17')
      view.requests.length = 0
      fireEvent.click(screen.getByRole('button', { name: 'Previous month' }))
      await act(async () => {})
      expect(view.requests).toEqual([])
      expect(publishedRange).toBeVisible()
      expect(
        screen.getByText('Filters changed. Click Query to apply.')
      ).toBeVisible()
      expect(screen.getByRole('button', { name: 'Export' })).toBeDisabled()
      expect(
        screen.queryByRole('button', { name: 'Apply' })
      ).not.toBeInTheDocument()
      fireEvent.click(screen.getByRole('button', { name: 'Query' }))
      await waitFor(() => expect(view.requests).toHaveLength(1))
      expect(view.requests[0].searchParams.get('start_date')).toBe('2026-09-01')
      expect(view.requests[0].searchParams.get('end_date')).toBe('2026-09-30')
      expect(view.requests[0].searchParams.has('refresh')).toBe(false)
      view.unmount()
      view.client.clear()
    }
  )

  test.each([
    {
      backend: 'legacy',
      advertisedFormat: undefined,
      downloadedFormat: 'reconciliation-v3',
      downloadable: false,
    },
    {
      backend: 'current',
      advertisedFormat: 'billing-v5',
      downloadedFormat: 'billing-v5',
      downloadable: true,
    },
  ])(
    'checks the field version of the invoice review CSV from a $backend backend',
    async ({ advertisedFormat, downloadedFormat, downloadable }) => {
      vi.mocked(Date.now).mockReturnValue(Date.parse('2026-11-01T08:00:00Z'))
      const view = await renderPage(
        'invoice admin',
        undefined,
        advertisedFormat
      )
      vi.useFakeTimers({ toFake: ['setTimeout'] })
      const csvText = [
        '文件格式版本',
        downloadedFormat,
        '报表',
        '组织费用账单',
      ].join(',')
      const csv = new Blob([csvText], { type: 'text/csv' })
      vi.spyOn(csv, 'slice').mockReturnValue({
        text: async () => csvText,
      } as Blob)
      const createObjectURL = vi.fn(() => 'blob:invoice')
      vi.stubGlobal(
        'URL',
        class extends URL {
          static createObjectURL = createObjectURL
          static revokeObjectURL = vi.fn()
        }
      )
      const download = vi
        .spyOn(HTMLAnchorElement.prototype, 'click')
        .mockImplementation(() => {})
      try {
        view.get.mockImplementationOnce(async (path) => {
          const url = new URL(path, 'http://localhost')
          expect(url.searchParams.has('format')).toBe(false)
          return {
            data: csv,
            headers: {
              'content-disposition': 'attachment; filename="invoice.csv"',
            },
          }
        })
        fireEvent.click(screen.getByRole('button', { name: 'Export' }))
        const dialog = screen.getByRole('dialog', { name: 'Export bill' })
        expect(
          within(dialog).getByText('Invoice review copy · CSV')
        ).toBeVisible()
        await act(async () => {
          fireEvent.click(
            within(dialog).getByRole('button', { name: 'Start export' })
          )
        })
        if (downloadable) {
          expect(screen.queryByRole('alert')).not.toBeInTheDocument()
          expect(download).toHaveBeenCalledOnce()
          expect(createObjectURL).toHaveBeenCalledWith(csv)
        } else {
          expect(
            screen.getByRole('button', { name: 'Refresh results' })
          ).toBeVisible()
          expect(download).not.toHaveBeenCalled()
        }
        const url = new URL(
          view.get.mock.lastCall?.[0] ?? '',
          'http://localhost'
        )
        expect(url.pathname).toBe('/api/admin/organizations/1/invoice/export')
        expect(url.searchParams.get('start_date')).toBe('2026-10-01')
        expect(url.searchParams.get('end_date')).toBe('2026-10-31')
        expect(url.searchParams.get('version')).toBe('fixture-version')
      } finally {
        vi.useRealTimers()
        vi.unstubAllGlobals()
        view.unmount()
        view.client.clear()
      }
    }
  )

  test('a log page distinguishes missing historical pricing from zero discount', async () => {
    const view = await renderPage('admin logs', 'legacy logs')
    expect(await screen.findByText('$0.000528')).toBeVisible()
    expect(
      screen.queryByRole('columnheader', {
        name: en.translation['Customer discount'],
      })
    ).toBeVisible()
    expect(
      screen.getByText(en.translation['Missing historical pricing evidence'])
    ).toBeVisible()
    view.unmount()
    view.client.clear()
  })

  test.each(['admin logs', 'current logs'])(
    '%s displays recorded USD and distinguishes discounts and missing conversion',
    async (page) => {
      const { config, setConfig } = useSystemConfigStore.getState()
      setConfig({
        currency: {
          ...config.currency,
          quotaDisplayType: 'CNY',
          usdExchangeRate: 7,
        },
      })
      try {
        const view = await renderPage(page, 'priced logs')
        const legacy = within(
          await screen.findByRole('row', { name: /legacy-model/ })
        )
        expect(legacy.getByText('$0.000528')).toBeVisible()
        expect(legacy.getAllByRole('cell')[4]).toHaveTextContent(
          en.translation['Missing historical pricing evidence']
        )
        const discounted = within(
          screen.getByRole('row', { name: /discounted-model/ })
        )
        expect(discounted.getByText('$0.0009')).toBeVisible()
        expect(discounted.getByText('$0.0001')).toBeVisible()
        const fullPrice = within(
          screen.getByRole('row', { name: /full-price-model/ })
        )
        expect(fullPrice.getByText('$0.001')).toBeVisible()
        expect(fullPrice.getAllByRole('cell')[4]).toHaveTextContent(
          /\$0(?:\.0+)?/
        )
        expect(
          legacy.getByText(
            en.translation['Historical exchange rate unavailable']
          )
        ).toBeVisible()
        expect(
          screen.getByRole('columnheader', { name: 'Historical CNY amount' })
        ).toBeVisible()
        view.unmount()
        view.client.clear()
      } finally {
        setConfig({ currency: config.currency })
      }
    }
  )

  test.each(['admin logs', 'current logs'])(
    '%s preserves the old page while editing and Query requests only the new first page',
    async (page) => {
      const view = await renderPage(page)
      if (page === 'admin logs') {
        expect(
          screen.queryByRole('button', { name: /^Filters/ })
        ).not.toBeInTheDocument()
        expect(screen.getByRole('button', { name: 'Custom' })).toBeVisible()
        expect(screen.getByRole('combobox', { name: 'User' })).toBeVisible()
        expect(
          screen.getByRole('option', { name: 'member-without-usage' })
        ).toBeInTheDocument()
        expect(screen.getByRole('combobox', { name: 'Model' })).toBeVisible()
        expect(
          screen.queryByRole('combobox', { name: 'Channel' })
        ).not.toBeInTheDocument()
      }
      fireEvent.click(screen.getByRole('button', { name: 'Next' }))
      await waitFor(() =>
        expect(
          view.requests.some(
            (url) => url.searchParams.get('cursor') === 'page-2'
          )
        ).toBe(true)
      )
      await waitFor(() => expect(view.client.isFetching()).toBe(0))
      view.requests.length = 0
      fireEvent.change(screen.getByRole('combobox', { name: 'User' }), {
        target: { value: page === 'admin logs' ? '8' : '7' },
      })
      fireEvent.change(screen.getByRole('combobox', { name: 'Model' }), {
        target: { value: 'gpt-4' },
      })
      await act(async () => {})
      expect(view.requests).toEqual([])
      expect(screen.getByRole('button', { name: 'Previous' })).toBeEnabled()
      fireEvent.click(screen.getByRole('button', { name: 'Query' }))
      await waitFor(() => expect(view.client.isFetching()).toBe(0))
      const logs = view.requests.filter((url) =>
        url.pathname.includes('/billing/logs/')
      )
      expect(logs).toHaveLength(1)
      expect(logs[0].searchParams.has('cursor')).toBe(false)
      expect(logs[0].searchParams.get('user_id')).toBe(
        page === 'admin logs' ? '8' : '7'
      )
      expect(logs[0].searchParams.get('model_name')).toBe('gpt-4')
      view.unmount()
      view.client.clear()
    }
  )

  test.each(['admin logs', 'current logs'])(
    '%s reloads a previously visited continuation after Query even if the server returns the same cursor',
    async (page) => {
      const view = await renderPage(page)
      fireEvent.click(screen.getByRole('button', { name: 'Next' }))
      await waitFor(() => expect(view.client.isFetching()).toBe(0))
      expect(
        view.requests.filter((url) => url.searchParams.has('cursor'))
      ).toHaveLength(1)
      view.requests.length = 0
      fireEvent.click(screen.getByRole('button', { name: 'Previous' }))
      fireEvent.click(screen.getByRole('button', { name: 'Next' }))
      await act(async () => {})
      expect(view.requests).toEqual([])
      fireEvent.click(screen.getByRole('button', { name: 'Query' }))
      await waitFor(() => expect(view.client.isFetching()).toBe(0))
      expect(screen.getByRole('button', { name: 'Previous' })).toBeDisabled()
      view.requests.length = 0
      fireEvent.click(screen.getByRole('button', { name: 'Next' }))
      await waitFor(() =>
        expect(
          view.requests.filter((url) => url.searchParams.has('cursor'))
        ).toHaveLength(1)
      )
      await waitFor(() => expect(view.client.isFetching()).toBe(0))
      view.unmount()
      view.client.clear()
    }
  )

  test('ready billing data does not poll or refetch when the network reconnects', async () => {
    vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval'] })
    const view = await renderPage('current billing')
    view.requests.length = 0
    await act(async () => {
      await vi.advanceTimersByTimeAsync(60000)
    })
    act(() => {
      onlineManager.setOnline(false)
      onlineManager.setOnline(true)
      focusManager.setFocused(true)
    })
    await act(async () => {})
    expect(view.requests).toEqual([])
    view.unmount()
    view.client.clear()
  })

  test('a pending refresh ignores repeated clicks and captures the conditions at submission', async () => {
    const view = await renderPage('current billing')
    const pending = deferredOrganizationResponse()
    view.get.mockImplementationOnce(() => pending.promise)
    view.requests.length = 0
    openCustomPeriod()
    const start = screen.getByLabelText(/^Start date/)
    fireEvent.change(start, { target: { value: '2026-10-10' } })
    fireEvent.click(screen.getByRole('button', { name: 'Query' }))
    await waitFor(() =>
      expect(screen.getByRole('button', { name: 'Query' })).toBeDisabled()
    )
    fireEvent.click(screen.getByRole('button', { name: 'Query' }))
    fireEvent.change(start, { target: { value: '2026-10-11' } })
    await act(async () =>
      pending.resolve({
        data: { success: true, data: { status: 'ready', payload } },
      })
    )
    await waitFor(() => expect(view.client.isFetching()).toBe(0))
    // The intercepted request does not go through the fixture's recording callback.
    expect(
      view.get.mock.calls.filter(([path]) =>
        path.includes('start_timestamp=1791561600')
      )
    ).toHaveLength(1)
    expect(
      view.get.mock.calls.some(([path]) =>
        path.includes('start_timestamp=1791648000')
      )
    ).toBe(false)
    expect(start).toHaveValue('2026-10-11')
    expect(screen.getByRole('status')).toHaveTextContent('Filters changed.')
    view.unmount()
    view.client.clear()
  })

  test('Retry uses submitted conditions after a failed refresh even while other conditions are being edited', async () => {
    const view = await renderPage('current billing')
    view.get.mockRejectedValueOnce(new Error('service unavailable'))
    fireEvent.click(screen.getByRole('button', { name: 'Query' }))
    await screen.findAllByText('service unavailable')
    await waitFor(() => expect(view.client.isFetching()).toBe(0))
    fireEvent.change(screen.getByRole('combobox', { name: 'Model' }), {
      target: { value: 'gpt-4' },
    })
    view.requests.length = 0
    fireEvent.click(screen.getAllByRole('button', { name: 'Retry' })[0])
    await waitFor(() => expect(view.requests).toHaveLength(1))
    expect(view.requests[0].searchParams.has('model_name')).toBe(false)
    expect(screen.getByRole('status')).toHaveTextContent('Filters changed.')
    view.unmount()
    view.client.clear()
  })

  test('billing and log tabs keep independent drafts without querying on tab return', async () => {
    const view = await renderPage('admin billing')
    openCustomPeriod()
    fireEvent.change(screen.getByLabelText(/^Start date/), {
      target: { value: '2026-10-10' },
    })
    view.requests.length = 0
    fireEvent.click(screen.getByRole('tab', { name: 'Logs' }))
    await waitFor(() => expect(view.client.isFetching()).toBe(0))
    openCustomPeriod()
    expect(screen.getByLabelText(/^Start date/)).toHaveValue('')
    expect(view.requests).toHaveLength(2)
    expect(
      view.requests.every((url) => !url.searchParams.has('start_timestamp'))
    ).toBe(true)
    view.requests.length = 0
    fireEvent.click(screen.getByRole('tab', { name: 'Billing' }))
    await act(async () => {})
    openCustomPeriod()
    expect(screen.getByLabelText(/^Start date/)).toHaveValue('2026-10-10')
    expect(view.requests).toEqual([])
    view.unmount()
    view.client.clear()
  })

  test('an old organization response cannot replace the new organization result or filters', async () => {
    const view = await renderPage('admin billing')
    const pending = deferredOrganizationResponse()
    view.get.mockImplementationOnce(() => pending.promise)
    openCustomPeriod()
    fireEvent.change(screen.getByLabelText(/^Start date/), {
      target: { value: '2026-10-10' },
    })
    fireEvent.click(screen.getByRole('button', { name: 'Query' }))
    await waitFor(() => expect(view.client.isFetching()).toBe(1))
    view.rerender(
      <I18nextProvider i18n={view.i18n}>
        <QueryClientProvider client={view.client}>
          <AdminOrganizationDetailPage id={2} />
        </QueryClientProvider>
      </I18nextProvider>
    )
    fireEvent.click(await screen.findByRole('tab', { name: 'Billing' }))
    await screen.findByRole('group', { name: 'Period mode' })
    await act(async () =>
      pending.resolve({
        data: {
          success: true,
          data: {
            status: 'ready',
            payload: {
              ...payload,
              members: [
                {
                  user_id: 99,
                  username: 'old-organization-member',
                  total_quota: 0,
                },
              ],
            },
          },
        },
      })
    )
    await waitFor(() => expect(view.client.isFetching()).toBe(0))
    openCustomPeriod()
    expect(screen.getByLabelText(/^Start date/)).toHaveValue('2026-10-01')
    expect(screen.getByLabelText(/^End date/)).toHaveValue('2026-10-18')
    expect(
      screen.queryByText('Filters changed. Click Query to apply.')
    ).not.toBeInTheDocument()
    expect(
      screen.queryByText('old-organization-member')
    ).not.toBeInTheDocument()
    view.unmount()
    view.client.clear()
  })

  test('switching organizations cancels the old automatic target and ignores its late result', async () => {
    vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval'] })
    const view = await renderPage('admin billing')
    view.get.mockResolvedValueOnce({
      data: {
        success: true,
        data: {
          status: 'building',
          snapshot_id: 7,
          revision: 1,
          range_start: payload.range_start,
          range_end: payload.range_end,
          slice_done: 0,
          slice_total: 1,
        },
      },
    })
    fireEvent.click(screen.getByRole('button', { name: 'Query' }))
    await waitFor(() => expect(view.client.isFetching()).toBe(0))
    const pending = deferredOrganizationResponse()
    view.get.mockReturnValueOnce(pending.promise)
    await act(async () => {
      await vi.advanceTimersByTimeAsync(6000)
    })
    await waitFor(() => expect(view.client.isFetching()).toBe(1))
    const signal = view.get.mock.calls.at(-1)?.[1]?.signal
    view.rerender(
      <I18nextProvider i18n={view.i18n}>
        <QueryClientProvider client={view.client}>
          <AdminOrganizationDetailPage id={2} />
        </QueryClientProvider>
      </I18nextProvider>
    )
    fireEvent.click(await screen.findByRole('tab', { name: 'Billing' }))
    await waitFor(() => expect(view.client.isFetching()).toBe(0))
    expect(signal?.aborted).toBe(true)
    await act(async () => {
      pending.resolve({
        data: {
          success: true,
          data: {
            status: 'ready',
            payload: {
              ...payload,
              members: [
                {
                  user_id: 99,
                  username: 'old-tracking-member',
                  total_quota: 0,
                },
              ],
            },
          },
        },
      })
      await vi.advanceTimersByTimeAsync(60000)
    })
    expect(screen.queryByText('old-tracking-member')).not.toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'By month' })).toBeEnabled()
    view.unmount()
    view.client.clear()
  })

  test.each([
    ['current billing', 'building'],
    ['admin billing', 'building'],
    ['current billing', 'queued'],
    ['admin billing', 'queued'],
  ] as const)(
    '%s follows a %s target automatically, pins its cutoff and stops when ready',
    async (page, status) => {
      vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval'] })
      const view = await renderPage(page)
      view.get.mockResolvedValueOnce({
        data: {
          success: true,
          data: {
            status,
            snapshot_id: status === 'building' ? 7 : 0,
            revision: 1,
            range_start: 1788278400,
            range_end: payload.range_end,
            slice_done: 0,
            slice_total: 1,
          },
        },
      })
      openCustomPeriod()
      fireEvent.change(screen.getByLabelText(/^Start date/), {
        target: { value: '2026-09-02' },
      })
      fireEvent.click(screen.getByRole('button', { name: 'Query' }))
      await waitFor(() => expect(view.client.isFetching()).toBe(0))
      expect(screen.queryByText('Usage trend')).not.toBeInTheDocument()
      expect(screen.getByRole('button', { name: 'Export' })).toBeDisabled()
      view.requests.length = 0
      vi.mocked(Date.now).mockReturnValue(Date.parse('2026-10-18T09:00:00Z'))
      await act(async () => {
        await vi.advanceTimersByTimeAsync(6000)
      })
      await screen.findByText('Usage trend')
      expect(view.requests).toHaveLength(1)
      expect(view.requests[0].searchParams.get('start_timestamp')).toBe(
        '1788278400'
      )
      expect(view.requests[0].searchParams.get('end_timestamp')).toBe(
        String(payload.range_end)
      )
      expect(view.requests[0].searchParams.get('snapshot_id')).toBe(
        status === 'building' ? '7' : null
      )
      expect(view.requests[0].searchParams.has('refresh')).toBe(false)
      expect(screen.getByRole('button', { name: 'Export' })).toBeEnabled()
      await act(async () => {
        await vi.advanceTimersByTimeAsync(60000)
      })
      expect(view.requests).toHaveLength(1)
      view.unmount()
      view.client.clear()
    }
  )

  test('the initial page load follows a pending snapshot without a Query click', async () => {
    vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval'] })
    const view = await renderPage('current billing', 'building')
    expect(screen.queryByText('Usage trend')).not.toBeInTheDocument()
    await act(async () => {
      await vi.advanceTimersByTimeAsync(6000)
    })
    await screen.findByText('Usage trend')
    expect(view.requests).toHaveLength(2)
    expect(view.requests[1].searchParams.get('end_timestamp')).toBe(
      String(payload.range_end)
    )
    await act(async () => {
      await vi.advanceTimersByTimeAsync(60000)
    })
    expect(view.requests).toHaveLength(2)
    view.unmount()
    view.client.clear()
  })

  test('filtered data and its unfiltered directory each finish without a second click', async () => {
    vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval'] })
    const view = await renderPage('current billing')
    const original = view.get.getMockImplementation()
    if (!original) throw new Error('Request fixture is missing')
    const pendingScopes = new Set(['gpt-4', ''])
    view.get.mockImplementation(async (...args) => {
      const response = await original(...args)
      const url = new URL(String(args[0]), 'http://localhost')
      const scope = url.searchParams.get('model_name') ?? ''
      if (
        url.pathname.endsWith('/billing/usage') &&
        pendingScopes.delete(scope)
      ) {
        return {
          data: {
            success: true,
            data: {
              status: 'building',
              snapshot_id: scope ? 8 : 9,
              revision: 1,
              range_start: payload.range_start,
              range_end: payload.range_end,
              slice_done: 0,
              slice_total: 1,
            },
          },
        }
      }
      return response
    })
    fireEvent.change(screen.getByRole('combobox', { name: 'Model' }), {
      target: { value: 'gpt-4' },
    })
    view.requests.length = 0
    fireEvent.click(screen.getByRole('button', { name: 'Query' }))
    await waitFor(() => expect(view.client.isFetching()).toBe(0))
    expect(view.requests).toHaveLength(2)
    await act(async () => {
      await vi.advanceTimersByTimeAsync(6000)
    })
    await screen.findByText('Usage trend')
    expect(screen.getByRole('combobox', { name: 'Model' })).toBeEnabled()
    expect(view.requests).toHaveLength(4)
    const follows = view.requests.slice(2)
    expect(
      follows.filter((url) => url.searchParams.has('model_name'))
    ).toHaveLength(1)
    expect(
      follows.every(
        (url) =>
          url.searchParams.get('end_timestamp') === String(payload.range_end)
      )
    ).toBe(true)
    expect(follows.every((url) => !url.searchParams.has('refresh'))).toBe(true)
    view.unmount()
    view.client.clear()
  })

  test('a hidden billing tab stops tracking and resumes its submitted target on return', async () => {
    vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval'] })
    const view = await renderPage('admin billing')
    view.get.mockResolvedValueOnce({
      data: {
        success: true,
        data: {
          status: 'building',
          snapshot_id: 7,
          revision: 1,
          range_start: payload.range_start,
          range_end: payload.range_end,
          slice_done: 0,
          slice_total: 1,
        },
      },
    })
    fireEvent.click(screen.getByRole('button', { name: 'Query' }))
    await waitFor(() => expect(view.client.isFetching()).toBe(0))
    fireEvent.click(screen.getByRole('tab', { name: 'Logs' }))
    await waitFor(() => expect(view.client.isFetching()).toBe(0))
    view.requests.length = 0
    await act(async () => {
      await vi.advanceTimersByTimeAsync(60000)
    })
    expect(view.requests).toEqual([])
    fireEvent.click(screen.getByRole('tab', { name: 'Billing' }))
    await act(async () => {
      await vi.advanceTimersByTimeAsync(6000)
    })
    await screen.findByText('Usage trend')
    expect(view.requests).toHaveLength(1)
    expect(view.requests[0].searchParams.get('snapshot_id')).toBe('7')
    expect(view.requests[0].searchParams.get('end_timestamp')).toBe(
      String(payload.range_end)
    )
    view.unmount()
    view.client.clear()
  })

  test('tracking uses the pending target cutoff instead of the previous published payload cutoff', async () => {
    vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval'] })
    const view = await renderPage('current billing')
    const target = payload.range_end + 300
    view.get.mockResolvedValueOnce({
      data: {
        success: true,
        data: {
          status: 'building',
          snapshot_id: 7,
          revision: 2,
          range_start: payload.range_start,
          range_end: target,
          slice_done: 0,
          slice_total: 1,
          payload,
        },
      },
    })
    fireEvent.click(screen.getByRole('button', { name: 'Query' }))
    await waitFor(() => expect(view.client.isFetching()).toBe(0))
    view.requests.length = 0
    await act(async () => {
      await vi.advanceTimersByTimeAsync(6000)
    })
    expect(view.requests).toHaveLength(1)
    expect(view.requests[0].searchParams.get('end_timestamp')).toBe(
      String(target)
    )
    view.unmount()
    view.client.clear()
  })

  test('an empty waiting bucket does not create an endless task tracker', async () => {
    vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval'] })
    const view = await renderPage('current billing')
    view.get.mockResolvedValueOnce({
      data: {
        success: true,
        data: {
          status: 'queued',
          snapshot_id: 0,
          revision: 0,
          range_start: payload.range_end,
          range_end: payload.range_end,
          slice_done: 0,
          slice_total: 0,
          queue_reason: 'waiting for the first completed time bucket',
        },
      },
    })
    fireEvent.click(screen.getByRole('button', { name: 'Query' }))
    await waitFor(() => expect(view.client.isFetching()).toBe(0))
    view.requests.length = 0
    await act(async () => {
      await vi.advanceTimersByTimeAsync(60000)
    })
    expect(view.requests).toEqual([])
    view.unmount()
    view.client.clear()
  })

  test.each(['failed', 'paused', 'invalidated'] as const)(
    'automatic tracking stops on %s',
    async (status) => {
      vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval'] })
      const view = await renderPage('current billing')
      view.get.mockResolvedValueOnce({
        data: {
          success: true,
          data: {
            status,
            snapshot_id: 7,
            revision: 1,
            range_start: payload.range_start,
            range_end: payload.range_end,
            slice_done: 0,
            slice_total: 1,
          },
        },
      })
      fireEvent.click(screen.getByRole('button', { name: 'Query' }))
      await waitFor(() => expect(view.client.isFetching()).toBe(0))
      view.requests.length = 0
      await act(async () => {
        await vi.advanceTimersByTimeAsync(60000)
      })
      expect(view.requests).toEqual([])
      view.unmount()
      view.client.clear()
    }
  )

  test('tracking stops after a network failure and Retry resumes the submitted target', async () => {
    vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval'] })
    const view = await renderPage('current billing')
    view.get.mockResolvedValueOnce({
      data: {
        success: true,
        data: {
          status: 'building',
          snapshot_id: 7,
          revision: 1,
          range_start: payload.range_start,
          range_end: payload.range_end,
          slice_done: 0,
          slice_total: 1,
        },
      },
    })
    fireEvent.click(screen.getByRole('button', { name: 'Query' }))
    await waitFor(() => expect(view.client.isFetching()).toBe(0))
    view.get.mockRejectedValueOnce(new Error('tracking unavailable'))
    const calls = view.get.mock.calls.length
    await act(async () => {
      await vi.advanceTimersByTimeAsync(6000)
    })
    await screen.findAllByText('tracking unavailable')
    await act(async () => {
      await vi.advanceTimersByTimeAsync(60000)
    })
    expect(view.get.mock.calls).toHaveLength(calls + 1)
    fireEvent.click(screen.getAllByRole('button', { name: 'Retry' })[0])
    await screen.findByText('Usage trend')
    expect(view.get.mock.calls.at(-1)?.[0]).toContain(
      `end_timestamp=${payload.range_end}`
    )
    view.unmount()
    view.client.clear()
  })

  test('leaving the page aborts an automatic follow-up and cancels further tracking', async () => {
    vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval'] })
    const view = await renderPage('current billing')
    view.get.mockResolvedValueOnce({
      data: {
        success: true,
        data: {
          status: 'building',
          snapshot_id: 7,
          revision: 1,
          range_start: payload.range_start,
          range_end: payload.range_end,
          slice_done: 0,
          slice_total: 1,
        },
      },
    })
    fireEvent.click(screen.getByRole('button', { name: 'Query' }))
    await waitFor(() => expect(view.client.isFetching()).toBe(0))
    const pending = deferredOrganizationResponse()
    view.get.mockReturnValueOnce(pending.promise)
    await act(async () => {
      await vi.advanceTimersByTimeAsync(6000)
    })
    await waitFor(() => expect(view.client.isFetching()).toBe(1))
    const signal = view.get.mock.calls.at(-1)?.[1]?.signal
    expect(signal?.aborted).toBe(false)
    view.unmount()
    expect(signal?.aborted).toBe(true)
    const calls = view.get.mock.calls.length
    await act(async () => {
      pending.resolve({
        data: { success: true, data: { status: 'ready', payload } },
      })
      await vi.advanceTimersByTimeAsync(60000)
    })
    expect(view.get.mock.calls).toHaveLength(calls)
    view.client.clear()
  })

  test.each(['invoice current', 'invoice admin'])(
    '%s polls invoice status for the submitted period and fetches the body only on completion',
    async (page) => {
      vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval'] })
      const view = await renderPage(page, 'invoice generating')
      expect(await screen.findByText('Generating...')).toBeVisible()
      expect(
        screen.getByText(/Missing dates: 2026-10-01 – 2026-10-17/)
      ).toBeVisible()
      expect(screen.queryByText('$0.0577')).not.toBeInTheDocument()
      expect(view.requests).toHaveLength(1)
      openCustomPeriod()
      fireEvent.change(screen.getByLabelText(/^Start date/), {
        target: { value: '2026-10-10' },
      })
      await act(async () => {
        await vi.advanceTimersByTimeAsync(2000)
      })
      expect(view.requests).toHaveLength(2)
      expect(view.requests[1].pathname).toBe(
        `${view.requests[0].pathname}/status`
      )
      expect(view.requests[0].searchParams.get('view')).toBe('overview')
      expect(view.requests[1].search).toBe(
        '?start_date=2026-10-01&end_date=2026-10-17'
      )
      expect(
        await screen.findByText('Aggregating model usage · 25%')
      ).toBeVisible()
      expect(screen.queryByText('$0.0577')).not.toBeInTheDocument()
      await act(async () => {
        await vi.advanceTimersByTimeAsync(2000)
      })
      expect(view.requests).toHaveLength(4)
      expect(view.requests[2].href).toBe(view.requests[1].href)
      expect(view.requests[3].href).toBe(view.requests[0].href)
      expect(await screen.findByText('$0.0577')).toBeVisible()
      expect(screen.queryByText('Generating...')).not.toBeInTheDocument()
      expect(screen.getByLabelText(/^Start date/)).toHaveValue('2026-10-10')
      await act(async () => {
        await vi.advanceTimersByTimeAsync(60000)
      })
      expect(view.requests).toHaveLength(4)
      view.unmount()
      view.client.clear()
    }
  )

  test('a partial invoice shows the covered subtotal and gaps and offers a marked review copy and existing originals only', async () => {
    vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval'] })
    const view = await renderPage('invoice admin', 'invoice partial')
    expect(await screen.findByText('$0.0577')).toBeVisible()
    expect(
      screen.getAllByRole('row', {
        name: /Covered consumption subtotal 0\.0577/,
      })
    ).toHaveLength(2)
    expect(screen.queryByRole('columnheader', { name: 'Total' })).toBeNull()
    expect(
      screen.getByText('2026-10-01 – 2026-10-04, 2026-10-06 – 2026-10-12')
    ).toBeVisible()
    expect(
      screen.getByText('2026-10-05, 2026-10-13 – 2026-10-17')
    ).toBeVisible()
    expect(screen.getByText(/2026-10-12 23:59:59/)).toBeVisible()
    expect(screen.getByText(/Invoice data needs review/)).toBeVisible()
    expect(
      screen.getByRole('button', { name: 'Force recalculation' })
    ).toBeEnabled()
    expect(
      screen.getByText(/Confirmed tasks awaiting settlement: 2/)
    ).toBeVisible()
    expect(screen.queryByText('Consumption total')).toBeNull()
    expect(screen.queryByText('Expenses awaiting confirmation')).toBeNull()
    expect(screen.queryByText('No invoice usage in this period')).toBeNull()
    expect(screen.queryByText('Generating...')).toBeNull()
    await act(async () => {
      await vi.advanceTimersByTimeAsync(60000)
    })
    expect(view.requests).toHaveLength(1)
    fireEvent.click(screen.getByRole('button', { name: 'Export' }))
    const dialog = within(
      await screen.findByRole('dialog', { name: 'Export bill' })
    )
    expect(
      dialog.getByRole('option', { name: /Partial invoice review copy/ })
    ).toBeVisible()
    expect(
      dialog.getByRole('option', { name: /Official original INV-101/ })
    ).toBeVisible()
    expect(dialog.getAllByRole('option')).toHaveLength(2)
    expect(
      dialog.getByText(/2026-10-05, 2026-10-13 – 2026-10-17/)
    ).toBeVisible()
    expect(dialog.getByRole('button', { name: 'Start export' })).toBeEnabled()
    view.unmount()
    view.client.clear()
  })

  test('an invoice with no covered days shows no amount and allows recalculation without polling', async () => {
    vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval'] })
    const view = await renderPage('invoice current', 'invoice unavailable')
    expect(
      await screen.findByText('No summarized invoice data yet')
    ).toBeVisible()
    expect(
      screen.getByText(/Missing dates: 2026-10-01 – 2026-10-17/)
    ).toBeVisible()
    expect(screen.queryByText(/\$0/)).toBeNull()
    expect(screen.queryByText('No invoice usage in this period')).toBeNull()
    expect(screen.queryByText('Generating...')).toBeNull()
    expect(
      screen.getByRole('button', { name: 'Force recalculation' })
    ).toBeEnabled()
    expect(screen.getByRole('button', { name: 'Export' })).toBeDisabled()
    await act(async () => {
      await vi.advanceTimersByTimeAsync(60000)
    })
    expect(view.requests).toHaveLength(1)
    view.unmount()
    view.client.clear()
  })

  test('an invoice without progress pauses status checks until the next manual query', async () => {
    vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval'] })
    const view = await renderPage('invoice current', 'invoice stalled')
    expect(await screen.findByText('Generating...')).toBeVisible()
    await act(async () => {
      await vi.advanceTimersByTimeAsync(120000)
    })
    expect(await screen.findByText(/Automatic updates paused/)).toBeVisible()
    const requests = view.requests.length
    await act(async () => {
      await vi.advanceTimersByTimeAsync(60000)
    })
    expect(view.requests).toHaveLength(requests)
    expect(
      view.requests
        .slice(1)
        .every((url) => url.pathname.endsWith('/invoice/status'))
    ).toBe(true)
    fireEvent.click(screen.getByRole('button', { name: 'Query' }))
    expect(await screen.findByText('$0.0577')).toBeVisible()
    expect(screen.queryByText(/Automatic updates paused/)).toBeNull()
    view.unmount()
    view.client.clear()
  })

  test('a timed out invoice waits for confirmed recalculation before polling the same period', async () => {
    vi.mocked(Date.now).mockReturnValue(Date.parse('2026-12-01T08:00:00Z'))
    vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval'] })
    const view = await renderPage('invoice admin', 'invoice timeout')
    const post = vi.spyOn(api, 'post').mockResolvedValue({
      data: {
        success: true,
        data: {
          generation_status: 'generating',
          progress_version: 'published-v1',
        },
      },
    })
    expect(
      await screen.findByText(/Invoice generation timed out/)
    ).toBeVisible()
    expect(
      screen.getByText(/Missing dates: 2026-11-01 – 2026-11-30/)
    ).toBeVisible()
    expect(screen.queryByRole('button', { name: 'Retry' })).toBeNull()
    expect(screen.queryByText('No invoice usage in this period')).toBeNull()
    expect(screen.getByRole('button', { name: 'Export' })).toBeDisabled()
    await act(async () => {
      await vi.advanceTimersByTimeAsync(60000)
    })
    expect(view.requests).toHaveLength(1)
    fireEvent.click(screen.getByRole('button', { name: 'Force recalculation' }))
    const confirm = await screen.findByRole('button', {
      name: 'Confirm recalculation',
    })
    expect(post).not.toHaveBeenCalled()
    fireEvent.click(confirm)
    expect(await screen.findByText('Generating...')).toBeVisible()
    expect(post).toHaveBeenCalledWith(
      '/api/admin/organizations/1/invoice/recalculate?start_date=2026-11-01&end_date=2026-11-30',
      { expected_token: 'failed-generation' }
    )
    await act(async () => {
      await vi.advanceTimersByTimeAsync(2000)
    })
    expect(await screen.findByText('$0.0577')).toBeVisible()
    expect(view.requests).toHaveLength(3)
    expect(view.requests[1].pathname).toBe(
      '/api/admin/organizations/1/invoice/status'
    )
    expect(view.requests[2].href).toBe(view.requests[0].href)
    expect(screen.getByRole('button', { name: 'Export' })).toBeEnabled()
    view.unmount()
    view.client.clear()
  })

  test('recalculation refreshes a retained daily invoice when its replacement is published', async () => {
    vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval'] })
    const view = await renderPage('invoice current')
    expect(await screen.findByText('$0.0577')).toBeVisible()
    const original = view.get.getMockImplementation()
    if (!original) throw new Error('Request fixture is missing')
    const build = { status: 'generating', stage: 'pending' }
    const pending = {
      success: true,
      data: {
        generation_status: 'ready',
        progress_version: 'published-v1',
        coverage: { status: 'complete', as_of: 1792252799 },
        gross_total_amount_usd: '0.0577',
        period: { start_date: '2026-10-01', end_date: '2026-10-17' },
        accounts: [],
        category_rows: [],
        model_rows: [],
        build,
      },
    }
    let replacementReady = false
    view.get.mockImplementation(async (...args) => {
      const response = (await original(...args)) as {
        data: { success: boolean; data: Record<string, unknown> }
      }
      if (String(args[0]).includes('/invoice/status?')) {
        return {
          data: {
            success: true,
            data: {
              generating: true,
              version: replacementReady ? 'published-v2' : 'published-v1',
              build,
            },
          },
        }
      }
      if (!String(args[0]).includes('/invoice?')) return response
      return {
        data: {
          ...response.data,
          data: replacementReady
            ? { ...response.data.data, gross_total_amount_usd: '0.1200' }
            : { ...response.data.data, build },
        },
      }
    })
    vi.spyOn(api, 'post').mockResolvedValue({ data: pending })

    fireEvent.click(screen.getByRole('button', { name: 'Force recalculation' }))
    fireEvent.click(
      await screen.findByRole('button', { name: 'Confirm recalculation' })
    )
    await waitFor(() =>
      expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument()
    )
    expect(screen.getByText('$0.0577')).toBeVisible()
    expect(screen.getByText(/Showing the last published result/)).toBeVisible()
    const before = view.requests.length
    await act(async () => {
      await vi.advanceTimersByTimeAsync(2000)
    })
    expect(view.requests).toHaveLength(before + 1)
    expect(screen.getByText('$0.0577')).toBeVisible()

    replacementReady = true
    await act(async () => {
      await vi.advanceTimersByTimeAsync(2000)
    })
    expect(await screen.findByText('$0.1200')).toBeVisible()
    await act(async () => {
      await vi.advanceTimersByTimeAsync(60000)
    })
    expect(view.requests).toHaveLength(before + 3)
    expect(view.requests.slice(before).map((url) => url.pathname)).toEqual([
      '/api/organization/current/invoice/status',
      '/api/organization/current/invoice/status',
      '/api/organization/current/invoice',
    ])
    view.unmount()
    view.client.clear()
  })

  test('returning to the invoice tab preserves its submitted period and pending edits without querying', async () => {
    const view = await renderPage('admin billing')
    fireEvent.click(screen.getByRole('tab', { name: 'Invoice' }))
    await waitFor(() => expect(view.client.isFetching()).toBe(0))
    fireEvent.click(screen.getByRole('button', { name: 'Previous month' }))
    fireEvent.click(screen.getByRole('button', { name: 'Query' }))
    await waitFor(() => expect(view.client.isFetching()).toBe(0))
    openCustomPeriod()
    fireEvent.change(screen.getByLabelText(/^Start date/), {
      target: { value: '2026-09-10' },
    })
    fireEvent.click(screen.getByRole('tab', { name: 'Billing' }))
    await waitFor(() => expect(view.client.isFetching()).toBe(0))
    view.requests.length = 0
    fireEvent.click(screen.getByRole('tab', { name: 'Invoice' }))
    await act(async () => {})
    expect(screen.getByLabelText(/^Start date/)).toHaveValue('2026-09-10')
    expect(screen.getByText('2026-09-01 – 2026-09-30')).toBeVisible()
    expect(view.requests).toEqual([])
    view.unmount()
    view.client.clear()
  })

  test('Query reloads the option directory and preserves a selected model missing from the updated directory', async () => {
    const view = await renderPage('current billing')
    fireEvent.change(screen.getByRole('combobox', { name: 'Model' }), {
      target: { value: 'gpt-4' },
    })
    view.requests.length = 0
    view.get.mockImplementation(async (path) => {
      const url = new URL(path, 'http://localhost')
      view.requests.push(url)
      const directoryPayload = {
        ...payload,
        models: [{ model_name: 'gpt-5', total_quota: 0, request_count: 1 }],
      }
      return {
        data: {
          success: true,
          data: {
            status: 'ready',
            payload: url.searchParams.has('model_name')
              ? payload
              : directoryPayload,
          },
        },
      }
    })
    fireEvent.click(screen.getByRole('button', { name: 'Query' }))
    await waitFor(() =>
      expect(screen.getByRole('option', { name: 'gpt-5' })).toBeInTheDocument()
    )
    expect(view.requests).toHaveLength(2)
    expect(screen.getByRole('combobox', { name: 'Model' })).toHaveValue('gpt-4')
    view.unmount()
    view.client.clear()
  })

  test('Query stays locked until the entire request round settles when one request fails', async () => {
    const view = await renderPage('current billing')
    const directory = deferredOrganizationResponse()
    view.get.mockRejectedValueOnce(new Error('statistics unavailable'))
    view.get.mockImplementationOnce(() => directory.promise)
    openCustomPeriod()
    fireEvent.change(screen.getByLabelText(/^Start date/), {
      target: { value: '2026-10-10' },
    })
    fireEvent.change(screen.getByRole('combobox', { name: 'Model' }), {
      target: { value: 'gpt-4' },
    })
    fireEvent.click(screen.getByRole('button', { name: 'Query' }))
    await screen.findByText('statistics unavailable')
    expect(screen.getByRole('button', { name: 'Query' })).toBeDisabled()
    await act(async () =>
      directory.resolve({
        data: { success: true, data: { status: 'ready', payload } },
      })
    )
    await waitFor(() =>
      expect(screen.getByRole('button', { name: 'Query' })).toBeEnabled()
    )
    view.unmount()
    view.client.clear()
  })
})
