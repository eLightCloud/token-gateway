import { Activity, Users, Wallet } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { StatCard } from '@/features/dashboard/components/ui/stat-card'
import { toIntlLocale } from '@/i18n/languages'
import { formatNumber } from '@/lib/format'

import type { OrganizationUsagePayload } from './usage-snapshot-api'
import { useOrganizationUsageUSD } from './use-organization-usage-usd'

export function OrganizationUsageOverview({
  summary,
  role,
}: {
  summary: OrganizationUsagePayload
  role: string
}) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const usd = useOrganizationUsageUSD(locale)
  const items = [
    {
      title: t('Organization requests'),
      value: formatNumber(summary.request_count, locale),
      description: t('Input {{input}} · Output {{output}} tokens', {
        input: formatNumber(summary.prompt_tokens, locale),
        output: formatNumber(summary.completion_tokens, locale),
      }),
      icon: Activity,
    },
    {
      title: t('Consumption total'),
      value: usd.quota(summary.total_quota),
      description: t('Usage for this period excludes prepaid balances.'),
      icon: Wallet,
    },
    {
      title: t('My organization role'),
      value: role,
      description: `${t('Active members')} · ${formatNumber(summary.active_member_count, locale)}`,
      icon: Users,
    },
  ]
  return (
    <div className='ops-metrics organization-metrics'>
      {items.map((item) => (
        <article key={item.title}>
          <StatCard {...item} />
        </article>
      ))}
    </div>
  )
}

export function AttributionNotes() {
  const { t } = useTranslation()
  const entries = [
    [
      t('Member attribution'),
      t('Only requests attributed to the organization appear in this report.'),
    ],
    [
      t('Historical pricing'),
      t(
        'Current model prices are shown for reference. Use recorded usage to reconcile past requests.'
      ),
    ],
    [
      t('Report coverage'),
      t(
        'Check the coverage time below the tables before comparing a report with a statement.'
      ),
    ],
  ]
  return (
    <ol className='attribution-notes'>
      {entries.map(([title, text]) => (
        <li key={title}>
          <strong>{title}</strong>
          <p>{text}</p>
        </li>
      ))}
    </ol>
  )
}
