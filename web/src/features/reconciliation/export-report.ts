import type { TFunction } from 'i18next'

import { organizationReportRange } from '@/features/organizations/billing-export-reports'

import { buildBillExportUrl } from './api'
import { BILL_PERSPECTIVES, BILL_TYPES } from './constants'
import type { BillFilters, BillSummary } from './types'

export function reconciliationExportReport(
  t: TFunction,
  filters: BillFilters,
  refresh: () => void,
  options?: BillSummary['filter_options'],
  group?: string
) {
  const perspective = BILL_PERSPECTIVES.find(
    (item) => item.value === filters.perspective
  )
  const billType = BILL_TYPES.find((item) => item.value === filters.billType)
  const find = (
    items: BillSummary['filter_options']['organizations'] | undefined,
    id?: number
  ) =>
    id !== undefined
      ? (items?.find((item) => Number(item.value) === id)?.label ?? `#${id}`)
      : undefined
  const customer = filters.perspective === 'customer'
  const url = buildBillExportUrl(filters)
  return {
    title: customer ? t('Export transaction details') : t('Export usage'),
    file: customer ? t('Transaction details') : t('Usage details'),
    range: organizationReportRange(
      filters.startTimestamp,
      filters.endTimestamp
    ),
    cutoff: t('Latest recorded data at export time'),
    filters: [
      perspective && t(perspective.labelKey),
      billType && filters.billType !== 'all' && t(billType.labelKey),
      group,
      find(options?.organizations, filters.organizationId),
      filters.modelName,
      find(options?.channels, filters.channelId),
      filters.requestId,
    ]
      .filter(Boolean)
      .join(' · '),
    url,
    files: [
      { file: customer ? t('Transaction details') : t('Usage details'), url },
      {
        file: customer ? t('Customer bill summary') : t('Usage summary'),
        url: `${url}&file=summary`,
      },
      ...(group ? [] : [{ file: t('Grouped summary'), url: `${url}&file=groups` }]),
    ],
    refresh,
  }
}
