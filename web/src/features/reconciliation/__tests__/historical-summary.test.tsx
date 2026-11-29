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
import { fireEvent, render, screen, within } from '@testing-library/react'
import { expect, it, vi } from 'vitest'

import { toIntlLocale } from '@/i18n/languages'

import { BillSummaryPanel } from '../components/bill-summary'
import { CustomerBillHistory } from '../components/customer-bill-history'
import { CustomerBillOverview } from '../components/customer-bill-overview'
import { CustomerBillReconciliationNotice } from '../components/customer-bill-reconciliation-notice'
import { CustomerBillRows } from '../components/customer-bill-rows'
import { CustomerBillTransactions } from '../components/customer-bill-transactions'
import type { CustomerBillData } from '../customer-bill-api'
import { formatCustomerBillUSD } from '../customer-bill-money'

it('renders the recorded decimal net and the number of missing snapshots', () => {
  render(
    <BillSummaryPanel
      isLoading={false}
      summary={{
        perspective: 'customer',
        consume_logging_enabled: true,
        consume_quota: 2,
        refund_quota: -1,
        net_quota: 1,
        record_count: 3,
        prompt_tokens: 0,
        completion_tokens: 0,
        filter_options: { organizations: [], models: [], channels: [] },
        historical_amounts: {
          consume_cny: '1000000000.00000001',
          refund_cny: '-1000000000.00000000',
          net_cny: '0.00000001',
          recorded: 2,
          missing: 1,
        },
      }}
    />
  )

  expect(screen.getByText('¥0.00000001')).toBeVisible()
  expect(
    screen.getByText('Records without a historical exchange rate: 1')
  ).toBeVisible()
})

it('does not describe an unfinished reconciliation as an empty bill', () => {
  render(
    <CustomerBillRows
      customerId={12}
      rows={[]}
      money={formatCustomerBillUSD}
      page={1}
      more={false}
      busy={false}
      underReview
      onPage={() => {}}
    />
  )
  expect(screen.queryByText('No bill records in this period')).toBeNull()
})

it('shows the refund and original request identifiers in the transaction details', () => {
  render(
    <CustomerBillRows
      customerId={12}
      rows={[
        {
          expense: {
            at: 1793721600,
            kind: 'refund',
            model: 'model-a',
            amount: '-10',
            refund_number: 'refund-2',
            request_id: 'original-1',
            reference: 'receipt-3',
          },
        },
      ]}
      money={formatCustomerBillUSD}
      page={1}
      more={false}
      busy={false}
      onPage={() => {}}
    />
  )
  expect(
    screen.queryByRole('cell', { name: 'refund-2' })
  ).not.toBeInTheDocument()
  expect(screen.getByRole('cell', { name: /−\$10\.00/ })).toBeVisible()
  expect(screen.queryByText('original-1')).not.toBeInTheDocument()
  expect(screen.queryByText('receipt-3')).not.toBeInTheDocument()
  fireEvent.click(screen.getByRole('button', { name: /Details$/ }))
  expect(screen.getByText('refund-2')).toBeVisible()
  expect(screen.getByText('original-1')).toBeVisible()
  expect(screen.getByText('Reference number')).toBeVisible()
  expect(screen.getByText('receipt-3')).toBeVisible()
})

it('shows committed adjustment details on the wallet row', () => {
  render(
    <CustomerBillRows
      customerId={12}
      rows={[
        {
          wallet: {
            at: 1791520549,
            kind: 'adjustment',
            amount: '300',
            balance: '300',
            reference: '210',
            adjustment: {
              operator: 'Finance',
              mode: 'add',
              before: '0',
              after: '300',
            },
          },
        },
      ]}
      money={formatCustomerBillUSD}
      page={1}
      more={false}
      busy={false}
      onPage={() => {}}
    />
  )
  const row = screen.getByRole('row', { name: /Quota adjustment/ })
  expect(row).toHaveTextContent('Wallet movement$300.00')
  expect(screen.queryByText('210')).not.toBeInTheDocument()
  fireEvent.click(within(row).getByRole('button', { name: /Details$/ }))
  const panel = screen.getByRole('region', { name: 'Transaction details' })
  expect(panel).toHaveTextContent(/Operator\s*Finance/)
  expect(panel).toHaveTextContent('Increase balance')
  expect(panel).toHaveTextContent(/Balance before adjustment\s*\$0\.00/)
  expect(panel).toHaveTextContent(/Balance after\s*\$300\.00/)
  expect(within(panel).getByText('210')).toBeVisible()
})

it('opens the exact month displayed in bill history', () => {
  const october = {
    from: 1790784000,
    until: 1793462400,
    opening: '100',
    inflow: '50',
    outflow: '35',
    closing: '115',
    net: '25',
    under_review: false,
  }
  const onOpen = vi.fn()
  render(
    <CustomerBillHistory
      items={[october]}
      money={formatCustomerBillUSD}
      page={1}
      more={false}
      busy={false}
      onPage={() => {}}
      onOpen={onOpen}
    />
  )
  expect(screen.getByRole('cell', { name: '2026-10' })).toBeVisible()
  expect(screen.getByRole('cell', { name: '$115.00' })).toBeVisible()
  fireEvent.click(screen.getByRole('button', { name: 'View bill' }))
  expect(onOpen).toHaveBeenCalledWith(october)
})

