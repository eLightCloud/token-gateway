import { useTranslation } from 'react-i18next'

import { toIntlLocale } from '@/i18n/languages'
import { formatNumber } from '@/lib/format'

export type SummarySource<T> = {
  rows: readonly T[]
  total?: number
  pending?: boolean
}

type ListSummaryProps<T> = SummarySource<T> & {
  metrics: {
    label: string
    tone: 'positive' | 'neutral' | 'warning' | 'info'
    matches: (item: T) => boolean
  }[]
}

// Totals require a full list or a server count. Only the loaded page can be broken down
// locally. Never label page counts as totals or infer a total from a cursor.
export function ListSummary<T>(props: ListSummaryProps<T>) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  if (props.pending || !props.rows.length) return null
  return (
    <div className='lighting-summary'>
      {props.total !== undefined && (
        <div className='lighting-summary-total'>
          {t('Matching results')}{' '}
          <strong>{formatNumber(props.total, locale)}</strong>
        </div>
      )}
      <div
        role='group'
        aria-label={t('On this page')}
        className='lighting-summary-page'
      >
        <span>
          {t('On this page')}{' '}
          <strong>{formatNumber(props.rows.length, locale)}</strong>
        </span>
        {props.metrics.map((metric) => (
          <span key={metric.label} data-tone={metric.tone}>
            {metric.label}{' '}
            <strong>
              {formatNumber(props.rows.filter(metric.matches).length, locale)}
            </strong>
          </span>
        ))}
      </div>
    </div>
  )
}
