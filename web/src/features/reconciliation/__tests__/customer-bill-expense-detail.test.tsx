import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { render, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, expect, it, vi } from 'vitest'

import { api } from '@/lib/api'
import { useSystemConfigStore } from '@/stores/system-config-store'

import { CustomerBillRows } from '../components/customer-bill-rows'
import type {
  CustomerBillRow,
  CustomerBillTransaction,
} from '../customer-bill-api'
import { formatCustomerBillUSD } from '../customer-bill-money'

vi.mock('@lobehub/icons', () => ({}))

const originalSystemConfig = useSystemConfigStore.getState().config

afterEach(() => {
  vi.restoreAllMocks()
  useSystemConfigStore.setState({ config: originalSystemConfig })
})

const charge: CustomerBillRow = {
  at: 1795665600,
  kind: 'settle',
  request_id: 'charge-request',
  reference: 'charge-operation',
  model: 'charged-model',
  amount: '0.012345',
  discount: '0.002345',
}

const refund: CustomerBillRow = {
  ...charge,
  kind: 'refund',
  refund_number: 'refund-number',
  reference: 'refund-operation',
  amount: '-0.003',
  discount: undefined,
}

const usageLog = {
  id: 8,
  user_id: 12,
  created_at: 1795665599,
  type: 2,
  content: '',
  request_id: 'original-log-request',
  upstream_request_id: 'provider-request',
  model_name: 'charged-model',
  prompt_tokens: 125,
  completion_tokens: 42,
  quota: 35,
  other: '{}',
}

function renderTransactions(rows: CustomerBillTransaction[]) {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  })
  render(
    <QueryClientProvider client={client}>
      <CustomerBillRows
        customerId={12}
        rows={rows}
        money={(value) => formatCustomerBillUSD(value)}
        page={1}
        more={false}
        busy={false}
        onPage={() => undefined}
      />
    </QueryClientProvider>
  )
  return userEvent.setup()
}

it('keeps both request amounts visible before expanding the wallet movements', async () => {
  const user = renderTransactions([
    {
      expense: { ...charge, amount: '0.001534' },
      wallet_amount: '-0.001534',
      reconciliation_status: 'wallet_verified',
      wallet_movements: [
        {
          ...charge,
          at: charge.at - 3,
          kind: 'wallet_reserve',
          amount: '-0.000066',
          reference: 'hold-1',
        },
        {
          ...charge,
          kind: 'usage',
          amount: '-0.001468',
          reference: 'debit-1',
          balance: '3.998466',
        },
      ],
    },
  ])
  const trigger = screen.getByRole('button', { name: /charged-model.*Details/ })
  expect(trigger).toHaveAttribute('aria-expanded', 'false')
  expect(screen.getByText('$0.001534')).toBeVisible()
  expect(screen.getByText('−$0.001534')).toBeVisible()
  expect(screen.queryByText('Wallet reconciled')).not.toBeInTheDocument()
  await user.click(trigger)
  const details = screen.getByRole('region', { name: 'Transaction details' })
  expect(within(details).getByText('Wallet reconciled')).toBeVisible()
  expect(within(details).getByText('−$0.000066')).toBeVisible()
  expect(within(details).getByText('−$0.001468')).toBeVisible()
  expect(within(details).getByText('debit-1')).toBeVisible()
})

it('shows the verified pricing after opening the transaction details', async () => {
  const user = renderTransactions([
    {
      expense: { ...charge, amount: '0.008', discount: '0.002' },
      pricing: { base: '0.01', source: 'organization', ratio: '0.8' },
    },
    { expense: refund },
  ])

  const row = screen.getByRole('row', { name: /charged-model.*0\.008/ })
  expect(within(row).getByRole('button', { name: /Details$/ })).toHaveAttribute(
    'aria-expanded',
    'false'
  )
  expect(screen.queryByText('Base amount $0.01')).not.toBeInTheDocument()
  await user.click(within(row).getByRole('button', { name: /Details$/ }))
  const details = screen.getByRole('region', { name: 'Transaction details' })
  expect(details).toHaveTextContent(
    'Base amount $0.01 · Organization agreed price · 0.8× of base price · Settled $0.008'
  )
  expect(screen.getAllByText('Base amount $0.01')).toHaveLength(1)
})

