import { useQuery } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'

import { downloadBillingReport } from '@/features/billing-export/download'
import {
  BillingExportButton,
  type BillingExportReport,
} from '@/features/billing-export/report-export-button'
import { api } from '@/lib/api'
import { formatTimestampInBeijingTime } from '@/lib/beijing-time'

import {
  buildOrganizationInvoiceExportUrl,
  organizationInvoiceBasePath,
} from './invoice-api'
import { formatInvoiceIntervals } from './invoice-presentation'
import type {
  OrganizationInvoice,
  OrganizationInvoiceParams,
} from './invoice-types'
import { isOrganizationInvoiceGenerating } from './organization-invoice-progress-options'
import type { ApiResponse } from './types'

type InvoiceOriginal = {
  number: string
  version: string
  supersedes?: string
  issued_at: number
}

export function OrganizationInvoiceExportButton(props: {
  params: OrganizationInvoiceParams
  invoice?: OrganizationInvoice
  organizationId?: number
  currentOrganizationId?: number
  authenticatedUserId?: number
  enabled: boolean
  disabled: boolean
  refresh: () => void
}) {
  const { t } = useTranslation()
  const base = organizationInvoiceBasePath(props.organizationId)
  const range = new URLSearchParams(props.params).toString()
  const history = useQuery({
    queryKey: [
      'organization-invoice-originals',
      base,
      props.currentOrganizationId,
      props.authenticatedUserId,
      range,
    ],
    enabled: props.enabled && Boolean(props.authenticatedUserId),
    meta: { errorToast: false },
    queryFn: async ({ signal }) => {
      const { data } = await api.get<ApiResponse<InvoiceOriginal[]>>(
        `${base}/originals?${range}`,
        { signal, disableDuplicate: true }
      )
      if (!data.success || !Array.isArray(data.data)) {
        throw new Error(
          data.message || 'Unable to deliver the invoice. Please try again.'
        )
      }
      return data.data
    },
  })
  const invoice = props.invoice
  const coverage = invoice?.coverage
  const partial = coverage?.status === 'partial'
  const delivery =
    invoice?.generation_status === 'ready' && coverage?.status !== 'none'
      ? invoice.export
      : undefined
  const originals = history.data ?? []
  const latest = originals[0]
  const files: NonNullable<BillingExportReport['files']> = []
  if (delivery) {
    files.push({
      file: partial
        ? t('Partial invoice review copy')
        : t('Invoice review copy'),
      url: buildOrganizationInvoiceExportUrl(
        props.params,
        props.organizationId,
        delivery
      ),
    })
    if (
      delivery.can_issue &&
      coverage?.status === 'complete' &&
      !isOrganizationInvoiceGenerating(invoice) &&
      invoice?.pending_settlement_count === 0 &&
      history.isSuccess &&
      !originals.some((original) => original.version === delivery.version)
    ) {
      const url = `${base}/issue?${range}`
      files.push({
        file: latest
          ? t('Issue correction for {{number}}', { number: latest.number })
          : t('Issue official invoice'),
        url,
        run: async (signal) => {
          const { data } = await api.post<ApiResponse<InvoiceOriginal>>(
            url,
            { version: delivery.version, supersedes: latest?.number ?? '' },
            { signal, skipBusinessError: true }
          )
          if (!data.success || !data.data?.number) {
            throw new Error(
              data.message || 'Unable to deliver the invoice. Please try again.'
            )
          }
          void history.refetch()
          await downloadBillingReport(
            `${base}/originals/${data.data.number}`,
            signal
          )
        },
      })
    }
  }
  for (const original of originals) {
    files.push({
      file: `${
        original.supersedes
          ? t('Corrected original {{number}}', { number: original.number })
          : t('Official original {{number}}', { number: original.number })
      } · ${formatTimestampInBeijingTime(original.issued_at)}`,
      url: `${base}/originals/${original.number}`,
      original: true,
    })
  }
  const first = files[0]
  return (
    <BillingExportButton
      disabled={props.disabled}
      triggerLabel={
        first?.original
          ? t('Official original {{number}}', { number: originals[0].number })
          : undefined
      }
      report={
        first
          ? {
              ...first,
              files,
              title: t('Export bill'),
              description: partial
                ? t(
                    'The partial review copy includes only covered dates and cannot be issued as an official invoice.'
                  )
                : undefined,
              filters:
                partial && coverage.missing_intervals.length > 0
                  ? t('Missing dates: {{dates}}', {
                      dates: formatInvoiceIntervals(coverage.missing_intervals),
                    })
                  : undefined,
              range: `${props.params.start_date} – ${props.params.end_date}`,
              cutoff: delivery
                ? formatTimestampInBeijingTime(coverage?.as_of)
                : undefined,
              status:
                !partial && delivery?.issuance_enabled && !delivery.can_issue
                  ? t(
                      'Official issuance requires a closed period and complete evidence.'
                    )
                  : undefined,
              refresh: () => {
                props.refresh()
                void history.refetch()
              },
            }
          : undefined
      }
    />
  )
}
