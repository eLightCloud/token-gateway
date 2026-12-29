import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import {
  act,
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { createInstance } from 'i18next'
import { I18nextProvider } from 'react-i18next'
import { afterEach, expect, test, vi } from 'vitest'

import en from '@/i18n/locales/en.json'
import zh from '@/i18n/locales/zh.json'
import { api } from '@/lib/api'
import { useAuthStore } from '@/stores/auth-store'

import { OrganizationInvoicePanel } from '../invoice'

const category = {
  category_key: 'gpt',
  category_name: 'GPT',
  models: ['gpt-4o'],
  gross_amount_usd: '2',
}
const model = {
  model_name: 'gpt-4o',
  share_percent: '100.0',
  gross_amount_usd: '2',
}
const account = { user_id: 7, gross_amount_usd: '2' }
const details = {
  version: 'v1',
  category_rows: [{ ...category, account_amounts: [account] }],
  model_rows: [{ ...model, account_amounts: [account] }],
  discounts: {
    status: 'complete',
    rows: [
      {
        user_id: 7,
        model: 'discounted-model',
        source: 'organization',
        ratio: 500000,
        base_quota: 2000000,
        charged_quota: 1000000,
      },
    ],
  },
}
const changed = 'The invoice has changed. Refresh it before loading details.'
const show = 'Show account and discount details'

async function renderInvoice(organizationId?: number, additionalRows = 0) {
  vi.spyOn(Date, 'now').mockReturnValue(Date.parse('2026-10-18T08:00:00Z'))
  useAuthStore.getState().auth.setUser({ id: 1, username: 'tester', role: 100 })
  const requests: URL[] = []
  const loadDetails = vi.fn(async (): Promise<unknown> => ({
    success: true,
    data: details,
  }))
  const overview = {
    generation_status: 'ready',
    overview_only: true,
    coverage: { status: 'complete', as_of: 1792252799 },
    expense_coverage: { status: 'complete' },
    export: { version: 'v1', kind: 'review', quota_per_usd: '500000' },
    gross_total_amount_usd: '2',
    accounts: [
      {
        ...account,
        username: 'alice',
        financials: { reconciliation_status: 'unavailable' },
      },
    ],
    category_rows: [category],
    model_rows: [model],
  }
  for (let index = 1; index <= additionalRows; index++) {
    overview.accounts.push({
      ...overview.accounts[0],
      user_id: account.user_id + index,
      username: `user-${index}`,
      gross_amount_usd: '0',
    })
    overview.category_rows.push({
      category_key: `category-${index}`,
      category_name: `Category ${index}`,
      models: [`model-${index}`],
      gross_amount_usd: '0',
    })
    overview.model_rows.push({
      model_name: `model-${index}`,
      share_percent: '0.0',
      gross_amount_usd: '0',
    })
  }
  vi.spyOn(api, 'get').mockImplementation(async (path) => {
    const url = new URL(path, 'http://localhost')
    if (url.pathname.endsWith('/originals')) {
      return { data: { success: true, data: [] } }
    }
    requests.push(url)
    if (url.searchParams.get('view') === 'details') {
      return { data: await loadDetails() }
    }
    const period = {
      start_date: url.searchParams.get('start_date'),
      end_date: url.searchParams.get('end_date'),
    }
    return {
      data: {
        success: true,
        data: { ...overview, period, export: { ...overview.export } },
      },
    }
  })
  const i18n = createInstance()
  await i18n.init({ lng: 'en', resources: { en, zhCN: zh } })
  const client = new QueryClient()
  const panel = (id?: number) => (
    <I18nextProvider i18n={i18n}>
      <QueryClientProvider client={client}>
        <OrganizationInvoicePanel organizationId={id} />
      </QueryClientProvider>
    </I18nextProvider>
  )
  const view = render(panel(organizationId))
  await screen.findByText('$2.0000')
  return { requests, loadDetails, overview, panel, i18n, ...view }
}

afterEach(() => {
  vi.restoreAllMocks()
  useAuthStore.getState().auth.setUser(null)
})

test('shows totals and shares before loading the account columns and discount rows once per period', async () => {
  const view = await renderInvoice(1)
  const user = userEvent.setup()
  expect(view.requests.map((url) => url.searchParams.get('view'))).toEqual([
    'overview',
  ])
  expect(screen.getByRole('cell', { name: 'alice' })).toBeVisible()
  expect(screen.queryByRole('button', { name: 'Next page' })).toBeNull()
  expect(
    screen.getByRole('row', { name: 'gpt-4o 2.0000 100.0%' })
  ).toBeVisible()
  expect(screen.queryByRole('columnheader', { name: 'alice' })).toBeNull()
  expect(screen.queryByText('Discount reconciliation')).toBeNull()
  const toggle = screen.getByRole('button', { name: show, expanded: false })
  toggle.focus()
  await user.keyboard('{Enter}')
  expect(toggle).toHaveAttribute('aria-expanded', 'true')
  expect(await screen.findByText('discounted-model')).toBeVisible()
  expect(screen.getAllByRole('columnheader', { name: 'alice' })).toHaveLength(2)
  expect(
    screen.getByRole('row', { name: 'gpt-4o 2.0000 2.0000 100.0%' })
  ).toBeVisible()
  expect(view.requests[1].pathname).toBe('/api/admin/organizations/1/invoice')
  expect(Object.fromEntries(view.requests[1].searchParams)).toEqual({
    start_date: '2026-10-01',
    end_date: '2026-10-17',
    view: 'details',
    version: 'v1',
  })
  fireEvent.click(
    screen.getByRole('button', { name: 'Hide account and discount details' })
  )
  expect(screen.queryByText('discounted-model')).toBeNull()
  fireEvent.click(screen.getByRole('button', { name: show }))
  expect(await screen.findByText('discounted-model')).toBeVisible()
  fireEvent.click(screen.getByRole('button', { name: 'Previous month' }))
  fireEvent.click(screen.getByRole('button', { name: 'Query' }))
  expect(await screen.findByRole('button', { name: show })).toBeVisible()
  expect(screen.queryByText('discounted-model')).toBeNull()
  expect(view.loadDetails).toHaveBeenCalledTimes(1)
})

test('the account summary pages independently and returns to page one for a new publication', async () => {
  const view = await renderInvoice(1, 20)
  const user = userEvent.setup()
  const pager = within(
    screen.getByRole('navigation', { name: 'Account financial summary' })
  )
  const next = pager.getByRole('button', { name: 'Next page' })
  const previous = pager.getByRole('button', { name: 'Previous page' })
  expect(previous).toBeDisabled()
  expect(pager.getByText('Page 1 of 2')).toBeVisible()
  expect(screen.getByText('user-19')).toBeVisible()
  expect(screen.queryByText('user-20')).toBeNull()

  next.focus()
  await user.keyboard('{Enter}')
  expect(next).toBeDisabled()
  expect(screen.getByText('user-20')).toBeVisible()
  expect(screen.queryByText('alice')).toBeNull()
  expect(screen.getByText('GPT')).toBeVisible()
  await act(() => view.i18n.changeLanguage('zhCN'))
  expect(pager.getByText('第 2 页，共 2 页')).toBeVisible()
  expect(previous).toHaveAccessibleName('上一页')
  expect(next).toHaveAccessibleName('下一页')
  await act(() => view.i18n.changeLanguage('en'))
  await user.click(previous)
  expect(screen.getByText('alice')).toBeVisible()
  await user.click(next)
  expect(view.requests).toHaveLength(1)

  view.overview.export.version = 'v2'
  fireEvent.click(screen.getByRole('button', { name: 'Query' }))
  expect(await screen.findByText('alice')).toBeVisible()
  expect(screen.queryByText('user-20')).toBeNull()
})

test('paging category and model rows retains the published totals and leaves the account page unchanged', async () => {
  const view = await renderInvoice(undefined, 20)
  for (const name of [
    'Model category consumption summary',
    'AI model usage summary',
  ]) {
    const pager = within(screen.getByRole('navigation', { name }))
    fireEvent.click(pager.getByRole('button', { name: 'Next page' }))
  }
  expect(screen.getByText('alice')).toBeVisible()
  expect(screen.getByText('Category 20')).toBeVisible()
  expect(
    screen.getByRole('row', { name: 'model-20 0.0000 0.0%' })
  ).toBeVisible()
  expect(screen.getByRole('row', { name: 'Total 2.0000' })).toBeVisible()
  expect(screen.getByRole('row', { name: 'Total 2.0000 100.0%' })).toBeVisible()
  expect(screen.getByText('$2.0000')).toBeVisible()
  expect(view.requests).toHaveLength(1)
})

test('the expanded discount report exposes later records without loading the details again', async () => {
  const view = await renderInvoice(1)
  view.loadDetails.mockResolvedValueOnce({
    success: true,
    data: {
      ...details,
      discounts: {
        status: 'complete',
        rows: Array.from({ length: 21 }, (_, index) => ({
          ...details.discounts.rows[0],
          model: `discounted-${index}`,
        })),
      },
    },
  })
  fireEvent.click(screen.getByRole('button', { name: show }))
  expect(await screen.findByText('discounted-19')).toBeVisible()
  fireEvent.click(screen.getByRole('button', { name: 'Next page' }))
  expect(screen.getByText('discounted-20')).toBeVisible()
  expect(screen.queryByText('discounted-0')).toBeNull()
  expect(view.requests).toHaveLength(2)
})

test('keeps the overview on failure, retries details only and clears details on organization change', async () => {
  const view = await renderInvoice()
  let resolveRequest!: (response: unknown) => void
  view.loadDetails.mockReturnValueOnce(
    new Promise((resolve) => {
      resolveRequest = resolve
    })
  )
  fireEvent.click(screen.getByRole('button', { name: show }))
  expect(await screen.findByText('Loading invoice details...')).toBeVisible()
  expect(
    screen.getByRole('row', { name: 'gpt-4o 2.0000 100.0%' })
  ).toBeVisible()
  resolveRequest({ success: false, message: 'Temporary error' })
  expect(await screen.findByText('Temporary error')).toBeVisible()
  expect(screen.getByText('$2.0000')).toBeVisible()
  fireEvent.click(screen.getByRole('button', { name: 'Retry' }))
  expect(await screen.findByText('discounted-model')).toBeVisible()
  expect(view.requests[1].pathname).toBe('/api/organization/current/invoice')
  expect(view.requests[2].href).toBe(view.requests[1].href)
  view.rerender(view.panel(2))
  expect(await screen.findByRole('button', { name: show })).toBeVisible()
  expect(screen.queryByText('discounted-model')).toBeNull()
  expect(view.loadDetails).toHaveBeenCalledTimes(2)
})

test('a new publication for the same period discards the old columns and requires a fresh request', async () => {
  const view = await renderInvoice(1)
  fireEvent.click(screen.getByRole('button', { name: show }))
  expect(await screen.findByText('discounted-model')).toBeVisible()
  view.overview.export.version = 'v2'
  fireEvent.click(screen.getByRole('button', { name: 'Query' }))
  const toggle = await screen.findByRole('button', {
    name: show,
    expanded: false,
  })
  expect(screen.queryByText('discounted-model')).toBeNull()
  expect(view.loadDetails).toHaveBeenCalledTimes(1)
  view.loadDetails.mockResolvedValueOnce({
    success: true,
    data: { ...details, version: 'v2' },
  })
  fireEvent.click(toggle)
  expect(await screen.findByText('discounted-model')).toBeVisible()
  expect(view.requests.at(-1)?.searchParams.get('version')).toBe('v2')
})

test.each([
  { success: false, message: changed },
  { success: true, data: { ...details, version: 'v2' } },
])(
  'rejects expired details and refreshes only the overview on request ($success)',
  async (response) => {
    const view = await renderInvoice(1)
    view.loadDetails.mockResolvedValueOnce(response)
    fireEvent.click(screen.getByRole('button', { name: show }))
    expect(await screen.findByText(changed)).toBeVisible()
    expect(screen.queryByText('discounted-model')).toBeNull()
    view.overview.export.version = 'v2'
    fireEvent.click(screen.getByRole('button', { name: 'Refresh results' }))
    await waitFor(() => expect(view.requests).toHaveLength(3))
    expect(view.requests[2].href).toBe(view.requests[0].href)
    expect(await screen.findByRole('button', { name: show })).toBeVisible()
    expect(view.loadDetails).toHaveBeenCalledTimes(1)
  }
)
