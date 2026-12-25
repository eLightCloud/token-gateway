import { useTranslation } from 'react-i18next'

import { BillingExportButton } from '@/features/billing-export/report-export-button'
import { toIntlLocale } from '@/i18n/languages'
import { formatNumber } from '@/lib/format'

import type { UserListFilters } from '../lib/user-list'

type UsersExportProps = {
  filters: UserListFilters
  total: number
  disabled: boolean
  refresh: () => void
}

export function UsersExportButton(props: UsersExportProps) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  return (
    <BillingExportButton
      disabled={props.disabled || props.total === 0}
      report={{
        title: t('Export users'),
        description: t(
          'Includes all users matching the current filters, their available balances and their organizations.'
        ),
        file: `${t('Users')} (${formatNumber(props.total, locale)})`,
        url: `users?${new URLSearchParams(props.filters)}`,
        refresh: props.refresh,
        run: async (signal) => {
          const { exportUsers } = await import('../lib/export-users')
          await exportUsers(props.filters, props.total, signal, t)
        },
      }}
    />
  )
}
