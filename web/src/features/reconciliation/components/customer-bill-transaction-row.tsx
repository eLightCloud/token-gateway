import { ChevronRight } from 'lucide-react'
import { useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { CopyButton } from '@/components/copy-button'
import { Button } from '@/components/ui/button'
import {
  Collapsible,
  CollapsibleContent,
  CollapsibleTrigger,
} from '@/components/ui/collapsible'
import { TableBody, TableCell, TableRow } from '@/components/ui/table'
import { formatTimestampInBeijingTime } from '@/lib/beijing-time'

import type {
  CustomerBillRow,
  CustomerBillTransaction,
} from '../customer-bill-api'
import { CustomerBillExpenseDetail } from './customer-bill-expense-detail'
import { CustomerBillPricingLine } from './customer-bill-pricing-line'

export function CustomerBillTransactionRow(props: {
  transaction: CustomerBillTransaction
  row: CustomerBillRow
  customerId: number
  money: (value?: string) => string
}) {
  const { t } = useTranslation()
  const [open, setOpen] = useState(false)
  const trigger = useRef<HTMLButtonElement>(null)
  const tx = props.transaction
  const movements = tx.wallet_movements
  const first = movements?.[0] ?? props.row
  const time = formatTimestampInBeijingTime(first.at)
  const model = props.row.model || first.model
  const request = props.row.kind === 'refund' ? undefined : first.request_id
  const labels: Record<string, string> = {
    settle: t('Settled'),
    refund: t('Refund'),
    topup: t('Top-up'),
    usage: t('Funding deduction'),
    wallet_reserve: t('Wallet reservation'),
    movement_return: t('Funding return'),
    redemption: t('Redemption Code'),
    checkin: t('Check-in Rewards'),
    affiliate_transfer: t('Affiliate quota transfer'),
    invitee_grant: t('Invitee Reward'),
    signup_grant: t('Account opening grant'),
    adjustment: t('Quota adjustment'),
    subscription_purchase: t('Subscription purchased with balance'),
  }
  const statuses = {
    wallet_verified: t('Wallet reconciled'),
    wallet_review: t('Wallet evidence needs review'),
    balance_pending: t('Balance pending confirmation'),
    subscription: t('Paid by subscription'),
  }
  const delta = tx.wallet_amount ?? tx.wallet?.amount
  const failed = tx.outcome === 'failed'

  return (
    <Collapsible
      open={open}
      onOpenChange={setOpen}
      render={<TableBody className='border-b last:border-b-0 [&>tr]:h-auto' />}
    >
      <TableRow
        className='grid cursor-pointer grid-cols-[minmax(0,1fr)_auto] items-center gap-x-1 px-1 sm:table-row'
        onClick={() => setOpen(!open)}
      >
        <TableCell className='col-span-2 col-start-1 row-start-1 min-w-0 py-1 pr-18 sm:pr-2'>
          <CollapsibleTrigger
            render={
              <Button
                variant='ghost'
                className='group/trigger min-h-11 w-full min-w-0 justify-start gap-1.5 px-1 text-left'
              />
            }
            ref={trigger}
            onClick={(event) => event.stopPropagation()}
            onKeyDown={(event) => {
              if (open && event.key === 'Escape') setOpen(false)
            }}
            title={[time, model, request].filter(Boolean).join(' · ')}
          >
            <ChevronRight
              className='size-4 shrink-0 transition-transform group-data-[panel-open]/trigger:rotate-90 motion-reduce:transition-none'
              aria-hidden='true'
            />
            <span className='shrink-0 whitespace-nowrap'>
              <span className='hidden lg:inline'>{time.slice(0, 11)}</span>
              {time.length > 11 ? time.slice(11) : time}
            </span>
            {model && (
              <span className='text-muted-foreground min-w-0 truncate'>
                {model}
              </span>
            )}
            {request && (
              <span className='text-muted-foreground shrink-0 whitespace-nowrap'>
                · {request.slice(-8)}
              </span>
            )}
            <span className='sr-only'>{t('Details')}</span>
          </CollapsibleTrigger>
        </TableCell>
        <TableCell className='col-start-1 row-start-2 whitespace-normal tabular-nums sm:text-right sm:whitespace-nowrap'>
          <span className='text-muted-foreground mr-1 sm:hidden'>
            {t('Amount')}
          </span>
          {props.money(failed ? '0' : tx.expense?.amount)}
        </TableCell>
        <TableCell className='col-start-2 row-start-2 text-right whitespace-normal tabular-nums sm:whitespace-nowrap'>
          <span className='text-muted-foreground mr-1 sm:hidden'>
            {t('Wallet movement')}
          </span>
          {props.money(delta)}
        </TableCell>
        <TableCell className='pointer-events-none col-start-2 row-start-1 max-w-20 text-right whitespace-normal sm:max-w-none'>
          {failed ? t('Failed') : (labels[props.row.kind] ?? props.row.kind)}
        </TableCell>
      </TableRow>
      <CollapsibleContent
        render={<TableRow className='hover:bg-transparent' />}
      >
        <TableCell colSpan={4} className='bg-muted/20 whitespace-normal'>
          {open && (
            <div
              className='min-w-0 space-y-3 px-2 py-2'
              role='region'
              aria-label={t('Transaction details')}
              onKeyDown={(event) => {
                // The log dialog's portal also bubbles events through this row.
                if (
                  event.key !== 'Escape' ||
                  event.defaultPrevented ||
                  !(event.target instanceof Node) ||
                  !event.currentTarget.contains(event.target)
                ) {
                  return
                }
                event.stopPropagation()
                setOpen(false)
                trigger.current?.focus()
              }}
            >
              {failed && (
                <p className='font-medium'>{t('Wallet hold returned')}</p>
              )}
              {tx.reconciliation_status && (
                <p>{statuses[tx.reconciliation_status]}</p>
              )}
              {movements && (
                <ul className='space-y-2'>
                  {movements.map((movement) => (
                    <li
                      key={movement.reference}
                      className='flex flex-wrap items-center gap-x-3 gap-y-1'
                    >
                      <time>{formatTimestampInBeijingTime(movement.at)}</time>
                      <span>
                        {movement.kind === 'usage'
                          ? t('Additional settlement debit')
                          : (labels[movement.kind] ?? movement.kind)}
                      </span>
                      <span className='tabular-nums'>
                        {props.money(movement.amount)}
                      </span>
                      {movement.balance && (
                        <span className='text-muted-foreground'>
                          {t('Balance after')} {props.money(movement.balance)}
                        </span>
                      )}
                      {movement.reference && (
                        <span className='flex min-w-0 items-center gap-1'>
                          <code className='wrap-anywhere'>
                            {movement.reference}
                          </code>
                          <CopyButton
                            value={movement.reference}
                            className='size-6'
                            aria-label={t('Copy {{label}}', {
                              label: t('Wallet reference number'),
                            })}
                          />
                        </span>
                      )}
                    </li>
                  ))}
                </ul>
              )}
              {failed && request && (
                <p className='wrap-anywhere'>
                  {t('Request ID')} {request}
                </p>
              )}
              {tx.pricing && tx.expense && !failed && (
                <CustomerBillPricingLine
                  pricing={tx.pricing}
                  amount={tx.expense.amount}
                  money={props.money}
                />
              )}
              {!failed && (
                <CustomerBillExpenseDetail
                  customerId={props.customerId}
                  row={props.row}
                  wallet={tx.wallet}
                  walletOnly={!tx.expense}
                  money={props.money}
                  unlinkedWallet={Boolean(
                    !movements && !tx.wallet && !tx.reconciliation_status
                  )}
                />
              )}
            </div>
          )}
        </TableCell>
      </CollapsibleContent>
    </Collapsible>
  )
}