it('expands a selected consumption with the keyboard and keeps focus on close', async () => {
  const get = vi.spyOn(api, 'get').mockResolvedValue({
    data: { success: true, data: { log: usageLog } },
  })
  const user = renderTransactions([{ expense: charge }, { expense: refund }])

  expect(screen.getByRole('columnheader', { name: 'Amount' })).toBeVisible()
  expect(screen.getAllByRole('button', { name: /Details$/ })).toHaveLength(2)
  expect(screen.queryByText('charge-operation')).not.toBeInTheDocument()
  expect(get).not.toHaveBeenCalled()
  const trigger = within(
    screen.getByRole('row', { name: /charged-model.*0\.012345/ })
  ).getByRole('button', { name: /Details$/ })
  trigger.focus()
  await user.keyboard('{Enter}')

  const panel = await screen.findByRole('region', {
    name: 'Transaction details',
  })
  expect(within(panel).getByText('$0.002345')).toBeVisible()
  expect(within(panel).queryByText('$0.012345')).not.toBeInTheDocument()
  expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
  expect(get).not.toHaveBeenCalled()

  const logTrigger = within(panel).getByRole('button', {
    name: 'View usage log details',
  })
  logTrigger.focus()
  await user.keyboard('{Enter}')
  const dialog = await screen.findByRole('dialog', { name: 'Log Details' })
  expect(
    await within(dialog).findByText('Request log ID', {}, { timeout: 10_000 })
  ).toBeVisible()
  expect(within(dialog).getByText('Input Tokens')).toBeVisible()
  expect(within(panel).queryByText('Input Tokens')).not.toBeInTheDocument()
  expect(get).toHaveBeenCalledWith(
    '/api/reconciliation/transactions/customer-bill/expense-log',
    expect.objectContaining({
      params: {
        customer_id: 12,
        request_id: 'charge-request',
        operation: 'charge-operation',
        kind: 'settle',
      },
    })
  )
  expect(dialog.contains(document.activeElement)).toBe(true)
  await user.keyboard('{Escape}')
  await waitFor(() => expect(dialog).not.toBeInTheDocument())
  expect(logTrigger).toHaveFocus()
  expect(trigger).toHaveAttribute('aria-expanded', 'true')

  await user.keyboard('{Escape}')
  await waitFor(() => expect(panel).not.toBeInTheDocument())
  expect(trigger).toHaveFocus()
  expect(trigger).toHaveAttribute('aria-expanded', 'false')
})

it('shows the refund first and opens the original log on demand', async () => {
  const get = vi.spyOn(api, 'get').mockResolvedValue({
    data: { success: true, data: { log: usageLog } },
  })
  const user = renderTransactions([{ expense: refund }])
  await user.click(screen.getByRole('button', { name: /Details$/ }))

  const panel = screen.getByRole('region', { name: 'Transaction details' })
  expect(screen.getByText(/\$0\.003/)).toBeVisible()
  expect(within(panel).getByText('refund-operation')).toBeVisible()
  expect(within(panel).getByText('refund-number')).toBeVisible()
  expect(within(panel).getByText('charge-request')).toBeVisible()
  expect(get).not.toHaveBeenCalled()
  await user.click(
    within(panel).getByRole('button', { name: 'View original usage log' })
  )

  const dialog = await screen.findByRole('dialog', { name: 'Log Details' })
  expect(await within(dialog).findByText('Request log ID')).toBeVisible()
  expect(get).toHaveBeenCalledWith(
    '/api/reconciliation/transactions/customer-bill/expense-log',
    expect.objectContaining({
      params: expect.objectContaining({
        kind: 'refund',
        operation: 'refund-operation',
      }),
    })
  )
})

