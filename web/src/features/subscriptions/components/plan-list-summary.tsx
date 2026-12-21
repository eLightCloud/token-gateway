import type { Row } from '@tanstack/react-table'
import { useTranslation } from 'react-i18next'

import {
  ListSummary,
  type SummarySource,
} from '@/components/lighting/list-summary'

import type { PlanRecord } from '../types'

export function PlanListSummary(props: SummarySource<Row<PlanRecord>>) {
  const { t } = useTranslation()
  return (
    <ListSummary
      rows={props.rows}
      pending={props.pending}
      total={props.total}
      metrics={[
        {
          label: t('Enabled'),
          tone: 'positive',
          matches: (row) => row.original.plan.enabled,
        },
        {
          label: t('Disabled'),
          tone: 'neutral',
          matches: (row) => !row.original.plan.enabled,
        },
      ]}
    />
  )
}
