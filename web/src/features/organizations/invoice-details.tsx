import { skipToken, useQuery, type QueryKey } from '@tanstack/react-query'
import { ChevronDown } from 'lucide-react'
import { useId, useState, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'

import { ErrorState } from '@/components/error-state'
import { LoadingState } from '@/components/loading-state'
import { Button } from '@/components/ui/button'
import { TableCell } from '@/components/ui/table'
import { translateServerText } from '@/lib/server-error-message'

import {
  getOrganizationInvoiceDetails,
  invoiceDetailsChanged,
} from './invoice-api'
import { OrganizationInvoiceDiscountPanel } from './invoice-discount-panel'
import { formatOrganizationInvoiceUSD } from './invoice-format'
import type {
  OrganizationInvoice,
  OrganizationInvoiceAccountAmount,
  OrganizationInvoiceDetails,
  OrganizationInvoiceParams,
} from './invoice-types'

export function InvoiceAccountAmountCells(props: {
  accounts: OrganizationInvoice['accounts']
  amounts?: OrganizationInvoiceAccountAmount[]
}) {
  const amounts = new Map(
    props.amounts?.map((amount) => [amount.user_id, amount.gross_amount_usd])
  )
  return props.accounts.map((account) => (
    <TableCell key={account.user_id} className='text-right tabular-nums'>
      {formatOrganizationInvoiceUSD(amounts.get(account.user_id) ?? '', true)}
    </TableCell>
  ))
}

export function OrganizationInvoiceBreakdown(props: {
  invoice?: OrganizationInvoice
  params: OrganizationInvoiceParams
  organizationId?: number
  queryKey: QueryKey
  refresh: () => void
  disabled: boolean
  children: (details?: OrganizationInvoiceDetails) => ReactNode
}) {
  const { t } = useTranslation()
  const tableId = useId()
  const [expanded, setExpanded] = useState(false)
  const version = props.invoice?.export?.version
  const query = useQuery({
    queryKey: [...props.queryKey, 'details', version],
    queryFn: version
      ? ({ signal }) =>
          getOrganizationInvoiceDetails(
            props.params,
            props.organizationId,
            version,
            signal
          )
      : skipToken,
    enabled: false,
    gcTime: 0,
    retry: false,
    meta: { errorToast: false },
  })
  const details = expanded ? query.data : undefined
  const expired = query.error?.message === invoiceDetailsChanged

  return (
    <>
      {version ? (
        <div className='flex flex-wrap items-center gap-3'>
          <Button
            variant='outline'
            size='sm'
            className='group/details'
            aria-expanded={expanded}
            aria-controls={tableId}
            disabled={props.disabled}
            onClick={() => {
              if (!expanded && query.isPending && !query.isFetching) {
                void query.refetch()
              }
              setExpanded(!expanded)
            }}
          >
            {expanded
              ? t('Hide account and discount details')
              : t('Show account and discount details')}
            <ChevronDown
              aria-hidden='true'
              data-icon='inline-end'
              className='group-aria-expanded/details:rotate-180'
            />
          </Button>
          {expanded && query.isFetching ? (
            <span role='status'>
              <LoadingState
                inline
                size='sm'
                message={t('Loading invoice details...')}
              />
            </span>
          ) : null}
        </div>
      ) : null}
      <div id={tableId} className='space-y-3'>
        {expanded && query.isError ? (
          <ErrorState
            className='min-h-40'
            title={t('Failed to load invoice details')}
            description={translateServerText(t, query.error.message)}
            onRetry={expired ? undefined : () => void query.refetch()}
            action={
              expired ? (
                <Button
                  size='sm'
                  variant='outline'
                  disabled={props.disabled}
                  onClick={props.refresh}
                >
                  {t('Refresh results')}
                </Button>
              ) : undefined
            }
          />
        ) : null}
        {props.children(details)}
        {details && props.invoice ? (
          <OrganizationInvoiceDiscountPanel
            invoice={{ ...props.invoice, discounts: details.discounts }}
          />
        ) : null}
      </div>
    </>
  )
}
