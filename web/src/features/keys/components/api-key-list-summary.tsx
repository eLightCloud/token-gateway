import { useTranslation } from 'react-i18next'

import {
  ListSummary,
  type SummarySource,
} from '@/components/lighting/list-summary'

import { API_KEY_STATUS } from '../constants'
import type { ApiKey } from '../types'

export function ApiKeyListSummary(props: SummarySource<ApiKey>) {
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
          matches: (row) => row.status === API_KEY_STATUS.ENABLED,
        },
        {
          label: t('Disabled'),
          tone: 'neutral',
          matches: (row) => row.status === API_KEY_STATUS.DISABLED,
        },
        {
          label: t('Expired'),
          tone: 'warning',
          matches: (row) => row.status === API_KEY_STATUS.EXPIRED,
        },
        {
          label: t('Exhausted'),
          tone: 'warning',
          matches: (row) => row.status === API_KEY_STATUS.EXHAUSTED,
        },
      ]}
    />
  )
}
