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
import { formatChannelTestCharge } from '@/lib/billing-amount'
import { getCurrencyLabel } from '@/lib/currency'
import { formatTimestampToDate } from '@/lib/format'

import { LOG_TYPE_ENUM } from '../constants'
import type { UsageLog } from '../data/schema'
import {
  formatModelName,
  logTokenName,
  parseLogOther,
  renderLogContent,
} from './format'
import { formatUsageRowQuota, usageStageLabel } from './seedance-usage'
import {
  getLogTypeConfig,
  isDisplayableLogType,
  isTimingLogType,
  loggedChargeQuota,
} from './utils'

type Translate = (key: string, options?: Record<string, unknown>) => string

/**
 * Column titles of the exported log file. User and channel columns are only
 * in the administrator view, matching the log table.
 */
export function getLogCsvHeader(isAdmin: boolean, t: Translate): string[] {
  return [
    t('Time'),
    t('Type'),
    ...(isAdmin ? [t('User')] : []),
    t('Token'),
    t('Group'),
    t('Model'),
    ...(isAdmin ? [t('Channel')] : []),
    t('Stream'),
    t('Input Tokens'),
    t('Output Tokens'),
    t('Cache Read'),
    t('Cache Write'),
    t('Recorded consumption amount'),
    t('Amount unit'),
    t('Duration'),
    t('IP'),
    t('Request ID'),
    t('Historical CNY amount'),
    t('Historical conversion note'),
    t('Details'),
  ]
}

/** One log as the cells under getLogCsvHeader, shown as in the log table. */
export function getLogCsvRow(
  log: UsageLog,
  isAdmin: boolean,
  t: Translate
): string[] {
  const other = parseLogOther(log.other ?? '')
  const unit = getCurrencyLabel()
  const usage = isDisplayableLogType(log.type)
  const stage = usageStageLabel(other)
  const details = stage
    ? t(stage)
    : (renderLogContent(other, t) ?? log.content ?? '')
  const channelTest = getLogTypeConfig(log.type, other).channelTest
  let amount = ''
  let amountUnit = unit === 'Tokens' ? t('Billing quota') : unit
  if (channelTest) {
    const charge = formatChannelTestCharge(log.quota, 'en-US', false)
    amount = charge ?? String(log.quota)
    if (charge == null) amountUnit = t('Billing quota')
  } else if (usage) {
    amount = formatUsageRowQuota(loggedChargeQuota(log), other, 'en-US', false)
  }
  const showTokens = usage && other?.seedance_usage_stage !== 'enhancement'
  const withHistoricalAmount =
    log.type === LOG_TYPE_ENUM.CONSUME || log.type === LOG_TYPE_ENUM.REFUND
  const historicalAmount = other?.money_snapshot?.amount ?? ''
  const hasHistoricalAmount = /^-?\d+(?:\.\d+)?$/.test(historicalAmount)
  const cacheWrite =
    (other?.cache_creation_tokens_5m ?? 0) +
      (other?.cache_creation_tokens_1h ?? 0) ||
    other?.cache_creation_tokens ||
    0
  let channel = ''
  if (log.channel) {
    channel = log.channel_name
      ? `#${log.channel} ${log.channel_name}`
      : `#${log.channel}`
  }
  return [
    formatTimestampToDate(log.created_at),
    t(getLogTypeConfig(log.type).label),
    ...(isAdmin ? [log.username ?? ''] : []),
    logTokenName(log, t),
    log.group ?? '',
    formatModelName(log).name ?? '',
    ...(isAdmin ? [channel] : []),
    usage ? t(log.is_stream ? 'Yes' : 'No') : '',
    showTokens ? String(log.prompt_tokens ?? 0) : '',
    showTokens ? String(log.completion_tokens ?? 0) : '',
    showTokens ? String(other?.cache_tokens ?? 0) : '',
    showTokens ? String(cacheWrite) : '',
    amount.replaceAll(',', ''),
    usage ? amountUnit : '',
    isTimingLogType(log.type) ? `${log.use_time ?? 0}s` : '',
    log.ip ?? '',
    log.request_id ?? '',
    withHistoricalAmount && hasHistoricalAmount ? historicalAmount : '',
    withHistoricalAmount && !hasHistoricalAmount
      ? t('Historical exchange rate unavailable')
      : '',
    channelTest
      ? [t('Channel test'), details].filter(Boolean).join(' · ')
      : details,
  ]
}

/**
 * A CSV line with every cell quoted. Text a spreadsheet would run as a
 * formula gets a leading apostrophe, since logs carry user-entered names.
 */
export function toCsvLine(cells: string[]): string {
  const quoted = cells.map((cell) => {
    const text =
      /^\s*[=+\-@＝＋－＠\t\r\n]/.test(cell) && !/^-?\d+(\.\d+)?$/.test(cell)
        ? `'${cell}`
        : cell
    return `"${text.replaceAll('"', '""')}"`
  })
  return `${quoted.join(',')}\r\n`
}

/** Save CSV lines as a UTF-8 file that spreadsheet apps open correctly. */
export function downloadCsv(filename: string, lines: string[]): void {
  const blob = new Blob(['\uFEFF', ...lines], {
    type: 'text/csv;charset=utf-8',
  })
  const url = URL.createObjectURL(blob)
  const anchor = document.createElement('a')
  anchor.href = url
  anchor.download = filename
  anchor.click()
  URL.revokeObjectURL(url)
}
