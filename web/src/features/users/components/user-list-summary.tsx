import { useTranslation } from 'react-i18next'

import {
  ListSummary,
  type SummarySource,
} from '@/components/lighting/list-summary'

import { USER_STATUS, isUserDeleted } from '../constants'
import type { User } from '../types'

export function UserListSummary(props: SummarySource<User>) {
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
          matches: (row) =>
            !isUserDeleted(row) && row.status === USER_STATUS.ENABLED,
        },
        {
          label: t('Disabled'),
          tone: 'neutral',
          matches: (row) =>
            !isUserDeleted(row) && row.status === USER_STATUS.DISABLED,
        },
        {
          label: t('Deleted'),
          tone: 'warning',
          matches: (row) => isUserDeleted(row),
        },
      ]}
    />
  )
}
