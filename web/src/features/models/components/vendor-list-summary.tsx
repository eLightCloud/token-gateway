import { useTranslation } from 'react-i18next'

import {
  ListSummary,
  type SummarySource,
} from '@/components/lighting/list-summary'

import type { Vendor } from '../types'

export function VendorListSummary(props: SummarySource<Vendor>) {
  const { t } = useTranslation()
  return (
    <ListSummary
      rows={props.rows}
      pending={props.pending}
      total={props.total}
      metrics={[
        {
          label: t('With linked models'),
          tone: 'positive',
          matches: (row) => (row.model_count ?? 0) > 0,
        },
        {
          label: t('Without linked models'),
          tone: 'neutral',
          matches: (row) => (row.model_count ?? 0) === 0,
        },
      ]}
    />
  )
}
