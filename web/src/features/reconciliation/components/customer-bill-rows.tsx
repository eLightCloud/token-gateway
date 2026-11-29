import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import { Table, TableHead, TableHeader, TableRow } from '@/components/ui/table'

import type { CustomerBillTransaction } from '../customer-bill-api'
import { CustomerBillTransactionRow } from './customer-bill-transaction-row'

export function CustomerBillRows(props: {
  rows: CustomerBillTransaction[]
  customerId: number
  money: (value?: string) => string
  page: number
  more: boolean
  busy: boolean
  underReview?: boolean
  filtered?: boolean
  onPage: (page: number) => void
}) {
  const { t } = useTranslation()
  const rowKeys = new Map<string, number>()
  return (
    <>
      {props.rows.length > 0 && (
        <Table>
          <TableHeader className='hidden sm:table-header-group'>
            <TableRow>
              <TableHead>{t('Time (Beijing time)')}</TableHead>
              <TableHead className='text-right'>{t('Amount')}</TableHead>
              <TableHead className='text-right'>
                {t('Wallet movement amount')}
              </TableHead>
              <TableHead className='text-right'>
                {t('Transaction type')}
              </TableHead>
            </TableRow>
          </TableHeader>
          {props.rows.map((tx) => {
            const row = tx.expense ?? tx.wallet ?? tx.wallet_movements?.[0]
            if (!row) return null
            const identity = JSON.stringify([
              row.key,
              row.at,
              row.kind,
              row.request_id,
              row.reference,
              row.refund_number,
              row.amount,
            ])
            const occurrence = (rowKeys.get(identity) ?? 0) + 1
            rowKeys.set(identity, occurrence)
            return (
              <CustomerBillTransactionRow
                key={`${identity}:${occurrence}`}
                transaction={tx}
                row={row}
                customerId={props.customerId}
                money={props.money}
              />
            )
          })}
        </Table>
      )}
      {props.rows.length === 0 && (props.filtered || !props.underReview) && (
        <p className='text-muted-foreground px-3 py-6 text-sm'>
          {props.filtered
            ? t('No matching results')
            : t('No bill records in this period')}
        </p>
      )}
      {(props.more || props.page > 1) && (
        <div className='flex justify-end gap-2 p-2'>
          <Button
            variant='outline'
            size='sm'
            disabled={props.busy || props.page === 1}
            onClick={() => props.onPage(props.page - 1)}
          >
            {t('Previous page')}
          </Button>
          <Button
            variant='outline'
            size='sm'
            disabled={props.busy || !props.more}
            onClick={() => props.onPage(props.page + 1)}
          >
            {t('Next page')}
          </Button>
        </div>
      )}
    </>
  )
}
