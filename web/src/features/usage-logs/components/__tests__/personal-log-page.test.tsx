import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import {
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
  RouterProvider,
} from '@tanstack/react-router'
import {
  act,
  cleanup,
  render,
  renderHook,
  screen,
  waitFor,
  within,
} from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import i18next from 'i18next'
import type { ReactNode } from 'react'
import { afterEach, expect, test, vi } from 'vitest'

import { SectionPageLayout } from '@/components/layout'
import { api } from '@/lib/api'
import { ROLE } from '@/lib/roles'
import { useAuthStore } from '@/stores/auth-store'
import { useSystemConfigStore } from '@/stores/system-config-store'

import { usageLogSchema } from '../../data/schema'
import { usePersonalLogPage } from '../../lib/personal-log-page'
import { UsageLogsProvider } from '../usage-logs-provider'
import { UsageLogsTable } from '../usage-logs-table'

afterEach(() => {
  cleanup()
  vi.restoreAllMocks()
  useAuthStore.setState(useAuthStore.getInitialState(), true)
  useSystemConfigStore.setState(useSystemConfigStore.getInitialState(), true)
  localStorage.clear()
})

test('reads bounded latest pages, retains order and forwards exact request IDs', async () => {
  const request = vi.spyOn(api, 'get')
  const response = (requestId: string, nextCursor = '') => ({
    data: {
      success: true,
      data: {
        items: [{ id: 1, request_id: requestId }],
        record_keys: [requestId],
        next_cursor: nextCursor,
      },
    },
  })
  request
    .mockResolvedValueOnce(response('first', 'after-first'))
    .mockResolvedValueOnce(response('older'))
    .mockResolvedValueOnce(response('just-written', 'after-new'))
    .mockResolvedValueOnce(response('find-this'))

  const client = new QueryClient()
  const { result, rerender } = renderHook(
    ({ requestId }: { requestId?: string }) =>
      usePersonalLogPage({
        enabled: true,
        userId: 42,
        pageSize: 20,
        searchParams: { requestId },
        columnFilters: [],
      }),
    {
      initialProps: { requestId: undefined as string | undefined },
      wrapper: ({ children }: { children: ReactNode }) => (
        <QueryClientProvider client={client}>{children}</QueryClientProvider>
      ),
    }
  )
  await waitFor(() => expect(result.current.canGoNext).toBe(true))
  expect(request.mock.calls[0]?.[0]).toBe(
    '/api/log/self/page?page_size=20&cursor='
  )

  act(() => result.current.next())
  await waitFor(() => expect(result.current.canGoBack).toBe(true))
  expect(result.current.query.data?.rows[0]?.record_key).toBe('older')
  expect(request.mock.calls[1]?.[0]).toContain('cursor=after-first')

  act(() => result.current.previous())
  await waitFor(() => expect(result.current.canGoBack).toBe(false))
  expect(request).toHaveBeenCalledTimes(2)

  act(() => result.current.refresh())
  await waitFor(() =>
    expect(result.current.query.data?.rows[0]?.record_key).toBe('just-written')
  )
  expect(request).toHaveBeenCalledTimes(3)

  rerender({ requestId: 'find-this' })
  await waitFor(() =>
    expect(result.current.query.data?.rows[0]?.request_id).toBe('find-this')
  )
  expect(request.mock.calls[3]?.[0]).toContain('request_id=find-this')
  expect(
    request.mock.calls.every(([url]) => !url.includes('start_timestamp'))
  ).toBe(true)
})

test('evicting the first page keeps its signed snapshot when returning from older records', async () => {
  const client = new QueryClient()
  const request = vi.spyOn(api, 'get').mockImplementation(async (url) => ({
    data: {
      success: true,
      data: {
        snapshot: 'bound',
        items: [],
        record_keys: [],
        next_cursor: url.includes('cursor=older') ? '' : 'older',
      },
    },
  }))
  const { result } = renderHook(
    () =>
      usePersonalLogPage({
        enabled: true,
        isAdmin: true,
        userId: 42,
        role: ROLE.ADMIN,
        asOf: 1770000000000000,
        pageSize: 20,
        searchParams: {},
        columnFilters: [],
      }),
    {
      wrapper: ({ children }: { children: ReactNode }) => (
        <QueryClientProvider client={client}>{children}</QueryClientProvider>
      ),
    }
  )
  await waitFor(() => expect(result.current.canGoNext).toBe(true))
  act(() => result.current.next())
  await waitFor(() => expect(result.current.canGoBack).toBe(true))
  client.removeQueries({ type: 'inactive' })
  act(() => result.current.previous())
  await waitFor(() => expect(result.current.canGoBack).toBe(false))
  expect(request.mock.calls[2]?.[0]).toContain('snapshot=bound')
})

