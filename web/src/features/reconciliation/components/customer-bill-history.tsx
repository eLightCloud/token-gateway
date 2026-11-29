import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import { unixTimestampToBeijingDateInput } from '@/lib/beijing-time'

import type { CustomerBillMonth } from '../customer-bill-api'

export function CustomerBillHistory(props: {
  items: CustomerBillMonth[]
  money: (value?: string) => string
  page: number
  more: boolean
  busy: boolean
  onPage: (page: number) => void
  onOpen: (month: CustomerBillMonth) => void
}) {
  const { t } = useTranslation()
  return (
    <section className='rounded-lg border'>
      <div className='flex flex-wrap items-baseline gap-x-2 px-3 py-2'>
        <h2 className='font-semibold'>{t('Bill history')}</h2>
        <span className='text-muted-foreground text-xs'>
          {t('Beijing Time')} · USD
        </span>
      </div>
      {props.items.length > 0 ? (
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>{t('Billing period')}</TableHead>
              <TableHead className='text-right'>
                {t('Opening balance')}
              </TableHead>
              <TableHead className='text-right'>{t('Period inflow')}</TableHead>
              <TableHead className='text-right'>
                {t('Period outflow')}
              </TableHead>
              <TableHead className='text-right'>
                {t('Closing balance')}
              </TableHead>
              <TableHead className='text-right'>
                {t('Net consumption')}
              </TableHead>
              <TableHead>{t('Status')}</TableHead>
              <TableHead>
                <span className='sr-only'>{t('View bill')}</span>
              </TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {props.items.map((item) => (
              <TableRow key={item.from} className='tabular-nums'>
                <TableCell>
                  {unixTimestampToBeijingDateInput(item.from).slice(0, 7)}
                </TableCell>
                <TableCell className='text-right'>
                  {props.money(item.opening)}
                </TableCell>
                <TableCell className='text-right'>
                  {props.money(item.inflow)}
                </TableCell>
                <TableCell className='text-right'>
                  {props.money(item.outflow)}
                </TableCell>
                <TableCell className='text-right'>
                  {props.money(item.closing)}
                </TableCell>
                <TableCell className='text-right'>
                  {props.money(item.net)}
                </TableCell>
                <TableCell className='text-muted-foreground'>
                  {item.under_review
                    ? t('Customer bill is being reconciled')
                    : t('Reconciled')}
                </TableCell>
                <TableCell className='text-right'>
                  <Button
                    size='sm'
                    variant='ghost'
                    onClick={() => props.onOpen(item)}
                  >
                    {t('View bill')}
                  </Button>
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      ) : (
        <p className='text-muted-foreground px-3 py-6'>{t('No past bills')}</p>
      )}
      {(props.more || props.page > 1) && (
        <div className='flex justify-end gap-2 p-2'>
          <Button
            size='sm'
            variant='outline'
            disabled={props.busy || props.page === 1}
            onClick={() => props.onPage(props.page - 1)}
          >
            {t('Previous page')}
          </Button>
          <Button
            size='sm'
            variant='outline'
            disabled={props.busy || !props.more}
            onClick={() => props.onPage(props.page + 1)}
          >
            {t('Next page')}
          </Button>
        </div>
      )}
    </section>
  )
}
