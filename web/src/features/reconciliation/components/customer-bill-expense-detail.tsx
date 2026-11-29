import { useTranslation } from 'react-i18next'

import { CopyButton } from '@/components/copy-button'

import type { CustomerBillRow } from '../customer-bill-api'
import { CustomerBillUsageLogDialog } from './customer-bill-usage-log-dialog'

const usageWalletKinds = new Set(['usage', 'wallet_reserve', 'movement_return'])

type ExpenseDetailProps = {
  customerId: number
  row: CustomerBillRow
  wallet?: CustomerBillRow
  walletOnly?: boolean
  unlinkedWallet?: boolean
  money: (value?: string) => string
}

export function CustomerBillExpenseDetail(props: ExpenseDetailProps) {
  const { t } = useTranslation()
  const refund = props.row.kind === 'refund'
  const showUsageLog =
    refund || !props.walletOnly || usageWalletKinds.has(props.row.kind)
  const adjustment = props.wallet?.adjustment
  const adjustmentModes: Record<string, string> = {
    add: t('Increase balance'),
    subtract: t('Decrease balance'),
    override: t('Set balance'),
  }
  const summary = [
    props.unlinkedWallet && {
      label: t('Wallet movement'),
      value: t('No linked wallet movement'),
    },
    props.wallet && {
      label: t('Balance after'),
      value: props.wallet.balance
        ? props.money(props.wallet.balance)
        : t('Balance pending confirmation'),
    },
    !props.walletOnly &&
      props.row.kind === 'settle' &&
      props.row.discount && {
        label: t('Customer discount'),
        value: props.money(props.row.discount),
      },
    adjustment?.mode &&
      adjustmentModes[adjustment.mode] && {
        label: t('Adjustment mode'),
        value: adjustmentModes[adjustment.mode],
      },
    adjustment?.operator && {
      label: t('Operator'),
      value: adjustment.operator,
    },
    adjustment?.before && {
      label: t('Balance before adjustment'),
      value: props.money(adjustment.before),
    },
  ].filter((amount) => typeof amount === 'object')

  return (
    <>
      {summary.length > 0 && (
        <dl className='flex flex-wrap gap-x-5 gap-y-1 text-sm'>
          {summary.map((item) => (
            <div
              key={item.label}
              className='flex min-w-0 flex-wrap items-baseline gap-x-2'
            >
              <dt className='text-muted-foreground'>{item.label}</dt>
              <dd className='font-medium wrap-anywhere tabular-nums'>
                {item.value}
              </dd>
            </div>
          ))}
        </dl>
      )}

      {(props.row.request_id ||
        props.row.reference ||
        props.row.refund_number ||
        props.wallet?.request_id ||
        props.wallet?.reference ||
        props.wallet?.refund_number) && (
        <dl className='flex flex-wrap gap-x-5 gap-y-0.5 text-sm'>
          {[
            [
              t('Refund number'),
              props.row.refund_number || props.wallet?.refund_number,
            ],
            [
              refund ? t('Original Request ID') : t('Request ID'),
              props.row.request_id || props.wallet?.request_id,
            ],
            [t('Reference number'), props.row.reference],
            [
              t('Wallet reference number'),
              props.wallet?.reference !== props.row.reference
                ? props.wallet?.reference
                : undefined,
            ],
          ].map(([label, value]) =>
            value ? (
              <div
                key={label}
                className='flex min-w-0 flex-wrap items-center gap-x-2'
              >
                <dt className='text-muted-foreground text-xs'>{label}</dt>
                <dd className='flex min-w-0 items-center gap-2'>
                  <span
                    className='min-w-0 font-mono text-xs wrap-anywhere'
                    dir='ltr'
                  >
                    {value}
                  </span>
                  <CopyButton
                    value={value}
                    className='size-6'
                    aria-label={t('Copy {{label}}', { label })}
                  />
                </dd>
              </div>
            ) : null
          )}
        </dl>
      )}
      {showUsageLog && (
        <CustomerBillUsageLogDialog
          customerId={props.customerId}
          row={props.row}
        />
      )}
    </>
  )
}