function renderLogs(
  options: {
    admin?: boolean
    singlePage?: boolean
    failCount?: boolean
    entry?: string
    cursorFailure?: 'disabled' | 'missing' | 'busy' | 'forbidden'
    failStats?: boolean
  } = {}
) {
  useAuthStore.getState().auth.setUser({
    id: 42,
    username: 'tester',
    role: options.admin ? ROLE.ADMIN : ROLE.USER,
  })
  const logCalls: string[] = []
  const log = usageLogSchema.parse({
    id: 1,
    user_id: 42,
    type: 2,
    created_at: 1788840000,
    content: '',
    request_id: 'find-this',
  })
  vi.spyOn(api, 'get').mockImplementation(async (url) => {
    if (url === '/api/status') {
      return {
        data: { success: true, data: { personal_log_cursor_enabled: true } },
      }
    }
    if (url.startsWith('/api/log')) logCalls.push(url)
    if (url === '/api/group/' || url === '/api/subscription/admin/plans') {
      return { data: { success: true, data: [] } }
    }
    if (
      url.startsWith('/api/log/self/page?') ||
      url.startsWith('/api/log/page?')
    ) {
      switch (options.cursorFailure) {
        case 'disabled':
          return {
            data: {
              success: false,
              message_key: 'Personal log pagination is unavailable',
            },
          }
        case 'missing':
          if (url.includes('cursor=after-first')) {
            throw { response: { status: 404 } }
          }
          break
        case 'busy':
          return {
            data: {
              success: false,
              message_key: 'The log service is busy. Please try again.',
            },
          }
        case 'forbidden':
          throw {
            response: { status: 403, data: { message: 'Access denied' } },
          }
      }
      return {
        data: {
          success: true,
          data: {
            items: [
              {
                ...log,
                model_name: url.includes('cursor=after-first')
                  ? 'older-result'
                  : 'cursor-result',
              },
            ],
            record_keys: ['stable-row'],
            next_cursor:
              options.singlePage || url.includes('cursor=after-first')
                ? ''
                : 'after-first',
            snapshot: 'signed-snapshot',
          },
        },
      }
    }
    if (url.startsWith('/api/log/self?') || url.startsWith('/api/log?')) {
      if (options.failCount) {
        return { data: { success: false, message_key: 'Failed to query logs' } }
      }
      return {
        data: {
          success: true,
          data: {
            items: [{ ...log, model_name: 'legacy-result' }],
            total: 237,
          },
        },
      }
    }
    if (
      url.startsWith('/api/log/self/stat?') ||
      url.startsWith('/api/log/stat?')
    ) {
      if (options.failStats) {
        return {
          data: { success: false, message_key: 'Failed to query statistics' },
        }
      }
      return {
        data: { success: true, data: { rpm: 7, tpm: 1234567, quota: 5 } },
      }
    }
    return { data: { success: true, data: {} } }
  })

  const root = createRootRoute()
  const auth = createRoute({ getParentRoute: () => root, id: '_authenticated' })
  const logs = createRoute({
    getParentRoute: () => auth,
    path: '/usage-logs/$section',
    component: () => (
      <SectionPageLayout fixedContent>
        <SectionPageLayout.Content>
          <UsageLogsTable logCategory='common' />
        </SectionPageLayout.Content>
      </SectionPageLayout>
    ),
    validateSearch: (search: Record<string, unknown>) => search,
  })
  const router = createRouter({
    routeTree: root.addChildren([auth.addChildren([logs])]),
    history: createMemoryHistory({
      initialEntries: [options.entry ?? '/usage-logs/common'],
    }),
  })
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  })
  render(
    <QueryClientProvider client={client}>
      <UsageLogsProvider>
        <RouterProvider router={router} />
      </UsageLogsProvider>
    </QueryClientProvider>
  )
  return logCalls
}

