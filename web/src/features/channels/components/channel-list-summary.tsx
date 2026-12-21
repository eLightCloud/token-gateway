import { useTranslation } from 'react-i18next'

import {
  ListSummary,
  type SummarySource,
} from '@/components/lighting/list-summary'

import { CHANNEL_STATUS } from '../constants'
import type { Channel } from '../types'

export function ChannelListSummary(props: SummarySource<Channel>) {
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
          matches: (row) => row.status === CHANNEL_STATUS.ENABLED,
        },
        {
          label: t('Auto Disabled'),
          tone: 'warning',
          matches: (row) => row.status === CHANNEL_STATUS.AUTO_DISABLED,
        },
        {
          label: t('Disabled'),
          tone: 'neutral',
          matches: (row) => row.status === CHANNEL_STATUS.MANUAL_DISABLED,
        },
      ]}
    />
  )
}
