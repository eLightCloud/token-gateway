import { useTranslation } from 'react-i18next'

import { downloadBillingReport } from '@/features/billing-export/download'
import {
  BillingExportButton,
  type BillingExportReport,
} from '@/features/billing-export/report-export-button'

import {
  customerBillExportUrl,
  issueCustomerBill,
  type CustomerBillData,
} from '../customer-bill-api'

export function CustomerBillExportButton({
  bill,
  allowIssue,
  period,
  cutoff,
  refresh,
}: {
  bill?: CustomerBillData
  allowIssue: boolean
  period: string
  cutoff: string
  refresh: () => void
}) {
  const { t } = useTranslation()
  const label = t('Export official bill')
  if (!bill) return <BillingExportButton triggerLabel={label} />

  const files: NonNullable<BillingExportReport['files']> = []
  if (bill.issued) {
    files.push({
      file: t('Official original {{number}}', {
        number: bill.issued.version.slice(-8),
      }),
      url: customerBillExportUrl({ ...bill, ...bill.issued }),
      original: true,
    })
  }
  if (
    allowIssue &&
    !bill.under_review &&
    bill.version !== bill.issued?.version
  ) {
    const url = customerBillExportUrl(bill)
    files.push({
      file: t('Customer bill'),
      url,
      run: async (signal) => {
        await issueCustomerBill(bill, signal)
        refresh()
        await downloadBillingReport(url, signal)
      },
    })
  }

  const first = files[0]
  return (
    <BillingExportButton
      triggerLabel={first?.original ? first.file : label}
      report={
        first
          ? {
              ...first,
              files,
              title: t('Export customer bill'),
              description: t(
                'Includes all wallet transactions and consumption details in this billing period.'
              ),
              range: period,
              filters: `${bill.name} · #${bill.customer_id} · USD`,
              cutoff,
              refresh,
              pinned: Boolean(bill.issued),
            }
          : undefined
      }
    />
  )
}