test('admin opens a bounded first page before requesting only minute rates, then reuses the snapshot across pages and statistics', async () => {
  const calls = renderLogs({
    admin: true,
    entry: '/usage-logs/common?model=demo&username=alice&channel=4',
  })
  const user = userEvent.setup()
  await screen.findByText('RPM')
  expect(calls).toHaveLength(2)
  const first = new URL(calls[0], 'http://localhost')
  expect(first.pathname).toBe('/api/log/page')
  expect(first.searchParams.get('start_timestamp')).toMatch(/^\d+$/)
  expect(first.searchParams.get('end_timestamp')).toMatch(/^\d+$/)
  expect(calls[1]).toContain('rates_only=true')
  await user.click(screen.getByRole('button', { name: 'Next' }))
  await screen.findAllByText('older-result')
  expect(calls[2]).toContain('cursor=after-first')
  await user.click(screen.getByRole('button', { name: 'Previous' }))
  await screen.findAllByText('cursor-result')
  expect(calls).toHaveLength(3)
  await user.click(
    screen.getByRole('button', {
      name: 'Calculate statistics for selected range',
    })
  )
  await waitFor(() => expect(calls).toHaveLength(4))
  expect(calls[3]).not.toContain('rates_only=true')
  expect(calls[3]).toContain('/api/log/stat?')
  for (const call of calls) {
    const params = new URL(call, 'http://localhost').searchParams
    expect(params.get('username')).toBe('alice')
    expect(params.get('channel')).toBe('4')
    expect(params.get('model_name')).toBe('demo')
    expect(params.get('as_of')).toBe(first.searchParams.get('as_of'))
    expect(params.get('start_timestamp')).toBe(
      first.searchParams.get('start_timestamp')
    )
  }
  expect(calls[1]).toContain('snapshot=signed-snapshot')
  expect(calls[3]).toContain('snapshot=signed-snapshot')
})

test('counting gives the desktop total and page buttons space alongside quick paging', async () => {
  renderLogs({ admin: true })
  const user = userEvent.setup()
  await screen.findByText('RPM')
  await user.click(
    screen.getByRole('button', { name: 'Show total and page numbers' })
  )
  await screen.findByRole('button', { name: 'Back to quick paging' })
  const pager = screen.getByRole('navigation', { name: 'Page' })
  // jsdom cannot measure the width of an inline-size query container.
  expect(pager).toHaveClass('grow', 'basis-sm')
  const total = within(pager).getByText('237')
  expect(total).toBeVisible()
  // Long totals and page numbers must wrap inside the available space.
  expect(pager).toContainElement(total.closest('.flex-wrap'))
  expect(within(pager).getByRole('combobox')).toBeVisible()
  await user.click(within(pager).getByRole('button', { name: /Go to page 3/ }))
  await waitFor(() =>
    expect(
      within(pager).getByRole('button', { name: 'Go to next page' })
    ).toBeDisabled()
  )
})

test('returning to the first numbered page reuses the count for the same snapshot', async () => {
  const calls = renderLogs({ admin: true })
  const user = userEvent.setup()
  await screen.findByText('RPM')
  await user.click(
    screen.getByRole('button', { name: 'Show total and page numbers' })
  )
  await user.click(
    await screen.findByRole('button', { name: 'Go to next page' })
  )
  await waitFor(() => expect(calls[3]).toContain('p=2'))
  const previous = screen.getByRole('button', { name: 'Go to previous page' })
  await user.click(previous)
  await waitFor(() => expect(previous).toBeDisabled())
  const pager = screen.getByRole('navigation', { name: 'Page' })
  expect(within(pager).getByText('237')).toBeVisible()
  expect(calls.filter((url) => url.startsWith('/api/log?'))).toHaveLength(2)
})

test('counting on mobile keeps the total and current page with both arrows', async () => {
  const original = window.matchMedia
  vi.spyOn(window, 'matchMedia').mockImplementation((query) => ({
    ...original(query),
    matches: query === '(max-width: 640px)',
  }))
  renderLogs({ admin: true })
  const user = userEvent.setup()
  const count = await screen.findByRole('button', {
    name: 'Show total and page numbers',
  })
  await waitFor(() => expect(count).toBeEnabled())
  await user.click(count)
  const pager = within(await screen.findByRole('navigation', { name: 'Page' }))
  expect(await pager.findByText(/237/)).toBeVisible()
  expect(pager.getByText('1 / 12')).toBeVisible()
  await user.click(pager.getByRole('button', { name: 'Go to next page' }))
  expect(await pager.findByText('2 / 12')).toBeVisible()
  expect(
    pager.getByRole('button', { name: 'Go to previous page' })
  ).toBeEnabled()
})

