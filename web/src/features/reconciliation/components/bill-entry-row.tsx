/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/
import { ArrowDown01Icon } from '@hugeicons/core-free-icons'
import { HugeiconsIcon } from '@hugeicons/react'
import type { ReactNode } from 'react'
import { useTranslation } from 'react-i18next'

import { BillingDiscountDetail } from '@/components/billing/billing-discount'
import { BillingDisplayAmount } from '@/components/billing/billing-display-amount'
import { CopyButton } from '@/components/copy-button'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import {
  Collapsible,
  CollapsibleContent,
  CollapsibleTrigger,
} from '@/components/ui/collapsible'
import { TableCell, TableRow } from '@/components/ui/table'
import { toIntlLocale } from '@/i18n/languages'
import { formatTimestampInBeijingTime } from '@/lib/beijing-time'
import { formatBillQuota } from '@/lib/billing-amount'
import { formatNumber } from '@/lib/format'
import { cn } from '@/lib/utils'

import { formatPlatformBillUSD } from '../customer-bill-money'
import type { BillEntry } from '../types'

function BillEntryFact(props: {
  label: string
  children: ReactNode
  className?: string
}) {
  return (
    <div className={cn('min-w-0', props.className)}>
      <dt data-table-text='secondary' className='text-muted-foreground'>
        {props.label}
      </dt>
      <dd className='wrap-anywhere'>{props.children}</dd>
    </div>
  )
}

function BillRequestId(props: { label: string; value: string }) {
  const { t } = useTranslation()
  return (
    <BillEntryFact label={props.label}>
      {props.value ? (
        <div className='flex items-start gap-1'>
          <span data-table-text='secondary' className='min-w-0 pt-1'>
            {props.value}
          </span>
          <CopyButton
            value={props.value}
            className='size-7'
            aria-label={t('Copy {{field}}', { field: props.label })}
          />
        </div>
      ) : (
        '—'
      )}
    </BillEntryFact>
  )
}

function BillEntryDetails(props: { entry: BillEntry; customer?: boolean }) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.language)
  const entry = props.entry

  return (
    <div className='grid gap-x-6 gap-y-4 py-2 sm:grid-cols-2 lg:grid-cols-[1fr_1fr_1.6fr]'>
      <div className='min-w-0 space-y-2'>
        <h3>{t('Billing')}</h3>
        <dl className='grid grid-cols-2 gap-2 sm:block sm:space-y-2'>
          {props.customer && (
            <BillEntryFact
              label={t('Billing exchange rate')}
              className='col-span-2'
            >
              {entry.money_snapshot
                ? t('1 USD = {{rate}} CNY', {
                    rate: entry.money_snapshot.exchange_rate,
                  })
                : t('Historical exchange rate unavailable')}
            </BillEntryFact>
          )}
          <BillEntryFact label={t('Billing quota')}>
            {formatNumber(entry.quota, locale)}
          </BillEntryFact>
          <BillEntryFact label={t('Input Tokens')}>
            {formatNumber(entry.prompt_tokens, locale)}
          </BillEntryFact>
          <BillEntryFact label={t('Output Tokens')}>
            {formatNumber(entry.completion_tokens, locale)}
          </BillEntryFact>
        </dl>
      </div>
      <div className='min-w-0 space-y-2'>
        <h3>{t('Account')}</h3>
        <dl className='space-y-2'>
          <BillEntryFact label={t('User')}>
            {[entry.username, entry.user_id ? `#${entry.user_id}` : '']
              .filter(Boolean)
              .join(' · ') || '—'}
          </BillEntryFact>
          <BillEntryFact label={t('Organization')}>
            {entry.organization_name || '—'}
          </BillEntryFact>
          <BillEntryFact label={t('Token')}>
            {[entry.token_name, entry.token_id ? `#${entry.token_id}` : '']
              .filter(Boolean)
              .join(' · ') || '—'}
          </BillEntryFact>
        </dl>
      </div>
      <div className='min-w-0 space-y-2 sm:col-span-2 lg:col-span-1'>
        <h3>{t('Request')}</h3>
        <dl className='space-y-2'>
          <BillRequestId
            label={t('Local request ID')}
            value={entry.request_id}
          />
          <BillRequestId
            label={t('Upstream Request ID')}
            value={entry.upstream_request_id}
          />
          <BillEntryFact label={t('Channel')}>
            {[
              entry.channel_name,
              entry.channel_id ? `#${entry.channel_id}` : '',
            ]
              .filter(Boolean)
              .join(' · ') || '—'}
          </BillEntryFact>
          <BillEntryFact label={t('Current channel API address')}>
            {entry.channel_api_address || t('Unknown API address')}
          </BillEntryFact>
        </dl>
      </div>
    </div>
  )
}

