import type { BillingDiscountCoverage } from '@/components/billing/billing-discount'
import type { UsageLog } from '@/features/usage-logs/data/schema'
import { api } from '@/lib/api'
import { requireServerSuccess } from '@/lib/server-error-message'

const endpoint = '/api/reconciliation/transactions/customer-bill'
export const customerBillReconciliationPollInterval = 5_000

export type CustomerBillSubjectKind = 'direct' | 'agent' | 'agent_customer'

export type CustomerBillCustomer = {
  id: number
  username: string
  display_name: string
  disabled: boolean
  deleted: boolean
  kind: CustomerBillSubjectKind
  amounts?: Pick<
    CustomerBillData,
    'opening' | 'consumption' | 'closing' | 'reconciliation_pending'
  >
}

type CustomerBillDirectoryPage = {
  items: CustomerBillCustomer[]
  total: number
  next_before_id?: number
  next_rank?: number
}

export async function getCustomerBillDirectory(
  keyword: string,
  position: { id: number; rank?: number } | { page: number; pageSize: number },
  signal: AbortSignal,
  period?: { from: number; until: number }
): Promise<CustomerBillDirectoryPage> {
  const response = await api.get<{
    success: boolean
    message: string
    data: CustomerBillDirectoryPage
  }>(`${endpoint}/customers`, {
    params: {
      keyword,
      ...period,
      ...('page' in position
        ? { p: position.page, page_size: position.pageSize }
        : { before_id: position.id || undefined, before_rank: position.rank }),
    },
    signal,
    disableDuplicate: true,
  })
  return requireServerSuccess(response.data).data
}

export type CustomerBillRow = {
  key?: string
  at: number
  kind: string
  request_id?: string
  reference?: string
  refund_number?: string
  model?: string
  amount: string
  balance?: string
  discount?: string
  usage?: Record<string, number>
  adjustment?: {
    operator?: string
    mode?: string
    before?: string
    after?: string
  }
}

export type CustomerBillTransaction = {
  wallet?: CustomerBillRow
  expense?: CustomerBillRow
  wallet_movements?: CustomerBillRow[]
  wallet_amount?: string
  pricing?: {
    base: string
    source?: string
    ratio: string
  }
  outcome?: 'failed'
  reconciliation_status?:
    | 'wallet_verified'
    | 'wallet_review'
    | 'balance_pending'
    | 'subscription'
}

export type CustomerBillData = {
  customer_id: number
  name: string
  from: number
  until: number
  as_of: number
  currency: 'USD'
  opening?: string
  closing?: string
  inflow: string
  outflow: string
  consumption: string
  refund: string
  net: string
  discount?: string
  discount_coverage?: BillingDiscountCoverage
  expense_coverage_limited?: boolean
  under_review: boolean
  wallet_balance_gap?: string
  reconciliation_pending?: boolean
  wallet_receipt_cutoff_missing?: boolean
  transactions: CustomerBillTransaction[]
  transactions_more: boolean
  transactions_version?: string
  version: string
  issued?: { version: string; as_of: number; until: number }
}

export type CustomerBillScope = {
  customer_id: number
  from: number
  until: number
}

export type CustomerBillTransactionKind = 'all' | 'wallet' | 'expenses'

export type CustomerBillPages = {
  transaction_page: number
  transaction_kind: CustomerBillTransactionKind
  transaction_reference?: string
  as_of?: number
}

export type CustomerBillMonth = Pick<
  CustomerBillData,
  | 'from'
  | 'until'
  | 'opening'
  | 'closing'
  | 'inflow'
  | 'outflow'
  | 'net'
  | 'under_review'
  | 'reconciliation_pending'
>

type CustomerBillHistory = {
  name: string
  items: CustomerBillMonth[]
  more: boolean
}

export async function getCustomerBill(
  scope: CustomerBillScope,
  pages: CustomerBillPages,
  signal: AbortSignal
): Promise<CustomerBillData> {
  const response = await api.get<{
    success: boolean
    message: string
    data: CustomerBillData
  }>(endpoint, {
    params: { ...scope, ...pages },
    signal,
    disableDuplicate: true,
  })
  return requireServerSuccess(response.data).data
}

export async function getCustomerBillHistory(
  customerId: number,
  page: number,
  signal: AbortSignal
): Promise<CustomerBillHistory> {
  const response = await api.get<{
    success: boolean
    message: string
    data: CustomerBillHistory
  }>(`${endpoint}/history`, {
    params: { customer_id: customerId, page },
    signal,
    disableDuplicate: true,
  })
  return requireServerSuccess(response.data).data
}

export async function issueCustomerBill(
  bill: CustomerBillData,
  signal: AbortSignal
): Promise<void> {
  const response = await api.post<{ success: boolean; message: string }>(
    `${endpoint}/issue`,
    { version: bill.version },
    {
      params: {
        customer_id: bill.customer_id,
        from: bill.from,
        until: bill.until,
        as_of: bill.as_of,
      },
      signal,
    }
  )
  requireServerSuccess(response.data)
}

export function customerBillExportUrl(
  bill: CustomerBillData,
  transactions?: CustomerBillPages
): string {
  const params = new URLSearchParams({
    customer_id: String(bill.customer_id),
    from: String(bill.from),
    until: String(bill.until),
    as_of: String(bill.as_of),
    version: bill.version,
  })
  if (!transactions) return `${endpoint}/export?${params}`
  if (bill.transactions_version) {
    params.set('version', bill.transactions_version)
  }
  params.set('transaction_kind', transactions.transaction_kind)
  if (transactions.transaction_reference) {
    params.set('transaction_reference', transactions.transaction_reference)
  }
  return `${endpoint}/transactions/export?${params}`
}

export async function getCustomerBillExpenseLog(
  customerId: number,
  row: CustomerBillRow,
  signal: AbortSignal
): Promise<UsageLog | null> {
  const response = await api.get<{
    success: boolean
    message: string
    data: { log: UsageLog | null }
  }>(`${endpoint}/expense-log`, {
    params: {
      customer_id: customerId,
      request_id: row.request_id,
      operation: row.reference,
      kind: row.kind,
    },
    signal,
    disableDuplicate: true,
  })
  return requireServerSuccess(response.data).data.log
}
