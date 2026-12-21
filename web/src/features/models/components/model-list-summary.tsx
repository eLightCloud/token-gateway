import { useTranslation } from 'react-i18next'

import {
  ListSummary,
  type SummarySource,
} from '@/components/lighting/list-summary'

import type { Model } from '../types'

export function ModelListSummary(props: SummarySource<Model>) {
  const { t } = useTranslation()
  return (
    <ListSummary
      rows={props.rows}
      pending={props.pending}
      total={props.total}
      metrics={[
        {
          label: t('Visible in catalog'),
          tone: 'positive',
          matches: (row) => row.square_state === 'visible',
        },
        {
          label: t('Unavailable in catalog'),
          tone: 'warning',
          matches: (row) => row.square_state === 'unavailable',
        },
        {
          label: t('Without metadata'),
          tone: 'info',
          matches: (row) => row.has_metadata === false,
        },
      ]}
    />
  )
}
