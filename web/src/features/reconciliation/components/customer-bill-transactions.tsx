import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Skeleton } from '@/components/ui/skeleton'
import { BillingExportButton } from '@/features/billing-export/report-export-button'

import {
  customerBillExportUrl,
  type CustomerBillData,
  type CustomerBillPages,
  type CustomerBillTransactionKind,
} from '../customer-bill-api'
import { CustomerBillRows } from './customer-bill-rows'

export function CustomerBillTransactions(props: {
  bill: CustomerBillData
  pages: CustomerBillPages
  money: (value?: string) => string
  busy: boolean
  loading: boolean
  period: string
  cutoff: string
  refresh: () => void
  onChange: (pages: CustomerBillPages) => void
}) {
  const { t } = useTranslation()
  const [reference, setReference] = useState(
    props.pages.transaction_reference ?? ''
  )
  const modes: { value: CustomerBillTransactionKind; label: string }[] = [
    { value: 'all', label: t('All transactions') },
    { value: 'wallet', label: t('Wallet movements') },
    { value: 'expenses', label: t('Consumption and refunds') },
  ]
  const appliedMode = modes.find(
    (mode) => mode.value === props.pages.transaction_kind
  )?.label
  const exportLabel = t('Export filtered CSV')

  return (
    <div className='rounded-lg border'>
      {props.bill.expense_coverage_limited && (
        <p role='status' className='text-muted-foreground px-3 pt-2 text-sm'>
          {t('Records may be incomplete')}
        </p>
      )}
      <div className='flex flex-wrap items-center justify-between gap-2 px-3 py-2'>
        <div
          role='group'
          aria-label={t('Transaction type')}
          className='flex flex-wrap gap-1'
        >
          {modes.map((mode) => {
            const active = mode.value === props.pages.transaction_kind
            return (
              <Button
                key={mode.value}
                variant={active ? 'secondary' : 'ghost'}
                size='sm'
                aria-pressed={active}
                onClick={() => {
                  if (active) return
                  props.onChange({
                    ...props.pages,
                    transaction_page: 1,
                    transaction_kind: mode.value,
                    as_of: props.bill.as_of,
                  })
                }}
              >
                {mode.label}
              </Button>
            )
          })}
        </div>
        <div className='flex min-w-0 flex-wrap items-center gap-2'>
          <form
            className='flex min-w-0 gap-2'
            role='search'
            onSubmit={(event) => {
              event.preventDefault()
              const value = reference.trim() || undefined
              if (value === props.pages.transaction_reference) return
              props.onChange({
                ...props.pages,
                transaction_page: 1,
                transaction_reference: value,
                as_of: props.bill.as_of,
              })
            }}
          >
            <Input
              type='search'
              className='h-8 w-56 min-w-0'
              aria-label={t('Request ID, reference or refund number')}
              placeholder={t('Request ID, reference or refund number')}
              value={reference}
              maxLength={256}
              onChange={(event) => setReference(event.target.value)}
            />
            <Button type='submit' size='sm' variant='outline'>
              {t('Search')}
            </Button>
          </form>
          <BillingExportButton
            triggerLabel={exportLabel}
            disabled={props.busy || props.loading}
            report={{
              title: exportLabel,
              file: t('Transaction details'),
              url: customerBillExportUrl(props.bill, props.pages),
              range: props.period,
              filters: [
                props.bill.name,
                appliedMode,
                props.pages.transaction_reference,
              ]
                .filter(Boolean)
                .join(' · '),
              cutoff: props.cutoff,
              refresh: props.refresh,
            }}
          />
        </div>
      </div>
      {props.loading ? (
        <div role='status' aria-label={t('Loading...')} className='p-3'>
          <Skeleton className='h-28 w-full' />
        </div>
      ) : (
        <CustomerBillRows
          rows={props.bill.transactions ?? []}
          money={props.money}
          customerId={props.bill.customer_id}
          page={props.pages.transaction_page}
          more={props.bill.transactions_more}
          busy={props.busy}
          underReview={props.bill.under_review}
          filtered={
            props.pages.transaction_kind !== 'all' ||
            Boolean(props.pages.transaction_reference)
          }
          onPage={(page) =>
            props.onChange({
              ...props.pages,
              transaction_page: page,
              as_of: props.bill.as_of,
            })
          }
        />
      )}
    </div>
  )
}
