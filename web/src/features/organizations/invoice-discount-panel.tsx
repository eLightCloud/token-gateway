import { useTranslation } from 'react-i18next'

import { BillingDiscountDetail } from '@/components/billing/billing-discount'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'

import { formatOrganizationInvoiceUSD } from './invoice-format'
import { useInvoicePagination } from './invoice-pagination'
import type { OrganizationInvoice } from './invoice-types'

export function OrganizationInvoiceDiscountPanel(props: {
  invoice: OrganizationInvoice
}) {
  const { t } = useTranslation()
  const { discounts, export: delivery } = props.invoice
  const { pageRows, pager } = useInvoicePagination(
    discounts?.rows,
    t('Discount reconciliation')
  )
  if (!delivery || !pageRows.length) return null

  const quotaPerUSD = Number(delivery.quota_per_usd)
  const amount = (quota: number) =>
    `$${formatOrganizationInvoiceUSD(String(quota / quotaPerUSD))}`
  return (
    <Card size='sm' className='gap-2'>
      <CardHeader>
        <CardTitle>{t('Discount reconciliation')}</CardTitle>
      </CardHeader>
      <CardContent className='space-y-2 text-sm'>
        <p>
          {props.invoice.coverage.status === 'partial'
            ? t('Partial invoice review copy')
            : t('Invoice review copy')}
        </p>
        {discounts?.reason === 'source_read_failed' ? (
          <p className='text-muted-foreground'>
            {t('The discount evidence could not be read.')}
          </p>
        ) : null}
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>{t('User')}</TableHead>
              <TableHead>{t('Model')}</TableHead>
              <TableHead>{t('Customer discount')}</TableHead>
              <TableHead>{t('Consumption amount')}</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {pageRows.map((row) => (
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
                  <BillingDiscountDetail
                    kind='consume'
                    format={amount}
                    price={{
                      source: row.source,
                      ratio: String(row.ratio / 1000000),
                      base_quota: row.base_quota,
                      discount_quota: Math.max(
                        0,
                        row.base_quota - row.charged_quota
                      ),
                      markup_quota: Math.max(
                        0,
                        row.charged_quota - row.base_quota
                      ),
                    }}
                  />
                </TableCell>
                <TableCell>{amount(row.charged_quota)}</TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
        {pager}
        {discounts?.status === 'partial' ? (
          <p className='text-muted-foreground'>
            {t('Discount amount includes verifiable consumption only')}
          </p>
        ) : null}
      </CardContent>
    </Card>
  )
}
