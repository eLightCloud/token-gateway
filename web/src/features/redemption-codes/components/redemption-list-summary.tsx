import { useTranslation } from 'react-i18next'

import {
  ListSummary,
  type SummarySource,
} from '@/components/lighting/list-summary'

import { REDEMPTION_STATUS } from '../constants'
import { isRedemptionExpired } from '../lib'
import type { Redemption } from '../types'

export function RedemptionListSummary(props: SummarySource<Redemption>) {
  const { t } = useTranslation()
  return (
    <ListSummary
      rows={props.rows}
      pending={props.pending}
      total={props.total}
      metrics={[
        {
          label: t('Available'),
          tone: 'positive',
          matches: (row) =>
            row.status === REDEMPTION_STATUS.ENABLED &&
            !isRedemptionExpired(row.expired_time, row.status),
        },
        {
          label: t('Used'),
          tone: 'info',
          matches: (row) => row.status === REDEMPTION_STATUS.USED,
        },
        {
          label: t('Expired'),
          tone: 'warning',
          matches: (row) => isRedemptionExpired(row.expired_time, row.status),
        },
        {
          label: t('Disabled'),
          tone: 'neutral',
          matches: (row) => row.status === REDEMPTION_STATUS.DISABLED,
        },
      ]}
    />
  )
}
