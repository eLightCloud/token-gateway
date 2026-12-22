import { useTranslation } from 'react-i18next'

import {
  ListSummary,
  type SummarySource,
} from '@/components/lighting/list-summary'

import { LOG_TYPE_ENUM } from '../constants'
import type { LogCategory } from '../types'

export type UsageLogSummaryRow = {
  type?: unknown
  status?: unknown
}

type UsageLogListSummaryProps = SummarySource<UsageLogSummaryRow> & {
  logCategory: LogCategory
}

export function UsageLogListSummary(props: UsageLogListSummaryProps) {
  const { t } = useTranslation()
  let metrics
  if (props.logCategory === 'common') {
    metrics = [
      {
        label: t('Consume'),
        tone: 'positive' as const,
        matches: (row: UsageLogSummaryRow) =>
          row.type === LOG_TYPE_ENUM.CONSUME,
      },
      {
        label: t('Error'),
        tone: 'warning' as const,
        matches: (row: UsageLogSummaryRow) => row.type === LOG_TYPE_ENUM.ERROR,
      },
      {
        label: t('Refund'),
        tone: 'info' as const,
        matches: (row: UsageLogSummaryRow) => row.type === LOG_TYPE_ENUM.REFUND,
      },
    ]
  } else {
    metrics = [
      {
        label: t('Success'),
        tone: 'positive' as const,
        matches: (row: UsageLogSummaryRow) => row.status === 'SUCCESS',
      },
      {
        label: t('Failed'),
        tone: 'warning' as const,
        matches: (row: UsageLogSummaryRow) => row.status === 'FAILURE',
      },
      {
        label: t('In Progress'),
        tone: 'info' as const,
        matches: (row: UsageLogSummaryRow) => row.status === 'IN_PROGRESS',
      },
    ]
  }
  return (
    <ListSummary
      rows={props.rows}
      pending={props.pending}
      total={props.total}
      metrics={metrics}
    />
  )
}
