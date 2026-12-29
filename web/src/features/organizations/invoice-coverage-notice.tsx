import { useTranslation } from 'react-i18next'

import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { toIntlLocale } from '@/i18n/languages'
import { formatNumber } from '@/lib/format'

import { organizationInvoiceFailureMessage } from './invoice-failure'
import { formatInvoiceIntervals } from './invoice-presentation'
import type { OrganizationInvoice } from './invoice-types'

export function OrganizationInvoiceCoverageNotice(props: {
  invoice: OrganizationInvoice
}) {
  const { t, i18n } = useTranslation()
  const invoice = props.invoice
  const coverage = invoice.coverage
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  return (
    <>
      {coverage.status === 'partial' ? (
        <Alert role='status'>
          <AlertTitle>
            {t('Partial invoice. Amounts include only the covered dates.')}
          </AlertTitle>
          <AlertDescription>
            <dl className='grid grid-cols-[auto_minmax(0,1fr)] gap-x-4 gap-y-1 tabular-nums'>
              <dt>{t('Covered dates')}</dt>
              <dd>{formatInvoiceIntervals(coverage.covered_intervals)}</dd>
              {coverage.missing_intervals.length > 0 ? (
                <>
                  <dt>{t('Missing dates')}</dt>
                  <dd>{formatInvoiceIntervals(coverage.missing_intervals)}</dd>
                </>
              ) : null}
            </dl>
          </AlertDescription>
        </Alert>
      ) : null}
      {invoice.pending_settlement_count > 0 ? (
        <Alert role='status'>
          <AlertTitle>
            {t('Confirmed tasks awaiting settlement: {{count}}', {
              count: formatNumber(invoice.pending_settlement_count, locale),
            })}
          </AlertTitle>
          <AlertDescription>
            {t(
              'These fees are included in confirmed consumption. Wallet flows show only posted amounts.'
            )}
          </AlertDescription>
        </Alert>
      ) : null}
      {invoice.failure_reason ? (
        <Alert variant='destructive'>
          {organizationInvoiceFailureMessage(invoice.failure_reason, t)}
        </Alert>
      ) : null}
    </>
  )
}
