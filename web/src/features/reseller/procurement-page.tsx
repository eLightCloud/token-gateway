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
import { useQuery } from '@tanstack/react-query'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { BillingAmountBasis } from '@/components/billing/billing-display-amount'
import { billingDiscountCSVFormat } from '@/components/billing/billing-discount'
import { StaticDataTable } from '@/components/data-table'
import { SectionPageLayout } from '@/components/layout'
import { Button } from '@/components/ui/button'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { BillingExportButton } from '@/features/billing-export/report-export-button'
import { BillingStatement } from '@/features/billing-statements/billing-statement'
import { formatTimestampInBeijingTime } from '@/features/organizations/beijing-time'
import { toIntlLocale } from '@/i18n/languages'
import { formatBillQuota } from '@/lib/billing-amount'
import { useAuthStore } from '@/stores/auth-store'

import {
  resellerKey,
  resellerRequest,
  type Adjustment,
  type ResellerAccount,
} from './api'
import { ResellerBillingTable } from './billing-page'
import {
  ProcurementSummary,
  ResellerQueryStatus,
} from './shared'

function ProcurementAdjustments() {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const userID = useAuthStore((s) => s.auth.user?.id)
  const [after, setAfter] = useState(0)
  const [until, setUntil] = useState(() => Math.floor(Date.now() / 1000) + 1)
  const query = useQuery({
    meta: { errorToast: false },
    queryKey: resellerKey(userID, 'procurement-adjustments', after, until),
    queryFn: () =>
      resellerRequest<{
        account: ResellerAccount
        items: Adjustment[]
        next_cursor: number
        until: number
      }>(`/api/reseller/self/procurement?after=${after}&until=${until}`),
  })
  return (
    <div className='space-y-2'>
      {query.data && (
        <ProcurementSummary account={query.data.account} compact />
      )}
      <div className='flex flex-wrap items-center justify-between gap-2'>
        <p className='text-muted-foreground text-xs'><BillingAmountBasis /></p>
        <Button
          variant='outline'
          onClick={() => {
            setAfter(0)
            setUntil(Math.floor(Date.now() / 1000) + 1)
            void query.refetch()
          }}
        >
          {t('Refresh')}
        </Button>
        <BillingExportButton
          report={
            query.data
              ? {
                  title: t('Export transaction details'),
                  file: t('Quota adjustments'),
                  range: t('All activity through {{cutoff}}', {
                    cutoff: formatTimestampInBeijingTime(query.data.until - 1),
                  }),
                  cutoff: formatTimestampInBeijingTime(query.data.until - 1),
                  url: `/api/reseller/self/procurement/export?until=${query.data.until}&format=${billingDiscountCSVFormat}`,
                }
              : undefined
          }
          disabled={query.isPending || query.isError}
        />
      </div>
      <ResellerQueryStatus
        pending={query.isPending}
        error={query.isError}
        retry={() => void query.refetch()}
      />
      {query.data && (
        <StaticDataTable
          data={query.data.items}
          getRowKey={(row) => row.id}
          emptyContent={t('No results')}
          columns={[
            {
              id: 'operation',
              header: t('Operation ID'),
              cell: (row) => row.operation_id,
            },
            {
              id: 'mode',
              header: t('Transaction type'),
              cell: (row) => (row.mode === 'add' ? t('Credit quota') : t('Debit quota')),
            },
            {
              id: 'amount',
              header: t('Adjustment amount'),
              cell: (row) => formatBillQuota(row.quota, locale),
            },
            {
              id: 'before',
              header: t('Balance before adjustment'),
              cell: (row) => formatBillQuota(row.before, locale),
            },
            {
              id: 'after',
              header: t('Balance after adjustment'),
              cell: (row) => formatBillQuota(row.after, locale),
            },
            { id: 'reason', header: t('Reason'), cell: (row) => row.reason },
            {
              id: 'time',
              header: t('Business time (Beijing time)'),
              cell: (row) => formatTimestampInBeijingTime(row.occurred_at),
            },
            {
              id: 'operator',
              header: t('Operator ID'),
              cell: (row) => row.operator_id,
            },
          ]}
        />
      )}
      <div className='flex gap-2'>
        <Button variant='outline' disabled={!after} onClick={() => setAfter(0)}>
          {t('First page')}
        </Button>
        <Button
          variant='outline'
          disabled={!query.data?.next_cursor}
          onClick={() => setAfter(query.data?.next_cursor ?? 0)}
        >
          {t('Next page')}
        </Button>
      </div>
    </div>
  )
}

export function ResellerProcurementPage() {
  const { t } = useTranslation()
  return (
    <SectionPageLayout>
      <SectionPageLayout.Title>
        {t('Agent statement')}
      </SectionPageLayout.Title>
      <SectionPageLayout.Content>
        <Tabs defaultValue='events'>
          <TabsList className='h-auto max-w-full flex-wrap justify-start'>
            <TabsTrigger value='events'>
              {t('Consumption and reservations')}
            </TabsTrigger>
            <TabsTrigger value='adjustments'>
              {t('Quota adjustments')}
            </TabsTrigger>
            <TabsTrigger value='statement'>
              {t('Settlement reconciliation')}
            </TabsTrigger>
          </TabsList>
          <TabsContent value='events'>
            <ResellerBillingTable procurement />
          </TabsContent>
          <TabsContent value='statement'>
            <BillingStatement view='procurement' />
          </TabsContent>
          <TabsContent value='adjustments'>
            <ProcurementAdjustments />
          </TabsContent>
        </Tabs>
      </SectionPageLayout.Content>
    </SectionPageLayout>
  )
}