export function BillEntryRow(props: { entry: BillEntry; customer?: boolean }) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const entry = props.entry
  const refund = entry.type === 'refund'
  const [date, time] = formatTimestampInBeijingTime(entry.created_at).split(' ')

  return (
    <Collapsible render={<tbody />}>
      <TableRow>
        <TableCell className='pl-3 leading-5 whitespace-normal sm:pl-5'>
          <span className='block wrap-anywhere'>{entry.model_name || '—'}</span>
          <Badge
            variant={refund ? 'warning' : 'secondary'}
            className='mt-0.5 max-w-full whitespace-normal'
            data-table-text='secondary'
          >
            {refund ? t('Refund') : t('Consumption')}
          </Badge>
        </TableCell>
        <TableCell className='text-right leading-5 wrap-anywhere whitespace-normal'>
          {props.customer ? (
            <BillingDisplayAmount
              quota={entry.quota}
              snapshot={entry.money_snapshot}
            />
          ) : (
            formatPlatformBillUSD(entry.quota, locale)
          )}
          {props.customer && !refund ? (
            <span className='text-muted-foreground block text-xs'>
              {t('Customer discount')}{' '}
              <BillingDiscountDetail
                compact
                price={entry.pricing}
                format={(quota) => formatBillQuota(quota, locale)}
                status={entry.pricing_status}
                kind={entry.type}
              />
            </span>
          ) : null}
        </TableCell>
        <TableCell className='text-muted-foreground pr-0 pl-2 leading-5 sm:pl-6'>
          <time dateTime={time ? `${date}T${time}+08:00` : undefined}>
            <span data-table-text='secondary' className='block sm:text-sm'>
              {date}
            </span>
            <span data-table-text='secondary'>{time}</span>
          </time>
        </TableCell>
        <TableCell className='px-1 text-right sm:pr-5'>
          <CollapsibleTrigger
            render={
              <Button
                variant='ghost'
                size='sm'
                className='group/record size-11 px-0 sm:h-8 sm:w-auto sm:px-2'
              />
            }
          >
            <span className='sr-only sm:not-sr-only'>{t('View details')}</span>
            <HugeiconsIcon
              icon={ArrowDown01Icon}
              strokeWidth={2}
              className='group-aria-expanded/record:rotate-180'
              aria-hidden='true'
            />
          </CollapsibleTrigger>
        </TableCell>
      </TableRow>
      <CollapsibleContent render={<TableRow className='bg-muted/35' />}>
        <TableCell colSpan={4} className='px-3 py-3 whitespace-normal sm:px-5'>
          <BillEntryDetails entry={entry} customer={props.customer} />
          {props.customer && !refund ? (
            <div className='mt-3'>
              <p className='text-sm font-medium'>{t('Customer discount')}</p>
              <BillingDiscountDetail
                price={entry.pricing}
                format={(quota) => formatBillQuota(quota, locale)}
                status={entry.pricing_status}
                kind={entry.type}
              />
            </div>
          ) : null}
        </TableCell>
      </CollapsibleContent>
    </Collapsible>
  )
}
