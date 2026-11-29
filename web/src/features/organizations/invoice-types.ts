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
export type OrganizationInvoiceParams = {
  start_date: string
  end_date: string
}

export type OrganizationInvoicePeriod = OrganizationInvoiceParams & {
  timezone: string
  start_timestamp: number
  end_timestamp: number
}

export type OrganizationInvoiceAccount = {
  user_id: number
  username: string
  display_name?: string
  gross_quota: number
  gross_amount_usd: string
  financials: OrganizationInvoiceAccountFinancials
}

export type OrganizationInvoiceAccountFinancials = {
  wallet_refund_amount_usd?: string
  opening_balance_amount_usd: string
  payment_top_up_amount_usd: string
  admin_increase_amount_usd: string
  other_identified_inflow_amount_usd: string
  total_inflow_amount_usd: string
  ai_wallet_deduction_amount_usd: string
  admin_decrease_amount_usd: string
  other_deduction_amount_usd: string
  total_deduction_amount_usd: string
  closing_balance_amount_usd: string
  current_balance_amount_usd: string
  reconciliation_difference_amount_usd?: string
  reconciliation_status:
    | 'generating'
    | 'derived'
    | 'reconciled'
    | 'incomplete'
    | 'unavailable'
  calculation_version: number
  net_delta_quota: number
}

export type OrganizationInvoiceAccountAmount = {
  user_id: number
  gross_quota: number
  gross_amount_usd: string
}

export type OrganizationInvoiceCategoryRow = {
  category_key: string
  category_name: string
  fallback: boolean
  models: string[]
  account_amounts: OrganizationInvoiceAccountAmount[]
  gross_quota: number
  gross_amount_usd: string
}

export type OrganizationInvoiceModelRow = {
  model_name: string
  category_key: string
  account_amounts: OrganizationInvoiceAccountAmount[]
  gross_quota: number
  gross_amount_usd: string
  share_percent: string
}

// Lightweight progress contract while the requested snapshot is generating:
// names the month actually being built (possibly an earlier dependency
// month), the persisted build stage, and a coarse percentage.
export type OrganizationInvoiceBuildInfo = {
  status: string
  stage?: string
  period?: OrganizationInvoicePeriod
  progress?: number
  error?: string
}

export type OrganizationInvoiceExpenseCoverage = {
  status: 'complete' | 'incomplete'
  total_rows: number
  total_quota: number
  ordinary_rows: number
  ordinary_quota: number
  task_rows: number
  task_quota: number
  unknown_rows: number
  unknown_quota: number
  pending_source_rows?: number
  pending_tasks: number
  wallet_issues?: {
    user_id: number
    task_id?: string
    reason: string
    origin_at?: number
  }[]
  missing_task_logs: number
  issues?: {
    user_id: number
    task_id?: string
    reason: string
    reserved_quota: number
  }[]
}

export type OrganizationInvoice = {
  export?: {
    version: string
    format?: string
    kind: 'review'
    quota_per_usd: string
    customer_discount?: import('@/components/billing/billing-discount').BillingDiscountCoverage
    balance_observed_at: number
    can_issue?: boolean
    issuance_enabled?: boolean
  }
  discounts?: {
    status: 'complete' | 'partial' | 'unavailable'
    reason?:
      | 'source_read_failed'
      | 'source_unavailable'
      | 'capacity'
      | 'incomplete_evidence'
    raw_rows: number
    rows: {
      user_id: number
      model: string
      source: 'organization' | 'user' | 'system'
      ratio: number
      records: number
      base_quota: number
      charged_quota: number
      historical_records: number
      historical_base_cny?: string
      historical_charged_cny?: string
    }[]
  }
  recalculation_token?: string
  previous_publication?: boolean
  coverage_period?: OrganizationInvoicePeriod
  expense_coverage?: OrganizationInvoiceExpenseCoverage
  evidence_as_of?: number
  wallet_warning?: string
  generation_status: 'generating' | 'ready' | 'out_of_scope'
  source_as_of: number
  calculation_version: number
  revision: number
  period: OrganizationInvoicePeriod
  currency: 'USD'
  accounts: OrganizationInvoiceAccount[]
  category_rows: OrganizationInvoiceCategoryRow[]
  model_rows: OrganizationInvoiceModelRow[]
  gross_total_quota: number
  gross_total_amount_usd: string
  build?: OrganizationInvoiceBuildInfo
}