test('admin requests a count explicitly and can return to latest records from a numbered page', async () => {
  const calls = renderLogs({ admin: true })
  const user = userEvent.setup()
  await screen.findByText('RPM')
  await user.click(
    screen.getByRole('button', { name: 'Show total and page numbers' })
  )
  await screen.findAllByText('legacy-result')
  expect(calls[2]).toMatch(/^\/api\/log\?/)
  expect(calls[2]).toContain('snapshot=signed-snapshot')
  await user.click(screen.getByRole('button', { name: 'Go to next page' }))
  await waitFor(() => expect(calls[3]).toContain('p=2'))
  expect(calls[3]).toContain('snapshot=signed-snapshot')
  expect(calls.filter((url) => url.includes('/stat?'))).toHaveLength(1)
  await user.click(screen.getByRole('button', { name: 'Back to quick paging' }))
  await screen.findAllByText('cursor-result')
  await user.click(screen.getByRole('button', { name: 'Refresh latest' }))
  await screen.findAllByText('cursor-result')
  expect(calls[4]).toMatch(/^\/api\/log\/page\?/)
  expect(calls[4]).not.toContain('snapshot=')
})

test('admin count failure keeps the current cursor page and allows retry', async () => {
  const calls = renderLogs({ admin: true, failCount: true })
  await screen.findByText('RPM')
  const count = screen.getByRole('button', {
    name: 'Show total and page numbers',
  })
  await userEvent.click(count)
  await waitFor(() => expect(calls).toHaveLength(3))
  expect(await screen.findByText('Failed to query logs')).toBeVisible()
  expect(screen.getAllByText('cursor-result').length).toBeGreaterThan(0)
  await waitFor(() => expect(count).toBeEnabled())
  await userEvent.click(count)
  await waitFor(() => expect(calls).toHaveLength(4))
})

test('resizing starts on the first page of the same snapshot without another rates query', async () => {
  const calls = renderLogs({ admin: true })
  const user = userEvent.setup()
  await screen.findByText('RPM')
  await user.click(screen.getByRole('button', { name: 'Next' }))
  await screen.findAllByText('older-result')
  await user.click(screen.getByRole('combobox', { name: 'Rows per page' }))
  await user.click(await screen.findByRole('option', { name: '20' }))
  await screen.findAllByText('cursor-result')
  expect(calls).toHaveLength(4)
  const resized = new URL(calls[3], 'http://localhost').searchParams
  expect(resized.get('cursor')).toBe('')
  expect(resized.get('snapshot')).toBe('signed-snapshot')
  expect(resized.get('page_size')).toBe('20')
})

test('admin shows the exact total on a single page without another request', async () => {
  const calls = renderLogs({ admin: true, singlePage: true })
  await screen.findByText('RPM')
  expect(screen.getByText('Total 1')).toBeVisible()
  expect(screen.getByRole('button', { name: 'Next' })).toBeDisabled()
  expect(calls).toHaveLength(2)
})

test('the minute token count uses the selected language without extra API reads', async () => {
  const calls = renderLogs({ admin: true })
  await screen.findByText('RPM')
  const languages = {
    zhCN: '1,234,567',
    zhTW: '1,234,567',
    en: '1,234,567',
    fr: '1\u202f234\u202f567',
    ru: '1\u00a0234\u00a0567',
    ja: '1,234,567',
    vi: '1.234.567',
    invalid_locale: Intl.NumberFormat().format(1234567),
  }
  const original = i18next.language
  const added: string[] = []
  try {
    for (const [language, expected] of Object.entries(languages)) {
      if (!i18next.hasResourceBundle(language, 'translation')) {
        i18next.addResourceBundle(language, 'translation', { TPM: 'TPM' })
        added.push(language)
      }
      await act(async () => {
        await i18next.changeLanguage(language)
      })
      expect(
        screen.getByText(expected, { normalizer: (text) => text })
      ).toBeVisible()
    }
    expect(calls).toHaveLength(2)
  } finally {
    await act(async () => {
      await i18next.changeLanguage(original)
    })
    for (const language of added) {
      i18next.removeResourceBundle(language, 'translation')
    }
  }
})

test('a new search on a numbered page cancels that mode and only requests the new filter', async () => {
  const calls = renderLogs({
    admin: true,
    entry: '/usage-logs/common?page=2&pageSize=20',
  })
  const user = userEvent.setup()
  await screen.findAllByText('legacy-result')
  await user.type(screen.getByPlaceholderText('Model Name'), 'gpt-one{Enter}')
  await screen.findByText('RPM')
  expect(calls.filter((url) => url.startsWith('/api/log?'))).toHaveLength(1)
  const pages = calls.filter((url) => url.startsWith('/api/log/page?'))
  expect(pages).toHaveLength(1)
  expect(pages[0]).toContain('model_name=gpt-one')
  expect(pages[0]).toContain('page_size=20')
})

