import { useTranslation } from 'react-i18next'

import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'

import type { CustomerBillData } from '../customer-bill-api'

export function CustomerBillReconciliationNotice(props: {
  bill: CustomerBillData
  periodEnd: number
  money: (value?: string) => string
}) {
  const { t } = useTranslation()
  if (!props.bill.under_review) return null

  let reason = t('Check the wallet and consumption records for this period.')
  if (props.bill.wallet_balance_gap) {
    reason = t(
      'The wallet balance differs from recorded movements by {{amount}}.',
      {
        amount: props.money(props.bill.wallet_balance_gap.replace(/^-/, '')),
      }
    )
  } else if (props.bill.reconciliation_pending) {
    reason = t('Wallet reconciliation is in progress.')
  } else if (!props.bill.opening && !props.bill.closing) {
    reason = t('Opening and closing balances are pending confirmation.')
  } else if (!props.bill.opening) {
    reason = t('{{balance}} is pending confirmation.', {
      balance: t('Opening balance'),
    })
  } else if (!props.bill.closing) {
    reason = t('{{balance}} is pending confirmation.', {
      balance:
        props.bill.until < props.periodEnd
          ? t('Balance at cutoff')
          : t('Closing balance'),
    })
  } else if (props.bill.expense_coverage_limited) {
    reason = t('Consumption records for this period may be incomplete.')
  }
  return (
    <Alert role='status' className='border-amber-500/30 bg-amber-500/5'>
      <AlertTitle>{t('Official bill cannot be issued yet')}</AlertTitle>
      <AlertDescription>
        {reason}
        {props.bill.wallet_receipt_cutoff_missing && (
          <> {t('The wallet receipt coverage start is not configured.')}</>
        )}
      </AlertDescription>
    </Alert>
  )
}
