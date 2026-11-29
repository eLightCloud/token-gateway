import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import {
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
  RouterProvider,
} from '@tanstack/react-router'
import { render, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { expect, it, vi } from 'vitest'

import { downloadBillingReport } from '@/features/billing-export/download'
import { api } from '@/lib/api'
import { ROLE } from '@/lib/roles'
import {
  Route,
  beforeLoadReconciliation,
} from '@/routes/_authenticated/reconciliation'
import { useAuthStore } from '@/stores/auth-store'

import { ChannelBillPage } from '../components/channel-bill-page'

vi.mock('@/features/billing-export/download', { spy: true })

it('uses the same consumption scope for the channel directory, details, history and export', async () => {
  const scrollTo = vi.spyOn(window, 'scrollTo').mockImplementation(() => {})
  const endpoint = '/api/reconciliation/transactions/channel-bill'
  const month = { from: 1793462400, until: 1796054400 }
  const pastMonth = { from: 1790784000, until: month.from }
  const totals = {
    amount: '60',
    records: 120,
    prompt_tokens: 50,
    completion_tokens: 20,
  }
  const group = { ...totals, channel_id: 0, channel: '', model: 'Model A' }
  const paramsOf = (url: string) =>
    new URL(url, 'http://localhost').searchParams
  const exportDetails = vi.mocked(downloadBillingReport).mockResolvedValue()
  const post = vi.spyOn(api, 'post').mockResolvedValue({
    data: { success: true, data: { ready: true } },
  })
  const get = vi.spyOn(api, 'get').mockImplementation(async (url, config) => {
    expect(config?.params ?? {}).not.toHaveProperty('source')
    if (url === endpoint) {
      const params = config?.params as {
        from: number
        until: number
        view: 'groups' | 'entries'
      }
      return {
        data: {
          success: true,
          data: {
            ...params,
            totals,
            version: 'channel-version',
            as_of: 1794000000,
            groups: params.view === 'groups' ? [group] : [],
            entries:
              params.view === 'entries'
                ? [
                    {
                      ...group,
                      key: 1,
                      at: 1794000000,
                      request_id: 'request-1',
                    },
                  ]
                : [],
            more: false,
          },
        },
      }
    }
    if (url === `${endpoint}/catalog`) {
      return { data: { success: true, data: [] } }
    }
    if (url === `${endpoint}/history`) {
      return {
        data: {
          success: true,
          data: { items: [{ ...pastMonth, totals }], more: false },
        },
      }
    }
    throw new Error(`Unexpected request: ${url}`)
  })
  const root = createRootRoute()
  const authenticated = createRoute({
    getParentRoute: () => root,
    id: '_authenticated',
  })
  const reconciliation = createRoute({
    getParentRoute: () => authenticated,
    path: 'reconciliation',
  })
  const page = createRoute({
    getParentRoute: () => reconciliation,
    path: '/',
    validateSearch: Route.options.validateSearch,
    beforeLoad: beforeLoadReconciliation,
    component: ChannelBillPage,
  })
  const router = createRouter({
    routeTree: root.addChildren([
      authenticated.addChildren([reconciliation.addChildren([page])]),
    ]),
    history: createMemoryHistory({
      initialEntries: [
        `/reconciliation?perspective=upstream&start=${month.from}&end=${month.until}&channelSource=calls&channelVersion=old&page=3`,
      ],
    }),
  })
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  })
  const originalUser = useAuthStore.getState().auth.user
  useAuthStore.getState().auth.setUser({
    id: 1,
    role: ROLE.SUPER_ADMIN,
    username: 'root',
  })
  const user = userEvent.setup()
  const rendered = render(
    <QueryClientProvider client={client}>
      <RouterProvider router={router} />
    </QueryClientProvider>
  )
  try {
    const table = await screen.findByRole('table')
    expect(paramsOf(router.state.location.href).has('channelSource')).toBe(
      false
    )
    expect(screen.getAllByRole('table')).toHaveLength(1)
    expect(screen.queryByRole('tab', { name: 'Bill history' })).toBeNull()
    expect(
      screen.getByText('Consumption amount', { selector: 'dt' })
        .nextElementSibling
    ).toHaveTextContent('$60.00')
    expect(
      screen.getByText('Records', { selector: 'dt' }).nextElementSibling
    ).toHaveTextContent('120')
    expect(
      screen.getByText('Input Tokens', { selector: 'dt' }).nextElementSibling
    ).toHaveTextContent('50')
    expect(
      screen.getByText('Output Tokens', { selector: 'dt' }).nextElementSibling
    ).toHaveTextContent('20')
    expect(screen.getByText(/^Data as of /)).toBeVisible()
    expect(screen.queryByText('Total organizations')).toBeNull()
    for (const name of [
      'Customer consumption',
      'Channel tests',
      'Upstream calls',
    ]) {
      expect(screen.queryByRole('button', { name })).toBeNull()
    }
    expect(get).toHaveBeenCalledWith(
      endpoint,
      expect.objectContaining({
        params: expect.objectContaining({
          ...month,
          view: 'groups',
          page: 1,
          version: undefined,
        }),
      })
    )
    await user.click(
      within(table).getByRole('button', { name: 'Unassigned channel' })
    )
    expect(await screen.findByText('request-1')).toBeVisible()
    expect(screen.getByRole('tab', { name: 'Bill history' })).toBeVisible()
    expect(
      screen.getByText('Consumption amount', { selector: 'dt' })
    ).toBeVisible()
    expect(get).toHaveBeenCalledWith(
      endpoint,
      expect.objectContaining({
        params: expect.objectContaining({
          channel_id: 0,
          view: 'entries',
          ...month,
        }),
      })
    )
    await user.click(screen.getByRole('tab', { name: 'Channel summary' }))
    await user.click(await screen.findByRole('button', { name: 'Model A' }))
    expect(await screen.findByText('request-1')).toBeVisible()
    await user.click(screen.getByRole('button', { name: 'Export' }))
    const dialog = await screen.findByRole('dialog')
    expect(
      within(dialog).getByRole('option', { name: 'Consumption details · CSV' })
    ).toHaveProperty('selected', true)
    await user.click(
      within(dialog).getByRole('button', { name: 'Start export' })
    )
    await waitFor(() => expect(exportDetails).toHaveBeenCalledTimes(1))
    const downloadParams = paramsOf(exportDetails.mock.calls[0][0])
    expect(Object.fromEntries(downloadParams)).toEqual({
      from: String(month.from),
      until: String(month.until),
      as_of: '1794000000',
      version: 'channel-version',
      file: 'details',
      channel_id: '0',
      prepared: 'true',
    })
    await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull())

    await user.click(screen.getByRole('tab', { name: 'Bill history' }))
    const pastMonthButton = await screen.findByRole('button', {
      name: '2026-10',
    })
    expect(get).toHaveBeenCalledWith(
      `${endpoint}/history`,
      expect.objectContaining({ params: { channel_id: 0, page: 1 } })
    )
    await user.click(pastMonthButton)
    expect(await screen.findByText('request-1')).toBeVisible()
    expect(screen.getByLabelText('Billing period')).toHaveValue('2026-10')

    await user.click(screen.getByRole('link', { name: 'Back' }))
    expect(
      await screen.findByRole('button', { name: 'Unassigned channel' })
    ).toBeVisible()
    expect(screen.queryByText('request-1')).toBeNull()
    expect(screen.getByLabelText('Billing period')).toHaveValue('2026-10')
    expect(
      get.mock.calls.some(
        ([url]) => url === '/api/reconciliation/transactions/overview'
      )
    ).toBe(false)
  } finally {
    rendered.unmount()
    client.clear()
    get.mockRestore()
    post.mockRestore()
    exportDetails.mockReset()
    scrollTo.mockRestore()
    useAuthStore.getState().auth.setUser(originalUser)
  }
})
