import { useTranslation } from 'react-i18next'

import {
  ListSummary,
  type SummarySource,
} from '@/components/lighting/list-summary'

import {
  type Organization,
  ORGANIZATION_STATUS_DISABLED,
  ORGANIZATION_STATUS_ENABLED,
} from './types'

export function OrganizationListSummary(props: SummarySource<Organization>) {
  const { t } = useTranslation()
  return (
    <ListSummary
      rows={props.rows}
      pending={props.pending}
      total={props.total}
      metrics={[
        {
          label: t('Active'),
          tone: 'positive',
          matches: (row) => row.status === ORGANIZATION_STATUS_ENABLED,
        },
        {
          label: t('Suspended'),
          tone: 'warning',
          matches: (row) => row.status === ORGANIZATION_STATUS_DISABLED,
        },
      ]}
    />
  )
}
