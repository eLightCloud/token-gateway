import { useTranslation } from 'react-i18next'

import {
  ListSummary,
  type SummarySource,
} from '@/components/lighting/list-summary'

import { normalizeDeploymentStatus } from '../lib/deployments-utils'
import type { Deployment } from '../types'

export function DeploymentListSummary(props: SummarySource<Deployment>) {
  const { t } = useTranslation()
  return (
    <ListSummary
      rows={props.rows}
      pending={props.pending}
      total={props.total}
      metrics={[
        {
          label: t('Running'),
          tone: 'positive',
          matches: (row) => normalizeDeploymentStatus(row.status) === 'running',
        },
        {
          label: t('Completed'),
          tone: 'info',
          matches: (row) =>
            normalizeDeploymentStatus(row.status) === 'completed',
        },
        {
          label: t('Failed'),
          tone: 'warning',
          matches: (row) => {
            const status = normalizeDeploymentStatus(row.status)
            return status === 'failed' || status === 'error'
          },
        },
      ]}
    />
  )
}