it('opens the original usage for an independently listed wallet refund', async () => {
  const get = vi.spyOn(api, 'get').mockResolvedValue({
    data: { success: true, data: { log: usageLog } },
  })
  const user = renderTransactions([
    { wallet: { ...refund, amount: '0.003', balance: '10' } },
  ])
  await user.click(screen.getByRole('button', { name: /Details$/ }))
  const panel = screen.getByRole('region', { name: 'Transaction details' })
  expect(screen.getByText('$0.003')).toBeVisible()
  expect(within(panel).getByText('$10.00')).toBeVisible()
  expect(get).not.toHaveBeenCalled()
  await user.click(
    within(panel).getByRole('button', { name: 'View original usage log' })
  )
  const dialog = await screen.findByRole('dialog', { name: 'Log Details' })
  expect(await within(dialog).findByText('Request log ID')).toBeVisible()
  expect(get).toHaveBeenCalledWith(
    '/api/reconciliation/transactions/customer-bill/expense-log',
    expect.objectContaining({
      params: expect.objectContaining({
        kind: 'refund',
        operation: 'refund-operation',
      }),
    })
  )
})

it('keeps the bill details visible when the usage log is unavailable', async () => {
  vi.spyOn(api, 'get').mockResolvedValue({
    data: { success: true, data: { log: null } },
  })
  const user = renderTransactions([{ expense: charge }])
  await user.click(screen.getByRole('button', { name: /Details$/ }))

  const panel = screen.getByRole('region', { name: 'Transaction details' })
  await user.click(
    within(panel).getByRole('button', { name: 'View usage log details' })
  )
  const dialog = await screen.findByRole('dialog', { name: 'Log Details' })
  expect(
    await within(dialog).findByText('No matching usage log available')
  ).toBeVisible()
  await user.keyboard('{Escape}')
  expect(
    await screen.findByRole('button', { name: /charged-model.*Details/ })
  ).toHaveAttribute('aria-expanded', 'true')
  expect(screen.getByText('$0.012345')).toBeVisible()
})

it.each(['USD', 'CNY'] as const)(
  'shows a wallet return’s original request pricing in USD with the system set to %s',
  async (quotaDisplayType) => {
    useSystemConfigStore.getState().setConfig({
      currency: {
        ...originalSystemConfig.currency,
        quotaDisplayType,
        usdExchangeRate: 6.7632,
      },
    })
    const expression = 'tier("base", p * 2 + c * 10 + cr * 0.2)'
    const get = vi.spyOn(api, 'get').mockResolvedValue({
      data: {
        success: true,
        data: {
          log: {
            ...usageLog,
            request_id: charge.request_id,
            other: JSON.stringify({
              billing_mode: 'tiered_expr',
              expr_b64: btoa(expression),
              matched_tier: 'base',
              group_ratio: 1,
              cache_tokens: 25,
              billing_tokens: { p: 100, c: 42, cr: 25 },
              money_snapshot: {
                amount: '0.000504',
                exchange_rate: '7.2',
                quota_per_unit: '500000',
              },
            }),
          },
        },
      },
    })
    const user = renderTransactions([
      {
        wallet: {
          ...charge,
          kind: 'movement_return',
          amount: '0.000066',
          balance: '4',
        },
      },
    ])
    await user.click(screen.getByRole('button', { name: /Details$/ }))

    const panel = screen.getByRole('region', { name: 'Transaction details' })
    expect(screen.getByText('$0.000066')).toBeVisible()
    expect(within(panel).queryByText(expression)).not.toBeInTheDocument()
    expect(
      within(panel).getByRole('button', { name: 'Copy Request ID' })
    ).toBeVisible()
    await user.click(
      within(panel).getByRole('button', { name: 'View usage log details' })
    )
    const dialog = await screen.findByRole('dialog', { name: 'Log Details' })
    expect(
      await within(dialog).findByRole('heading', {
        name: 'Request usage and billing',
      })
    ).toBeVisible()
    const breakdown = within(dialog).getByRole('region', {
      name: 'Request usage and billing',
    })
    expect(within(breakdown).getByText('$0.00007')).toBeVisible()
    expect(
      within(dialog).queryByText('Historical CNY amount')
    ).not.toBeInTheDocument()
    expect(
      within(dialog).queryByText('Exchange rate reference')
    ).not.toBeInTheDocument()
    expect(within(breakdown).getByText('Input Tokens')).toBeVisible()
    expect(within(breakdown).getByText('125')).toBeVisible()
    expect(within(breakdown).getByText('100')).toBeVisible()
    expect(within(breakdown).getByText('$0.000625')).toBeVisible()
    expect(within(breakdown).getByText(expression)).toBeVisible()
    expect(within(dialog).getByText('Tiered price table')).toBeInTheDocument()
    expect(dialog).not.toHaveTextContent('¥')
    expect(within(dialog).getByText('Upstream Request ID')).toBeVisible()
    expect(get).toHaveBeenCalledWith(
      '/api/reconciliation/transactions/customer-bill/expense-log',
      expect.objectContaining({
        params: {
          customer_id: 12,
          request_id: 'charge-request',
          operation: 'charge-operation',
          kind: 'movement_return',
        },
      })
    )
  }
)

