import { useTranslation } from 'react-i18next'

import { BillingAppliedRate } from '@/components/billing/billing-discount'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'

import { formatTimestampInBeijingTime } from './beijing-time'
import { formatOrganizationInvoiceUSD } from './invoice-format'
import type { OrganizationInvoice } from './invoice-types'

export function OrganizationInvoiceDiscountPanel(props: {
  invoice: OrganizationInvoice
}) {
  const { t } = useTranslation()
  const { discounts, export: delivery, coverage_period: period } = props.invoice
  const rows = discounts?.rows ?? []
  const available = Boolean(
    delivery && (rows.length > 0 || discounts?.status === 'complete')
  )
  const amount = (quota: number) =>
    formatOrganizationInvoiceUSD(
      String(quota / Number(delivery?.quota_per_usd))
    )
  return (
    <Card size='sm' className='gap-2'>
      <CardHeader>
        <CardTitle>{t('Discount reconciliation')}</CardTitle>
      </CardHeader>
      <CardContent className='space-y-2 text-sm'>
        {period ? (
          <p>
            {t('Coverage: {{start}} to {{end}}', {
              start: period.start_date,
              end: period.end_date,
            })}{' '}
            · {t('Beijing Time')}
          </p>
        ) : null}
        {delivery ? (
          <p>
            {t('Current balance observed at')}:{' '}
            {formatTimestampInBeijingTime(delivery.balance_observed_at)}
          </p>
        ) : null}
        <p>{t('Invoice review copy')}</p>
        {discounts?.reason === 'source_read_failed' ? (
          <p className='text-muted-foreground'>
            {t('The discount evidence could not be read.')}
          </p>
        ) : null}
        {available ? (
          <>
            {rows.length > 0 ? (
              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead>{t('User')}</TableHead>
                    <TableHead>{t('Model')}</TableHead>
                    <TableHead>{t('Applied pricing')}</TableHead>
                    <TableHead>{t('Base amount')}</TableHead>
                    <TableHead>{t('Customer discount')}</TableHead>
                    <TableHead>{t('Consumption amount')}</TableHead>
                    <TableHead>{t('Historical discount amount (CNY)')}</TableHead>
                    <TableHead>{t('Historical consumption amount (CNY)')}</TableHead>
                    <TableHead>{t('Historical conversion note')}</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {rows.slice(0, 10).map((row) => (
                    <TableRow
                      key={JSON.stringify([
                        row.user_id,
                        row.model,
                        row.source,
                        row.ratio,
                      ])}
                    >
                      <TableCell>
                        {props.invoice.accounts.find(
                          (account) => account.user_id === row.user_id
                        )?.username ?? `#${row.user_id}`}
                      </TableCell>
                      <TableCell>{row.model}</TableCell>
                      <TableCell>
                        <BillingAppliedRate
                          source={row.source}
                          ratio={String(row.ratio / 1000000)}
                        />
                      </TableCell>
                      <TableCell>{amount(row.base_quota)}</TableCell>
                      <TableCell>
                        {amount(
                          Math.max(0, row.base_quota - row.charged_quota)
                        )}
                      </TableCell>
                      <TableCell>{amount(row.charged_quota)}</TableCell>
                      <TableCell>
                        {row.historical_records > 0 && row.historical_base_cny != null && row.historical_charged_cny != null
                          ? formatOrganizationInvoiceUSD(String(Math.max(0, Number(row.historical_base_cny) - Number(row.historical_charged_cny))))
                          : '—'}
                      </TableCell>
                      <TableCell>
                        {row.historical_records > 0
                          ? formatOrganizationInvoiceUSD(row.historical_charged_cny ?? '')
                          : '—'}
                      </TableCell>
                      <TableCell>
                        {row.historical_records === 0 && t('Historical exchange rate unavailable')}
                        {row.historical_records > 0 && row.historical_records < row.records
                          && t('Historical amounts include verifiable consumption only')}
                      </TableCell>
                    </TableRow>
                  ))}
                </TableBody>
              </Table>
            ) : null}
            {rows.length > 10 ? (
              <p className='text-muted-foreground'>
                {t('Download the review copy for all discount details.')}
              </p>
            ) : null}
          </>
        ) : (
          <p className='text-muted-foreground'>
            {t('Discount evidence is unavailable for this result.')}
          </p>
        )}
        {discounts?.status === 'partial' ? (
          <p className='text-muted-foreground'>
            {t('Discount amount includes verifiable consumption only')}
          </p>
        ) : null}
      </CardContent>
    </Card>
  )
}
