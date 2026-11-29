import { useQuery } from '@tanstack/react-query'
import { Suspense, lazy } from 'react'
import { useTranslation } from 'react-i18next'

import { Dialog } from '@/components/dialog'
import { ErrorState } from '@/components/error-state'
import { LoadingState } from '@/components/loading-state'
import { Button } from '@/components/ui/button'
import { ResellerUsageFacts } from '@/features/reseller/usage-facts'
import { DetailSection } from '@/features/usage-logs/components/dialogs/log-detail-layout'

import {
  getCustomerBillExpenseLog,
  type CustomerBillRow,
} from '../customer-bill-api'

const RequestBreakdown = lazy(() => import('./customer-bill-request-breakdown'))

type UsageLogProps = {
  customerId: number
  row: CustomerBillRow
}

export function CustomerBillUsageLogDialog(props: UsageLogProps) {
  const { t } = useTranslation()
  const original = props.row.kind === 'refund'

  return (
    <Dialog
      title={t('Log Details')}
      description={props.row.model}
      descriptionClassName='pr-8 wrap-anywhere'
      trigger={
        <Button variant='outline' size='sm'>
          {original
            ? t('View original usage log')
            : t('View usage log details')}
        </Button>
      }
      contentClassName='min-w-0 overflow-hidden sm:max-w-3xl'
    >
      <ExpenseUsageLog {...props} />
    </Dialog>
  )
}

function ExpenseUsageLog(props: UsageLogProps) {
  const { t } = useTranslation()
  const canLookUp = Boolean(props.row.request_id && props.row.reference)
  const query = useQuery({
    queryKey: [
      'customer-bill',
      'expense-log',
      props.customerId,
      props.row.kind,
      props.row.request_id,
      props.row.reference,
    ],
    queryFn: ({ signal }) =>
      getCustomerBillExpenseLog(props.customerId, props.row, signal),
    enabled: canLookUp,
    retry: false,
    meta: { errorToast: false },
  })
  const loading = (
    <div role='status' className='rounded-lg border px-3 py-2.5'>
      <LoadingState inline size='sm' message={t('Loading...')} />
    </div>
  )

  if (canLookUp && query.isPending) return loading
  if (query.isError) {
    return (
      <div role='alert'>
        <ErrorState
          className='min-h-0'
          title={t('Could not load usage log')}
          onRetry={() => void query.refetch()}
        />
      </div>
    )
  }
  if (!query.data && props.row.usage) {
    return (
      <DetailSection label={t('Usage')}>
        <ResellerUsageFacts usage={props.row.usage} />
      </DetailSection>
    )
  }
  if (!query.data) {
    return (
      <p
        role='status'
        className='text-muted-foreground rounded-lg border px-3 py-2.5 text-sm'
      >
        {t('No matching usage log available')}
      </p>
    )
  }
  return (
    <Suspense fallback={loading}>
      <RequestBreakdown log={query.data} requestId={props.row.request_id} />
    </Suspense>
  )
}
