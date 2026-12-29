import type { TFunction } from 'i18next'

export function organizationInvoiceFailureMessage(
  reason: string | undefined,
  t: TFunction
): string {
  switch (reason) {
    case 'deadline':
      return t(
        'Invoice generation timed out. Select “Force recalculation” to start again.'
      )
    case 'data':
      return t(
        'Invoice data needs review. Check the billing records for this period, then select “Force recalculation”.'
      )
    default:
      return t(
        'Invoice generation stopped. Select “Force recalculation” to start again.'
      )
  }
}
