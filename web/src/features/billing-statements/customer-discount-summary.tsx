import { useTranslation } from 'react-i18next'

import {
  BillingDiscountTotal,
  type BillingDiscountCoverage,
} from '@/components/billing/billing-discount'
import { StaticDataTable } from '@/components/data-table'
import { Button } from '@/components/ui/button'
import {
  Collapsible,
  CollapsibleContent,
  CollapsibleTrigger,
} from '@/components/ui/collapsible'

export type CustomerDiscountSummary = {
  customer_id: number
  confirmed: number
  refund: number
  net: number
  customer_discount?: BillingDiscountCoverage
}

export function BillingCustomerDiscountSummary(props: {
  customers: CustomerDiscountSummary[]
  format: (value: number) => string
}) {
  const { t } = useTranslation()
  const limit = 20
  return (
    <Collapsible className='rounded-lg border'>
      <CollapsibleTrigger
        render={<Button variant='ghost' className='w-full justify-start' />}
      >
        {t('Customer bill summary')}
      </CollapsibleTrigger>
      <CollapsibleContent>
        <StaticDataTable
          data={props.customers.slice(0, limit)}
          getRowKey={(row) => String(row.customer_id)}
          emptyContent={t('No results')}
          columns={[
            {
              id: 'customer',
              header: t('Customer ID'),
              cell: (row) => `#${row.customer_id}`,
            },
            {
              id: 'confirmed',
              header: t('Confirmed consumption'),
              cell: (row) => props.format(row.confirmed),
            },
            {
              id: 'discount',
              header: t('Customer discount'),
              cell: (row) => (
                <BillingDiscountTotal
                  coverage={row.customer_discount}
                  format={props.format}
                />
              ),
            },
            {
              id: 'refund',
              header: t('Post-settlement refunds'),
              cell: (row) => props.format(row.refund),
            },
            {
              id: 'net',
              header: t('Net consumption'),
              cell: (row) => props.format(row.net),
            },
          ]}
        />
        {props.customers.length > limit ? (
          <p className='text-muted-foreground px-3 py-2 text-xs'>
            {t('Export the customer bill summary for all groups.')}
          </p>
        ) : null}
      </CollapsibleContent>
    </Collapsible>
  )
}
