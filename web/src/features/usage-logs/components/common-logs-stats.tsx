/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/
import { useTranslation } from 'react-i18next'

import { toIntlLocale } from '@/i18n/languages'
import { formatBillQuota } from '@/lib/billing-amount'
import { formatDateTimeStr, formatNumber } from '@/lib/format'
import { cn } from '@/lib/utils'

import { useUsageLogStats } from '../lib/usage-log-stats'
import { PersonalLogStatsAction } from './personal-log-stats-action'
import { useLogsViewScope, useUsageLogsContext } from './usage-logs-provider'

function StatBadge(props: {
  label: string
  value: string | number
  accent: string
}) {
  return (
    <span className='border-border/60 bg-muted/25 inline-flex h-7 items-center gap-2 rounded-md border px-2.5 text-xs shadow-xs'>
      <span className={cn('h-3.5 w-0.5 rounded-full', props.accent)} />
      <span className='text-muted-foreground'>{props.label}</span>
      <span className='text-foreground/85 font-mono font-semibold tabular-nums'>
        {props.value}
      </span>
    </span>
  )
}

export function CommonLogsStats(props: { personalCursor?: boolean }) {
  const { t, i18n } = useTranslation()
  const { isAdminView } = useLogsViewScope()
  const { sensitiveVisible } = useUsageLogsContext()
  const { query, rates, asOf, ready } = useUsageLogStats(
    isAdminView,
    props.personalCursor
  )
  const totals = query.data
  const stats = totals ?? rates.data
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  return (
    <PersonalLogStatsAction
      busy={query.isFetching || rates.isFetching}
      disabled={!ready}
      error={query.error ?? (!stats ? rates.error : null)}
      onCalculate={() => void query.refetch()}
    >
      {totals && (
        <StatBadge
          label={t('Usage')}
          value={sensitiveVisible ? formatBillQuota(totals.quota) : '••••'}
          accent='bg-sky-500/70'
        />
      )}
      {stats && (
        <>
          <StatBadge
            label={t('RPM')}
            value={formatNumber(stats.rpm, locale)}
            accent='bg-rose-500/65'
          />
          <StatBadge
            label={t('TPM')}
            value={formatNumber(stats.tpm, locale)}
            accent='bg-amber-500/70'
          />
          {asOf && (
            <span className='text-muted-foreground text-xs'>
              {t('Last 60 seconds as of {{time}}', {
                time: formatDateTimeStr(new Date(asOf / 1000)),
              })}
            </span>
          )}
        </>
      )}
    </PersonalLogStatsAction>
  )
}
