import { useTranslation } from 'react-i18next'

import {
  ListSummary,
  type SummarySource,
} from '@/components/lighting/list-summary'

import type { TaskPluginListItem } from '../types'

export function PluginListSummary(props: SummarySource<TaskPluginListItem>) {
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
          matches: (row) => row.enabled,
        },
        {
          label: t('Disabled'),
          tone: 'neutral',
          matches: (row) => !row.enabled,
        },
      ]}
    />
  )
}
