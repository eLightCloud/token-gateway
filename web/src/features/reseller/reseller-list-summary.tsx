import { useTranslation } from 'react-i18next'

import {
  ListSummary,
  type SummarySource,
} from '@/components/lighting/list-summary'

import {
  isResellerAgentActivated,
  resellerCustomerStatus,
} from './agent-status'
import type { ResellerUser } from './api'

export function ResellerListSummary(
  props: SummarySource<ResellerUser> & { admin: boolean }
) {
  const { t } = useTranslation()
  return (
    <ListSummary
      rows={props.rows}
      pending={props.pending}
      total={props.total}
      metrics={
        props.admin
          ? [
              {
                label: t('Activated'),
                tone: 'positive',
                matches: isResellerAgentActivated,
              },
              {
                label: t('Disabled'),
                tone: 'warning',
                matches: (row) => !isResellerAgentActivated(row),
              },
            ]
          : [
              {
                label: t('Enabled'),
                tone: 'positive',
                matches: (row) => resellerCustomerStatus(row) === 'Enabled',
              },
              {
                label: t('Awaiting enablement'),
                tone: 'warning',
                matches: (row) =>
                  resellerCustomerStatus(row) === 'Awaiting enablement',
              },
              {
                label: t('Platform disabled'),
                tone: 'neutral',
                matches: (row) =>
                  resellerCustomerStatus(row) === 'Platform disabled',
              },
              {
                label: t('Agent disabled'),
                tone: 'neutral',
                matches: (row) =>
                  resellerCustomerStatus(row) === 'Agent disabled',
              },
            ]
      }
    />
  )
}