test('an unavailable admin cursor falls back without requesting range statistics', async () => {
  const calls = renderLogs({ admin: true, cursorFailure: 'disabled' })
  await screen.findAllByText('legacy-result')
  expect(calls).toHaveLength(2)
  expect(calls[0]).toMatch(/^\/api\/log\/page\?/)
  expect(calls[1]).toMatch(/^\/api\/log\?/)
})

test('an admin cursor timeout does not start a count or a statistics request', async () => {
  const calls = renderLogs({ admin: true, cursorFailure: 'busy' })
  await screen.findAllByText('Failed to load logs')
  expect(calls).toHaveLength(1)
  expect(calls[0]).toMatch(/^\/api\/log\/page\?/)
})

test('an old page-number link keeps its position without starting statistics', async () => {
  const calls = renderLogs({ admin: true, entry: '/usage-logs/common?page=2' })
  await screen.findAllByText('legacy-result')
  expect(calls).toHaveLength(1)
  expect(calls[0]).toContain('p=2')
})

test('opens and refreshes the latest page without reading statistics until requested', async () => {
  const calls = renderLogs()
  const user = userEvent.setup()
  await screen.findAllByText('cursor-result')
  expect(calls).toHaveLength(1)
  const initial = new URL(calls[0], 'http://localhost')
  expect(initial.pathname).toBe('/api/log/self/page')
  expect(initial.searchParams.get('view')).toBe('usage')
  expect(initial.searchParams.get('page_size')).toBe('100')
  expect(initial.searchParams.get('cursor')).toBe('')
  expect(initial.searchParams.get('as_of')).toMatch(/^\d{16}$/)

  await user.click(screen.getByRole('button', { name: 'Refresh latest' }))
  await waitFor(() => expect(calls).toHaveLength(2))
  const refreshed = new URL(calls[1], 'http://localhost').searchParams
  expect(Number(refreshed.get('as_of'))).toBeGreaterThan(
    Number(initial.searchParams.get('as_of'))
  )

  await user.click(
    screen.getByRole('button', {
      name: 'Calculate statistics for selected range',
    })
  )
  await screen.findByText('RPM')
  expect(calls[2]).toMatch(/^\/api\/log\/self\/stat\?/)
  const stats = new URL(calls[2], 'http://localhost').searchParams
  expect(stats.get('as_of')).toBe(refreshed.get('as_of'))
  expect(stats.get('view')).toBe('usage')
})

test('falls back at first load when the receiving node disables cursor paging', async () => {
  const calls = renderLogs({
    entry: '/usage-logs/common?requestId=find-this&pageSize=20',
    cursorFailure: 'disabled',
  })
  await screen.findAllByText('legacy-result')
  expect(calls).toHaveLength(2)
  expect(calls[0]).toMatch(/^\/api\/log\/self\/page\?/)
  expect(calls[1]).toMatch(/^\/api\/log\/self\?/)
  const filters = new URL(calls[1], 'http://localhost').searchParams
  expect(filters.get('request_id')).toBe('find-this')
  expect(filters.get('page_size')).toBe('20')
  expect(screen.queryByRole('button', { name: 'Refresh latest' })).toBeNull()
})

test('falls back when the next page reaches a node without the cursor route', async () => {
  const calls = renderLogs({ cursorFailure: 'missing' })
  await screen.findAllByText('cursor-result')
  await userEvent.click(screen.getByRole('button', { name: 'Next' }))
  await screen.findAllByText('legacy-result')
  expect(calls).toHaveLength(3)
  expect(calls[1]).toContain('cursor=after-first')
  expect(calls[2]).toMatch(/^\/api\/log\/self\?/)
})

test.each(['busy', 'forbidden'] as const)(
  'keeps cursor mode when the request is %s',
  async (cursorFailure) => {
    const calls = renderLogs({ cursorFailure })
    await screen.findAllByText('Failed to load logs')
    expect(calls).toHaveLength(1)
    expect(screen.getByRole('button', { name: 'Refresh latest' })).toBeEnabled()
  }
)

test('shows a requested statistics failure while leaving the current page visible', async () => {
  renderLogs({ failStats: true })
  await screen.findAllByText('cursor-result')
  await userEvent.click(
    screen.getByRole('button', {
      name: 'Calculate statistics for selected range',
    })
  )
  await screen.findByText('Failed to query statistics')
  expect(screen.queryByText('RPM')).toBeNull()
  expect(screen.getAllByText('cursor-result').length).toBeGreaterThan(0)
})