it('shows the signed USD amount for a task settlement refund log with a historical CNY snapshot', async () => {
  vi.spyOn(api, 'get').mockResolvedValue({
    data: {
      success: true,
      data: {
        log: {
          ...usageLog,
          type: 6,
          other: JSON.stringify({
            money_snapshot: {
              amount: '-0.000504',
              exchange_rate: '7.2',
              quota_per_unit: '500000',
            },
          }),
        },
      },
    },
  })
  const user = renderTransactions([{ expense: charge }])
  await user.click(screen.getByRole('button', { name: /Details$/ }))
  await user.click(
    screen.getByRole('button', { name: 'View usage log details' })
  )

  const dialog = await screen.findByRole('dialog', { name: 'Log Details' })
  expect(await within(dialog).findByText('−$0.00007')).toBeVisible()
  expect(dialog).not.toHaveTextContent('Historical CNY amount')
  expect(dialog).not.toHaveTextContent('¥')
})

it('opens a top-up without requesting usage details or reserving an empty details panel', async () => {
  const get = vi.spyOn(api, 'get')
  const user = renderTransactions([
    {
      wallet: {
        at: charge.at,
        kind: 'topup',
        amount: '4',
        reference: 'payment-reference',
      },
    },
  ])
  await user.click(screen.getByRole('button', { name: /Details$/ }))

  const panel = screen.getByRole('region', { name: 'Transaction details' })
  expect(screen.getByText('$4.00')).toBeVisible()
  expect(within(panel).getByText('payment-reference')).toBeVisible()
  expect(
    within(panel).queryByRole('button', { name: /usage log/i })
  ).not.toBeInTheDocument()
  expect(get).not.toHaveBeenCalled()
})

it('can retry a failed lookup while keeping the bill amount visible', async () => {
  vi.spyOn(api, 'get')
    .mockRejectedValueOnce(new Error('timeout'))
    .mockResolvedValueOnce({
      data: { success: true, data: { log: usageLog } },
    })
  const user = renderTransactions([{ expense: charge }])
  await user.click(screen.getByRole('button', { name: /Details$/ }))

  const panel = screen.getByRole('region', { name: 'Transaction details' })
  await user.click(
    within(panel).getByRole('button', { name: 'View usage log details' })
  )
  const dialog = await screen.findByRole('dialog', { name: 'Log Details' })
  expect(await within(dialog).findByRole('alert')).toHaveTextContent(
    'Could not load usage log'
  )
  await user.click(within(dialog).getByRole('button', { name: 'Retry' }))

  expect(await within(dialog).findByText('Request log ID')).toBeVisible()
})
