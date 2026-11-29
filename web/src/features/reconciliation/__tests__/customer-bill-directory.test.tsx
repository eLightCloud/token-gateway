import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import {
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
  RouterProvider,
} from '@tanstack/react-router'
import {
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { expect, it, vi } from 'vitest'

import * as billingExport from '@/features/billing-export/download'
import { api } from '@/lib/api'
import { getBeijingMonthUnixRange } from '@/lib/beijing-time'

import { CustomerBillPage } from '../components/customer-bill-page'
import type { CustomerBillCustomer } from '../customer-bill-api'

it('filters directory amounts by billing month and preserves the period when viewing a bill', async () => {
  const scrollTo = vi.spyOn(window, 'scrollTo').mockImplementation(() => {})
  const now = vi
    .spyOn(Date, 'now')
    .mockReturnValue(Date.parse('2026-11-29T02:00:00Z'))
  const direct: CustomerBillCustomer = {
    id: 1,
    username: 'direct-customer',
    display_name: 'Direct account',
    kind: 'direct',
    disabled: false,
    deleted: false,
  }
  const agent: CustomerBillCustomer = {
    ...direct,
    id: 2,
    username: 'agent',
    display_name: 'Agent procurement account',
    kind: 'agent',
  }
  const resellerCustomer: CustomerBillCustomer = {
    ...direct,
    id: 3,
    username: 'agency-customer',
    display_name: 'Agency customer',
    kind: 'agent_customer',
    deleted: true,
  }
  const endpoint = '/api/reconciliation/transactions/customer-bill'
  const month = getBeijingMonthUnixRange()
  const previousStart = Date.parse('2026-09-30T16:00:00Z') / 1000
  const previousEnd = Date.parse('2026-10-31T16:00:00Z') / 1000
  const issued = { version: 'customer-v1-original01234567', as_of: previousEnd }
  const download = vi
    .spyOn(billingExport, 'downloadBillingReport')
    .mockResolvedValue(undefined)
  const directWithAmounts = {
    ...direct,
    amounts: { opening: '100', consumption: '35.01234567', closing: '69.5' },
  }
  let failSearchAmounts = true
  let openedBill = false
  const get = vi.spyOn(api, 'get').mockImplementation(async (url, config) => {
    const params = config?.params as
      | {
          p?: number
          keyword?: string
          from?: number
          until?: number
          transaction_kind?: string
          transaction_reference?: string
        }
      | undefined
    if (url === '/api/reconciliation/transactions/overview') {
      return {
        data: {
          success: true,
          data: {
            customers: 19,
            agents: 2,
            organizations: 4,
            channels: 7,
            consumption: params?.from === previousStart ? '80' : '120',
            records: 34,
          },
        },
      }
    }
    if (url === `${endpoint}/customers`) {
      if (params?.from !== undefined) {
        if (params.keyword === '#1') {
          if (failSearchAmounts) throw new Error('Amounts unavailable')
          return {
            data: {
              success: true,
              data: { items: [directWithAmounts], total: 1 },
            },
          }
        }
        const items =
          params.p === 1
            ? [
                { ...agent, amounts: { consumption: '55' } },
                {
                  ...directWithAmounts,
                  amounts: {
                    ...directWithAmounts.amounts,
                    consumption:
                      params.from === previousStart ? '20' : '35.01234567',
                  },
                },
              ]
            : [
                {
                  ...resellerCustomer,
                  amounts: { opening: '0', consumption: '0' },
                },
              ]
        return { data: { success: true, data: { items, total: 21 } } }
      }
      if (params?.keyword) {
        return { data: { success: true, data: { items: [direct], total: 1 } } }
      }
      const items = params?.p === 1 ? [direct, agent] : [resellerCustomer]
      return {
        data: { success: true, data: { items, total: 21 } },
      }
    }
    if (url === endpoint) {
      const reconciliationPending = !openedBill
      openedBill = true
      return {
        data: {
          success: true,
          data: {
            customer_id: resellerCustomer.id,
            name: resellerCustomer.display_name,
            from: params?.from,
            until: params?.until,
            as_of: previousEnd + 1,
            version: 'customer-v1-current',
            transactions_version: 'customer-transactions-v1-current',
            issued,
            opening: '0',
            closing: reconciliationPending ? undefined : '273',
            inflow: '0',
            outflow: '0',
            consumption: '0',
            refund: '0',
            net: '0',
            under_review: reconciliationPending,
            reconciliation_pending: reconciliationPending,
            transactions:
              params?.transaction_kind === 'expenses'
                ? [
                    {
                      wallet: {
                        at: previousStart + 1,
                        kind: 'usage',
                        amount: '-2',
                        balance: '98',
                      },
                      expense: {
                        at: previousStart + 1,
                        kind: 'settle',
                        amount: '2',
                        model: 'Example model',
                        request_id: 'txn-1',
                      },
                    },
                  ]
                : [],
            transactions_more: false,
          },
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
    validateSearch: (search: {
      customerId?: number
      start?: number
      end?: number
    }) => search,
    component: CustomerBillPage,
  })
  const router = createRouter({
    routeTree: root.addChildren([
      authenticated.addChildren([reconciliation.addChildren([page])]),
    ]),
    history: createMemoryHistory({ initialEntries: ['/reconciliation'] }),
  })
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  })
  await router.load()
  const user = userEvent.setup()
  const rendered = render(
    <QueryClientProvider client={client}>
      <RouterProvider router={router} />
    </QueryClientProvider>
  )
  try {
    expect(await screen.findByText('Direct account')).toBeVisible()
    expect(await screen.findByText('$120.00')).toBeVisible()
    for (const [label, value] of [
      ['Total records', '34'],
      ['Total customers', '19'],
      ['Total agents', '2'],
      ['Total organizations', '4'],
      ['Total channels', '7'],
    ]) {
      expect(screen.getByText(label).nextElementSibling).toHaveTextContent(
        value
      )
    }
    for (const header of [
      'Opening balance',
      'Consumption',
      'Closing balance',
    ]) {
      expect(screen.getByRole('columnheader', { name: header })).toBeVisible()
    }
    const directRow = within(
      screen.getByRole('row', { name: /Direct account/ })
    )
    expect(await directRow.findByText('$35.01234567')).toBeVisible()
    expect(directRow.getByText('$100.00')).toBeVisible()
    expect(directRow.getByText('$69.50')).toBeVisible()
    const agentRow = within(
      screen.getByRole('row', { name: /Agent procurement account/ })
    )
    expect(agentRow.getByText('$55.00')).toBeVisible()
    expect(agentRow.getAllByText('—')).toHaveLength(2)
    expect(
      screen.getByRole('link', {
        name: /View bill · Agent procurement account/,
      })
    ).toHaveAttribute('href', expect.stringContaining('agentId=2'))
    expect(get).toHaveBeenCalledWith(
      `${endpoint}/customers`,
      expect.objectContaining({ params: { p: 1, page_size: 20, keyword: '' } })
    )
    expect(get).toHaveBeenCalledWith(
      `${endpoint}/customers`,
      expect.objectContaining({
        params: {
          p: 1,
          page_size: 20,
          keyword: '',
          from: month.startTimestamp,
          until: month.endTimestamp + 1,
        },
      })
    )

    const period = screen.getByLabelText('Billing period')
    const customerSearch = screen.getByPlaceholderText(
      'Search by customer name or ID'
    )
    expect(customerSearch.parentElement).toHaveClass('flex', 'flex-wrap')
    expect(customerSearch.parentElement).toContainElement(period)
    expect(period).toHaveValue('2026-11')
    fireEvent.change(period, { target: { value: '2026-12' } })
    expect(period).toHaveValue('2026-11')

    fireEvent.change(period, { target: { value: '2026-09' } })
    await waitFor(() => {
      expect(get).toHaveBeenCalledWith(
        `${endpoint}/customers`,
        expect.objectContaining({
          params: {
            p: 1,
            page_size: 20,
            keyword: '',
            from: Date.parse('2026-08-31T16:00:00Z') / 1000,
            until: previousStart,
          },
        })
      )
    })

    await user.click(screen.getByRole('button', { name: 'Previous month' }))
    expect(await directRow.findByText('$20.00')).toBeVisible()
    expect(await screen.findByText('$80.00')).toBeVisible()
    expect(period).toHaveValue('2026-10')

    await user.click(screen.getByRole('button', { name: 'Go to next page' }))
    expect(screen.getByText('$80.00')).toBeVisible()
    const agencyBill = await screen.findByRole('link', {
      name: /View bill · Agency customer/,
    })
    const agencyRow = within(
      screen.getByRole('row', { name: /Agency customer/ })
    )
    expect(await agencyRow.findAllByText('$0.00')).toHaveLength(2)
    expect(agencyRow.getByText('—')).toBeVisible()
    expect(screen.getByText('Deleted')).toBeVisible()
    expect(
      screen.getByRole('button', { name: 'Go to next page' })
    ).toBeDisabled()
    await user.click(agencyBill)
    expect(await screen.findByText('Opening balance')).toBeVisible()
    expect(screen.getByText('Balance pending confirmation')).toBeVisible()
    expect(screen.getByText('Verified wallet outflow')).toBeVisible()
    await user.click(
      screen.getByRole('button', { name: 'Official original 01234567' })
    )
    expect(screen.getByText('Official original 01234567 · CSV')).toBeVisible()
    await user.click(screen.getByRole('button', { name: 'Start export' }))
    expect(download).toHaveBeenCalledWith(
      `${endpoint}/export?customer_id=3&from=${previousStart}&until=${previousEnd}&as_of=${issued.as_of}&version=${issued.version}`,
      expect.any(AbortSignal),
      true
    )
    expect(
      await screen.findByText('$273.00', {}, { timeout: 7_000 })
    ).toBeVisible()
    expect(get).toHaveBeenCalledWith(
      endpoint,
      expect.objectContaining({
        params: expect.objectContaining({
          customer_id: 3,
          from: previousStart,
          until: previousEnd,
        }),
      })
    )
    expect(
      screen.queryByRole('tab', { name: 'Consumption details' })
    ).not.toBeInTheDocument()
    await user.click(
      screen.getByRole('button', { name: 'Consumption and refunds' })
    )
    const transaction = within(
      await screen.findByRole('row', { name: /Example model/ })
    )
    expect(
      transaction.getByRole('cell', { name: /Wallet movement.*−\$2\.00/ })
    ).toBeVisible()
    expect(
      transaction.getByRole('cell', { name: /Amount.*\$2\.00/ })
    ).toBeVisible()
    await user.click(transaction.getByRole('button', { name: /Details$/ }))
    const details = screen.getByRole('region', { name: 'Transaction details' })
    expect(within(details).getByText('$98.00')).toBeVisible()
    const reference = screen.getByRole('searchbox', {
      name: 'Request ID, reference or refund number',
    })
    await user.type(reference, 'txn-1')
    await user.click(
      within(screen.getByRole('search')).getByRole('button', { name: 'Search' })
    )
    await waitFor(() => {
      expect(get).toHaveBeenCalledWith(
        endpoint,
        expect.objectContaining({
          params: expect.objectContaining({
            transaction_kind: 'expenses',
            transaction_reference: 'txn-1',
            transaction_page: 1,
          }),
        })
      )
    })
    const filteredExport = screen.getByRole('button', {
      name: 'Export filtered CSV',
    })
    await waitFor(() => expect(filteredExport).toBeEnabled())
    await user.type(reference, '-draft')
    await user.click(filteredExport)
    await user.click(screen.getByRole('button', { name: 'Start export' }))
    expect(download).toHaveBeenCalledWith(
      `${endpoint}/transactions/export?customer_id=3&from=${previousStart}&until=${previousEnd}&as_of=${previousEnd + 1}&version=customer-transactions-v1-current&transaction_kind=expenses&transaction_reference=txn-1`,
      expect.any(AbortSignal),
      undefined
    )
    await user.click(screen.getByRole('link', { name: 'Back' }))
    expect(
      await screen.findByRole('link', { name: /View bill · Agency customer/ })
    ).toBeVisible()
    expect(screen.getByLabelText('Billing period')).toHaveValue('2026-10')
    await user.click(screen.getByRole('button', { name: 'Current month' }))
    expect(screen.getByLabelText('Billing period')).toHaveValue('2026-11')
    expect(
      screen.getByRole('button', { name: 'Go to next page' })
    ).toBeDisabled()

    await user.type(
      screen.getByPlaceholderText('Search by customer name or ID'),
      '#1'
    )
    expect(await screen.findByText('Direct account')).toBeVisible()
    expect(get).toHaveBeenCalledWith(
      `${endpoint}/customers`,
      expect.objectContaining({
        params: { p: 1, page_size: 20, keyword: '#1' },
      })
    )
    const retry = await screen.findByRole('button', { name: 'Retry' })
    const searchRow = within(
      screen.getByRole('row', { name: /Direct account/ })
    )
    expect(searchRow.getAllByText('—')).toHaveLength(3)
    expect(searchRow.getByRole('link', { name: /View bill/ })).toBeVisible()
    failSearchAmounts = false
    await user.click(retry)
    expect(await searchRow.findByText('$35.01234567')).toBeVisible()
  } finally {
    rendered.unmount()
    client.clear()
    get.mockRestore()
    download.mockRestore()
    now.mockRestore()
    scrollTo.mockRestore()
  }
}, 12_000)
