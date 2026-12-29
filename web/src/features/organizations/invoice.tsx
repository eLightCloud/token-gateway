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
import { CalendarDays, RefreshCw } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { useBillingDateRange } from '@/components/billing/use-billing-date-range'
import { EmptyState } from '@/components/empty-state'
import { ErrorState } from '@/components/error-state'
import { SectionPageLayout } from '@/components/layout'
import { Button } from '@/components/ui/button'
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from '@/components/ui/card'
import {
  Empty,
  EmptyDescription,
  EmptyHeader,
  EmptyMedia,
  EmptyTitle,
} from '@/components/ui/empty'
import { Skeleton } from '@/components/ui/skeleton'
import {
  Table,
  TableBody,
  TableCell,
  TableFooter,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import { useAuthStore } from '@/stores/auth-store'

import { getOrganizationSelf, organizationKeys } from './api'
import { organizationInvoiceCategoryName } from './invoice-category'
import { OrganizationInvoiceCoverageNotice } from './invoice-coverage-notice'
import { getBeijingInvoiceDefaultRange } from './invoice-default-range'
import {
  InvoiceAccountAmountCells,
  OrganizationInvoiceBreakdown,
} from './invoice-details'
import { OrganizationInvoiceExportButton } from './invoice-export-button'
import { organizationInvoiceFailureMessage } from './invoice-failure'
import { OrganizationInvoiceFilterBar } from './invoice-filter-bar'
import { OrganizationInvoiceFinancialHeader } from './invoice-financial-header'
import { OrganizationInvoiceFinancialSummary } from './invoice-financial-summary'
import {
  formatInvoiceConsumption,
  formatOrganizationInvoiceUSD,
} from './invoice-format'
import { OrganizationInvoiceOverview } from './invoice-overview'
import { useInvoicePagination } from './invoice-pagination'
import { formatInvoiceIntervals } from './invoice-presentation'
import type {
  OrganizationInvoice,
  OrganizationInvoiceDetails,
} from './invoice-types'
import {
  invoiceProgressPaused,
  isOrganizationInvoiceGenerating,
} from './organization-invoice-progress-options'
import { OrganizationRecalculateButton } from './organization-recalculate-button'
import { useOrganizationInvoiceQuery } from './use-organization-invoice-query'

type OrganizationInvoicePanelProps = {
  enabled?: boolean
  organizationId?: number
  currentOrganizationId?: number
}

function InvoiceTableSkeleton() {
  return (
    <div className='space-y-2 p-4'>
      <Skeleton className='h-10 w-full' />
      <Skeleton className='h-12 w-full' />
      <Skeleton className='h-12 w-full' />
      <Skeleton className='h-12 w-full' />
    </div>
  )
}

function InvoiceEmptyState(props: { partial: boolean }) {
  const { t } = useTranslation()
  return (
    <Empty className='min-h-56'>
      <EmptyHeader>
        <EmptyMedia variant='icon'>
          <CalendarDays />
        </EmptyMedia>
        <EmptyTitle>
          {props.partial
            ? t('No recorded usage on covered dates')
            : t('No invoice usage in this period')}
        </EmptyTitle>
        <EmptyDescription>
          {t('Try another billing period or refresh after usage is recorded.')}
        </EmptyDescription>
      </EmptyHeader>
    </Empty>
  )
}

function CategoryInvoiceTable(props: {
  invoice?: OrganizationInvoice
  details?: OrganizationInvoiceDetails
  isLoading: boolean
}) {
  const { t } = useTranslation()
  const { pageRows, pager } = useInvoicePagination(
    props.details ? props.details.category_rows : props.invoice?.category_rows,
    t('Model category consumption summary')
  )
  if (props.isLoading) return <InvoiceTableSkeleton />
  const partial = props.invoice?.coverage.status === 'partial'
  if (!props.invoice || !pageRows.length) {
    return <InvoiceEmptyState partial={partial} />
  }
  const accounts = props.details ? props.invoice.accounts : []

  return (
    <>
      <Table className='min-w-max'>
        <TableHeader>
          <TableRow>
            <TableHead className='bg-background sticky left-0 z-10 min-w-40'>
              {t('Model category')}
            </TableHead>
            {accounts.map((account) => (
              <TableHead key={account.user_id} className='min-w-32 text-right'>
                <span className='block'>{account.username}</span>
                {account.display_name ? (
                  <span className='text-muted-foreground block font-normal'>
                    {account.display_name}
                  </span>
                ) : null}
              </TableHead>
            ))}
            <TableHead className='min-w-32 text-right'>
              {partial
                ? t('Covered consumption subtotal')
                : t('Consumption total')}
            </TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          {pageRows.map((row) => (
            <TableRow key={row.category_key}>
              <TableCell className='bg-background sticky left-0 z-10 font-medium'>
                <span>
                  {organizationInvoiceCategoryName(
                    row.category_key,
                    row.category_name,
                    row.fallback,
                    t
                  )}
                </span>
                <span className='text-muted-foreground mt-1 block max-w-56 truncate text-xs'>
                  {row.models.join(', ')}
                </span>
              </TableCell>
              {props.details ? (
                <InvoiceAccountAmountCells
                  accounts={accounts}
                  amounts={row.account_amounts}
                />
              ) : null}
              <TableCell className='text-right font-medium tabular-nums'>
                {formatOrganizationInvoiceUSD(row.gross_amount_usd)}
              </TableCell>
            </TableRow>
          ))}
        </TableBody>
        <TableFooter>
          <TableRow>
            <TableCell className='bg-muted sticky left-0 z-10 font-semibold'>
              {partial ? t('Covered consumption subtotal') : t('Total')}
            </TableCell>
            {accounts.map((account) => (
              <TableCell
                key={account.user_id}
                className='text-right tabular-nums'
              >
                {formatOrganizationInvoiceUSD(account.gross_amount_usd)}
              </TableCell>
            ))}
            <TableCell className='text-right font-semibold tabular-nums'>
              {formatInvoiceConsumption(props.invoice)}
            </TableCell>
          </TableRow>
        </TableFooter>
      </Table>
      {pager}
    </>
  )
}

function ModelInvoiceTable(props: {
  invoice?: OrganizationInvoice
  details?: OrganizationInvoiceDetails
  isLoading: boolean
}) {
  const { t } = useTranslation()
  const { pageRows, pager } = useInvoicePagination(
    props.details ? props.details.model_rows : props.invoice?.model_rows,
    t('AI model usage summary')
  )
  if (props.isLoading) return <InvoiceTableSkeleton />
  const partial = props.invoice?.coverage.status === 'partial'
  if (!props.invoice || !pageRows.length) {
    return <InvoiceEmptyState partial={partial} />
  }
  const accounts = props.details ? props.invoice.accounts : []

  return (
    <>
      <Table className='min-w-max'>
        <TableHeader>
          <TableRow>
            <TableHead className='bg-background sticky left-0 z-10 min-w-56'>
              {t('Model')}
            </TableHead>
            {accounts.map((account) => (
              <TableHead key={account.user_id} className='min-w-32 text-right'>
                {account.username}
              </TableHead>
            ))}
            <TableHead className='min-w-32 text-right'>
              {partial ? t('Covered consumption subtotal') : t('Total')}
            </TableHead>
            <TableHead className='min-w-24 text-right'>{t('Share')}</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          {pageRows.map((row) => (
            <TableRow key={row.model_name}>
              <TableCell className='bg-background sticky left-0 z-10 font-medium'>
                {row.model_name}
              </TableCell>
              {props.details ? (
                <InvoiceAccountAmountCells
                  accounts={accounts}
                  amounts={row.account_amounts}
                />
              ) : null}
              <TableCell className='text-right font-medium tabular-nums'>
                {formatOrganizationInvoiceUSD(row.gross_amount_usd)}
              </TableCell>
              <TableCell className='text-right tabular-nums'>
                {row.share_percent}%
              </TableCell>
            </TableRow>
          ))}
        </TableBody>
        <TableFooter>
          <TableRow>
            <TableCell className='bg-muted sticky left-0 z-10 font-semibold'>
              {partial ? t('Covered consumption subtotal') : t('Total')}
            </TableCell>
            {accounts.map((account) => (
              <TableCell
                key={account.user_id}
                className='text-right tabular-nums'
              >
                {formatOrganizationInvoiceUSD(account.gross_amount_usd)}
              </TableCell>
            ))}
            <TableCell className='text-right font-semibold tabular-nums'>
              {formatInvoiceConsumption(props.invoice)}
            </TableCell>
            <TableCell className='text-right'>100.0%</TableCell>
          </TableRow>
        </TableFooter>
      </Table>
      {pager}
    </>
  )
}

const organizationInvoiceBuildStageLabels: Record<string, string> = {
  pending: 'Waiting for the invoice builder',
  baseline: 'Preparing opening balances',
  usage: 'Aggregating model usage',
  financials: 'Computing fund flows',
  publish: 'Publishing snapshot',
}

function organizationInvoiceBuildStageLabel(stage: string): string {
  return (
    organizationInvoiceBuildStageLabels[stage] ?? 'Building invoice snapshot'
  )
}

export function OrganizationInvoicePanel(props: OrganizationInvoicePanelProps) {
  const userId = useAuthStore((state) => state.auth.user?.id)
  return (
    <OrganizationInvoiceContent
      key={`${props.organizationId}:${props.currentOrganizationId}:${userId}`}
      {...props}
    />
  )
}

function OrganizationInvoiceContent(props: OrganizationInvoicePanelProps) {
  const { t } = useTranslation()
  const authenticatedUserId = useAuthStore((state) => state.auth.user?.id)
  // Default snapshot range: month start through yesterday (Beijing), or the
  // previous full month on the first day of a month when no complete day
  // exists yet.
  const currentRange = getBeijingInvoiceDefaultRange()
  const dateRange = useBillingDateRange({
    initialRange: currentRange,
    required: true,
  })
  const submitted = useOrganizationInvoiceQuery({
    ...props,
    authenticatedUserId,
    initialParams: {
      start_date: currentRange.startDate,
      end_date: currentRange.endDate,
    },
    dateRange,
  })
  const { invoiceQuery, params } = submitted
  const invoice = invoiceQuery.data?.data
  const publicationKey = `${params.start_date}:${params.end_date}:${invoice?.export?.version}`
  const invoiceGenerating = isOrganizationInvoiceGenerating(invoice)
  const published = invoice?.generation_status === 'ready'
  const paused = invoiceProgressPaused(invoiceQuery.data)
  const invoiceOutsideScope = invoice?.generation_status === 'out_of_scope'
  const invoiceFailed = invoice?.generation_status === 'failed'
  const missingDates =
    invoice?.coverage?.status === 'none'
      ? t('Missing dates: {{dates}}', {
          dates: formatInvoiceIntervals(invoice.coverage.missing_intervals),
        })
      : undefined
  const invoiceLoading = invoiceQuery.isLoading
  const invalidRange = !dateRange.isDateRangeValid
  let invoiceError: string | undefined
  if (invoiceQuery.error instanceof Error) {
    invoiceError = invoiceQuery.error.message
  } else if (invoiceFailed) {
    invoiceError = organizationInvoiceFailureMessage(invoice.failure_reason, t)
    if (missingDates) invoiceError += ` ${missingDates}`
  }

  return (
    <div className='space-y-3'>
      <OrganizationInvoiceFilterBar
        dateRange={dateRange}
        currentRange={currentRange}
        appliedRange={{
          startDate: params.start_date,
          endDate: params.end_date,
        }}
        hasChanges={submitted.hasChanges}
        alwaysVisible={Boolean(props.organizationId)}
      >
        <Button
          variant='outline'
          size={props.organizationId ? 'sm' : 'default'}
          disabled={invalidRange || submitted.isRefreshing}
          onClick={submitted.refresh}
          aria-busy={submitted.isRefreshing}
        >
          <RefreshCw data-icon='inline-start' />
          {t('Query')}
        </Button>
        <OrganizationRecalculateButton
          kind='invoice'
          coveredUntil={invoice?.coverage?.as_of}
          organizationId={props.organizationId ?? props.currentOrganizationId}
          scope={`${params.start_date} – ${params.end_date}`}
          pending={submitted.isRecalculating}
          disabled={
            invalidRange ||
            submitted.hasChanges ||
            submitted.isRefreshing ||
            invoiceGenerating ||
            !invoice?.recalculation_token
          }
          onConfirm={submitted.recalculate}
        />
        <OrganizationInvoiceExportButton
          invoice={invoice}
          params={params}
          organizationId={props.organizationId}
          currentOrganizationId={props.currentOrganizationId}
          authenticatedUserId={authenticatedUserId}
          enabled={props.enabled !== false}
          refresh={submitted.retry}
          disabled={
            invalidRange || submitted.hasChanges || submitted.isRefreshing
          }
        />
      </OrganizationInvoiceFilterBar>

      {invoiceError ? (
        <Card>
          <ErrorState
            title={t('Failed to load organization invoice')}
            description={invoiceError}
            onRetry={invoiceFailed ? undefined : submitted.retry}
            className='min-h-64'
          />
        </Card>
      ) : null}
      {invoiceOutsideScope ? (
        <Card>
          <Empty>
            <EmptyHeader>
              <EmptyTitle>{t('No invoice for this period')}</EmptyTitle>
              <EmptyDescription>
                {t('Select dates within the organization’s billing period.')}
              </EmptyDescription>
            </EmptyHeader>
          </Empty>
        </Card>
      ) : null}
      {!invoiceError && !invoiceOutsideScope ? (
        <>
          {invoiceGenerating ? (
            <Card>
              <CardContent className='text-muted-foreground space-y-1 py-10 text-center text-sm'>
                <p>
                  {invoice?.build?.period?.start_date &&
                  invoice?.build?.period?.end_date
                    ? t('Building {{start}} – {{end}} invoice', {
                        start: invoice.build.period.start_date,
                        end: invoice.build.period.end_date,
                      })
                    : t('Generating...')}
                  {published
                    ? ` · ${t('Showing the last published result')}`
                    : ''}
                </p>
                {missingDates ? <p>{missingDates}</p> : null}
                <p>
                  {paused
                    ? t(
                        'Automatic updates paused because progress has not changed. Select Query to check again.'
                      )
                    : t(
                        'This query will update automatically when processing finishes.'
                      )}
                </p>
                {invoice?.build?.stage ? (
                  <p className='text-xs'>
                    {t(organizationInvoiceBuildStageLabel(invoice.build.stage))}
                    {invoice.build.progress
                      ? ` · ${invoice.build.progress}%`
                      : ''}
                  </p>
                ) : null}
              </CardContent>
            </Card>
          ) : null}
          {invoice?.generation_status === 'unavailable' ? (
            <EmptyState
              bordered
              className='min-h-48'
              title={t('No summarized invoice data yet')}
              description={missingDates}
            />
          ) : null}
        </>
      ) : null}
      {!invoiceError && (invoiceLoading || published) ? (
        <>
          {published ? (
            <OrganizationInvoiceCoverageNotice invoice={invoice} />
          ) : null}
          <OrganizationInvoiceOverview
            invoice={invoice}
            params={params}
            isLoading={invoiceLoading}
          />

          <Card className='gap-0 pt-1'>
            <OrganizationInvoiceFinancialHeader
              invoice={invoice}
              isLoading={invoiceLoading}
            />
            <CardContent className='px-0'>
              <OrganizationInvoiceFinancialSummary
                key={publicationKey}
                invoice={invoice}
                isLoading={invoiceLoading}
              />
            </CardContent>
          </Card>

          <OrganizationInvoiceBreakdown
            key={publicationKey}
            invoice={invoice}
            params={params}
            queryKey={submitted.queryKey}
            organizationId={props.organizationId}
            disabled={props.enabled === false || submitted.isRefreshing}
            refresh={submitted.retry}
          >
            {(details) => (
              <>
                <Card size='sm' className='gap-1'>
                  <CardHeader>
                    <CardTitle>
                      {t('Model category consumption summary')}
                    </CardTitle>
                  </CardHeader>
                  <CardContent className='px-0'>
                    <CategoryInvoiceTable
                      invoice={invoice}
                      details={details}
                      isLoading={invoiceLoading}
                    />
                  </CardContent>
                </Card>

                <Card size='sm' className='gap-1'>
                  <CardHeader>
                    <CardTitle>{t('AI model usage summary')}</CardTitle>
                    {details ? (
                      <CardDescription>
                        {t(
                          'Amounts are grouped by account and full model name in USD.'
                        )}
                      </CardDescription>
                    ) : null}
                  </CardHeader>
                  <CardContent className='px-0'>
                    <ModelInvoiceTable
                      invoice={invoice}
                      details={details}
                      isLoading={invoiceLoading}
                    />
                  </CardContent>
                </Card>
              </>
            )}
          </OrganizationInvoiceBreakdown>
        </>
      ) : null}
    </div>
  )
}

export function OrganizationInvoicePage() {
  const { t } = useTranslation()
  const selfQuery = useQuery({
    queryKey: organizationKeys.self,
    queryFn: getOrganizationSelf,
  })
  const self = selfQuery.data?.data
  let selfError: string | undefined
  if (selfQuery.error instanceof Error) {
    selfError = selfQuery.error.message
  } else if (selfQuery.data && !selfQuery.data.success) {
    selfError = selfQuery.data.message || t('Failed to load')
  }

  return (
    <SectionPageLayout>
      <SectionPageLayout.Title>
        {t('Organization invoice')}
      </SectionPageLayout.Title>
      <SectionPageLayout.Content>
        {selfQuery.isLoading ? <InvoiceTableSkeleton /> : null}
        {!selfQuery.isLoading && selfError ? (
          <ErrorState
            title={t('Failed to load organization invoice')}
            description={selfError}
            onRetry={() => {
              void selfQuery.refetch()
            }}
            className='min-h-80'
          />
        ) : null}
        {!selfQuery.isLoading && !selfError && self?.member.role !== 'admin' ? (
          <Empty className='min-h-80'>
            <EmptyHeader>
              <EmptyTitle>{t('Organization admin access required')}</EmptyTitle>
              <EmptyDescription>
                {t('Only organization admins can view and configure invoices.')}
              </EmptyDescription>
            </EmptyHeader>
          </Empty>
        ) : null}
        {!selfError && self?.member.role === 'admin' ? (
          <OrganizationInvoicePanel
            currentOrganizationId={self.organization.id}
          />
        ) : null}
      </SectionPageLayout.Content>
    </SectionPageLayout>
  )
}
