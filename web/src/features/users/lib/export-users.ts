import type { TFunction } from 'i18next'
import { shallow } from 'zustand/shallow'

import { reportChangedMessage } from '@/features/billing-export/download'
import { downloadCsv, toCsvLine } from '@/features/usage-logs/lib/export'
import { formatQuotaWithCurrency, getCurrencyDisplay } from '@/lib/currency'
import dayjs from '@/lib/dayjs'
import { formatTimestampToDate } from '@/lib/format'

import {
  USER_ROLES,
  USER_STATUS,
  USER_STATUSES,
  isUserDeleted,
} from '../constants'
import type { User } from '../types'
import { fetchUserPage, type UserListFilters } from './user-list'

const PAGE_SIZE = 100

// Use the balance cell's precision, with the unit in the header and plain
// decimal values so spreadsheets can sum the column.
function exportAmount(quota: number): string {
  return formatQuotaWithCurrency(quota, {
    showSymbol: false,
    abbreviate: false,
    locale: 'en-US',
  }).replaceAll(',', '')
}

function userCsvRow(user: User, t: TFunction): string {
  const status = isUserDeleted(user) ? USER_STATUS.DELETED : user.status
  const statusConfig = USER_STATUSES[status as keyof typeof USER_STATUSES]
  const role = USER_ROLES[user.role as keyof typeof USER_ROLES]
  let account = t('Ordinary user')
  if (user.reseller_kind === 'agent') account = t('Reseller')
  if (user.reseller_kind === 'agent_customer') account = t('Reseller customer')

  return toCsvLine([
    String(user.id),
    user.username,
    user.display_name,
    user.remark ?? '',
    account,
    user.agent_user_id ? String(user.agent_user_id) : '',
    statusConfig ? t(statusConfig.labelKey) : String(status),
    String(user.request_count),
    exportAmount(user.quota),
    exportAmount(user.used_quota),
    user.organization_name ?? '',
    user.group,
    role ? t(role.labelKey) : String(user.role),
    String(user.aff_count ?? 0),
    exportAmount(user.aff_history_quota ?? 0),
    user.inviter_id ? String(user.inviter_id) : '',
    user.created_at && user.created_at > 0
      ? formatTimestampToDate(user.created_at)
      : '',
    user.last_login_at && user.last_login_at > 0
      ? formatTimestampToDate(user.last_login_at)
      : '',
  ])
}

export async function exportUsers(
  filters: UserListFilters,
  total: number,
  signal: AbortSignal,
  t: TFunction
): Promise<void> {
  const { meta, config } = getCurrencyDisplay()
  const unit = meta.kind === 'tokens' ? t('Tokens') : meta.symbol
  const lines = [
    toCsvLine([
      t('ID'),
      t('Username'),
      t('Display Name'),
      t('Remark'),
      t('Account type'),
      t('Parent reseller ID'),
      t('Status'),
      t('Requests'),
      `${t('Available Balance')} (${unit})`,
      `${t('Used amount')} (${unit})`,
      t('Current organization'),
      t('User Group'),
      t('Role'),
      t('Invited user count'),
      `${t('Earnings')} (${unit})`,
      t('Inviter ID'),
      t('Created'),
      t('Last Login'),
    ]),
  ]

  // Offset pagination can overlap after a concurrent edit. Reject detectable
  // changes before saving, including any switch of currency or exchange rate.
  const seen = new Set<number>()
  for (let page = 1; seen.size < total; page++) {
    if (signal.aborted) return
    const data = await fetchUserPage(filters, page, PAGE_SIZE, signal)
    if (signal.aborted) return
    if (
      data.total !== total ||
      data.page !== page ||
      data.items.length !== Math.min(PAGE_SIZE, total - seen.size) ||
      !shallow(config, getCurrencyDisplay().config)
    ) {
      throw new Error(reportChangedMessage)
    }
    for (const user of data.items) {
      if (seen.has(user.id)) throw new Error(reportChangedMessage)
      seen.add(user.id)
      lines.push(userCsvRow(user, t))
    }
  }
  downloadCsv(`users-${dayjs().format('YYYYMMDD-HHmmss')}.csv`, lines)
}
