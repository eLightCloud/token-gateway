import { useTranslation } from 'react-i18next'

import {
  ListSummary,
  type SummarySource,
} from '@/components/lighting/list-summary'

import type { AuditLog } from '../api'

export function AuditListSummary(props: SummarySource<AuditLog>) {
  const { t } = useTranslation()
  return (
    <ListSummary
      rows={props.rows}
      pending={props.pending}
      total={props.total}
      metrics={[
        {
          label: t('Success'),
          tone: 'positive',
          matches: (row) => row.success,
        },
        {
          label: t('Failed'),
          tone: 'warning',
          matches: (row) => !row.success,
        },
      ]}
    />
  )
}