it.each(['en', 'zhCN', 'zhTW', 'ja', 'fr', 'ru', 'vi', 'invalid!'])(
  'preserves all USD digits under %s',
  (language) => {
    const locale = toIntlLocale(language)
    const amount = formatCustomerBillUSD('-9007199254740993.00000012', locale)
    expect(amount.replaceAll(/[^\d]/g, '')).toBe('900719925474099300000012')
    expect(amount.startsWith('−$')).toBe(true)
    expect(formatCustomerBillUSD(undefined, locale)).toBe('—')
  }
)

const customerBill: CustomerBillData = {
  customer_id: 12,
  name: 'Customer',
  from: 1790784000,
  until: 1793462400,
  as_of: 1793462400,
  currency: 'USD',
  inflow: '0',
  outflow: '8',
  consumption: '0.002758',
  refund: '0',
  net: '0.002758',
  discount: '0',
  discount_coverage: {
    base_quota: 1379,
    discount_quota: 0,
    markup_quota: 0,
    eligible: 2,
    verified: 2,
  },
  under_review: false,
  transactions: [],
  transactions_more: false,
  version: 'v1',
}

it('shows a single consumption total when discount and refund are verified zero', () => {
  render(
    <CustomerBillOverview
      bill={customerBill}
      periodEnd={customerBill.until}
      money={formatCustomerBillUSD}
    />
  )

  expect(screen.getByText('Period consumption')).toBeVisible()
  expect(screen.getAllByText('$0.002758')).toHaveLength(1)
  expect(screen.queryByRole('button')).not.toBeInTheDocument()
  expect(screen.queryByText(/refunds|saved|discounts/i)).not.toBeInTheDocument()
})

it('explains a refund and a partially verifiable discount on a single line', () => {
  render(
    <CustomerBillOverview
      bill={{
        ...customerBill,
        refund: '0.004',
        net: '-0.001242',
        discount: '0.001',
        discount_coverage: {
          discount_quota: 500,
          markup_quota: 0,
          eligible: 2,
          verified: 1,
        },
      }}
      periodEnd={customerBill.until}
      money={formatCustomerBillUSD}
    />
  )

  expect(screen.getByText('Period net consumption')).toBeVisible()
  expect(screen.getByText('−$0.001242')).toBeVisible()
  expect(
    screen.getByText(
      'Settled $0.002758 − refunds $0.004 · Verified discounts $0.001'
    )
  ).toBeVisible()
})

it('hides discount copy when no applied discount is verified', () => {
  render(
    <CustomerBillOverview
      bill={{
        ...customerBill,
        discount_coverage: {
          discount_quota: 0,
          markup_quota: 0,
          eligible: 2,
          verified: 1,
        },
      }}
      periodEnd={customerBill.until}
      money={formatCustomerBillUSD}
    />
  )

  expect(screen.queryByText(/saved|discounts/i)).not.toBeInTheDocument()
})

it('hides the discount field for an older settled transaction', () => {
  render(
    <CustomerBillRows
      customerId={12}
      rows={[
        {
          expense: { at: customerBill.from, kind: 'settle', amount: '0.25' },
        },
      ]}
      money={formatCustomerBillUSD}
      page={1}
      more={false}
      busy={false}
      onPage={() => {}}
    />
  )

  fireEvent.click(screen.getByRole('button', { name: /Details/ }))
  const details = screen.getByRole('region', { name: 'Transaction details' })
  expect(
    within(details).queryByText('Customer discount')
  ).not.toBeInTheDocument()
  expect(
    within(details).queryByText('Missing historical pricing evidence')
  ).not.toBeInTheDocument()
})

it('names the unconfirmed closing balance and the missing coverage setting', () => {
  render(
    <CustomerBillReconciliationNotice
      bill={{
        ...customerBill,
        opening: '0',
        under_review: true,
        wallet_receipt_cutoff_missing: true,
      }}
      periodEnd={customerBill.until}
      money={formatCustomerBillUSD}
    />
  )
  const notice = screen.getByRole('status')
  expect(notice).toHaveTextContent(/Closing balance is pending confirmation/)
  expect(notice).toHaveTextContent(/wallet receipt coverage start/)
})

it('keeps the incomplete expense notice beside the transactions', () => {
  render(
    <CustomerBillTransactions
      bill={{
        ...customerBill,
        expense_coverage_limited: true,
        under_review: true,
      }}
      pages={{ transaction_page: 1, transaction_kind: 'all' }}
      money={formatCustomerBillUSD}
      busy={false}
      loading={false}
      period='October'
      cutoff='October 31'
      refresh={() => {}}
      onChange={() => {}}
    />
  )
  expect(screen.getByText('Records may be incomplete')).toBeVisible()
  expect(screen.queryByText('$0.002758')).not.toBeInTheDocument()
})
