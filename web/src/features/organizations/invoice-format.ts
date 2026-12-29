import type { OrganizationInvoice } from './invoice-types'

const USD_FORMATTER = new Intl.NumberFormat('en-US', {
  minimumFractionDigits: 4,
  maximumFractionDigits: 6,
})

export function formatOrganizationInvoiceUSD(
  value: string,
  emptyForZero = false
): string {
  if (value.trim() === '') return '—'
  const amount = Number(value)
  if (!Number.isFinite(amount)) return '-'
  if (emptyForZero && amount === 0) return '-'
  return USD_FORMATTER.format(amount)
}

export function formatInvoiceConsumption(
  invoice: OrganizationInvoice,
  showCurrency = false
): string {
  const amount =
    invoice.coverage.status === 'partial'
      ? invoice.covered_subtotal_amount_usd
      : invoice.gross_total_amount_usd
  if (!amount) return '—'
  return `${showCurrency ? '$' : ''}${formatOrganizationInvoiceUSD(amount)}`
}
