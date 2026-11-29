import type { ReactNode } from 'react'

type StatementOverviewProps = {
  model?: string
  transaction: string
  amountLabel: string
  amount: ReactNode
  usageLabel: string
  usage: ReactNode
  discountLabel: string
  discount: ReactNode
}

export function MobileStatementOverview(props: StatementOverviewProps) {
  return (
    <div className='w-[min(78vw,24rem)] space-y-2 whitespace-normal'>
      <div className='flex items-start justify-between gap-3'>
        <div className='min-w-0'>
          <div className='font-medium wrap-anywhere'>{props.model || '—'}</div>
          <div className='text-muted-foreground text-xs'>
            {props.transaction}
          </div>
        </div>
        <div className='text-right'>
          <div className='text-muted-foreground text-xs'>
            {props.amountLabel}
          </div>
          <div className='font-semibold tabular-nums'>{props.amount}</div>
        </div>
      </div>
      <dl className='grid grid-cols-[minmax(8rem,1fr)_minmax(0,1fr)] gap-2 text-xs'>
        <div>
          <dt className='text-muted-foreground'>{props.usageLabel}</dt>
          <dd>{props.usage}</dd>
        </div>
        <div>
          <dt className='text-muted-foreground'>{props.discountLabel}</dt>
          <dd>{props.discount}</dd>
        </div>
      </dl>
    </div>
  )
}
