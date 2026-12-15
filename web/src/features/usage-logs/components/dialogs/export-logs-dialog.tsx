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
import { getRouteApi } from '@tanstack/react-router'
import { useContext, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { BillingExportButton } from '@/features/billing-export/report-export-button'
import { billingReportFormat } from '@/features/billing-export/report-format'
import { useStatus } from '@/hooks/use-status'
import dayjs from '@/lib/dayjs'

import { exportLogs } from '../../api'
import {
  downloadCsv,
  getLogCsvHeader,
  getLogCsvRow,
  toCsvLine,
} from '../../lib/export'
import { UsageLogRead } from '../../lib/usage-log-paging'
import { UsageLogSnapshot } from '../../lib/usage-log-snapshot'
import { buildApiParams, getDefaultTimeRange } from '../../lib/utils'
import { CompactDateTimeRangePicker } from '../compact-date-time-range-picker'
import { useLogsViewScope } from '../usage-logs-provider'

const route = getRouteApi('/_authenticated/usage-logs/$section')
const DAY_MS = 24 * 60 * 60 * 1000
const DEFAULT_MAX_RANGE_DAYS = 365

export function ExportLogsDialog() {
  const { snapshot } = useContext(UsageLogRead)
  const asOf = useContext(UsageLogSnapshot)
  const { t } = useTranslation()
  const searchParams = route.useSearch()
  const { canManageScope, isAdminView } = useLogsViewScope()
  const { status } = useStatus()
  const [range, setRange] = useState<{ start?: Date; end?: Date }>({})
  if (!canManageScope && status?.log_export_enabled === false) return null

  const maxDays = status?.log_max_range_days || DEFAULT_MAX_RANGE_DAYS
  const start = range.start?.getTime()
  const end = range.end?.getTime()
  let rangeError = ''
  if (start !== undefined && end !== undefined) {
    if (end < start) rangeError = t('End time must be after start time')
    else if (Math.min(end, Date.now()) - start > maxDays * DAY_MS) {
      rangeError = t('The time range cannot exceed {{days}} days', {
        days: maxDays,
      })
    }
  }
  const changeRange = () => {
    const defaults = getDefaultTimeRange(
      asOf ? new Date(asOf / 1000) : undefined
    )
    setRange({
      start: searchParams.startTime
        ? new Date(searchParams.startTime)
        : defaults.start,
      end: searchParams.endTime ? new Date(searchParams.endTime) : defaults.end,
    })
  }
  const format = (value?: Date) =>
    value ? dayjs(value).format('YYYY-MM-DD HH:mm:ss') : '—'
  return (
    <BillingExportButton
      report={{
        title: t('Export logs'),
        file: t('Usage details'),
        url: 'ndjson',
        timezone: t('Browser time zone'),
        range: `${format(range.start)} – ${format(range.end)}`,
        filters: [
          isAdminView ? t('All users') : t('My records'),
          searchParams.model,
          searchParams.token,
          searchParams.group,
          isAdminView && searchParams.username,
          isAdminView &&
            searchParams.channel &&
            `${t('Channel')} #${searchParams.channel}`,
          searchParams.requestId,
          searchParams.upstreamRequestId,
        ]
          .filter(Boolean)
          .join(' · '),
        run: async (signal) => {
          if (start === undefined || end === undefined) return
          const lines = [
            toCsvLine([
              t('File format version'),
              billingReportFormat,
              t('Billing period'),
              format(range.start),
              format(range.end),
              t('Browser time zone'),
              Intl.DateTimeFormat().resolvedOptions().timeZone,
              t('Data as of'),
              format(new Date(asOf ? asOf / 1000 : Date.now())),
            ]),
            toCsvLine(getLogCsvHeader(isAdminView, t)),
          ]
          await exportLogs(
            {
              ...buildApiParams({
                asOf,
                snapshot,
                page: 1,
                pageSize: 1,
                searchParams,
                isAdmin: isAdminView,
              }),
              p: undefined,
              page_size: undefined,
              start_timestamp: Math.floor(start / 1000),
              end_timestamp: Math.floor(end / 1000),
            },
            isAdminView,
            {
              signal,
              onLog: (log) => {
                if (lines.length >= 100002) {
                  throw new Error(
                    'Export contains too many records. Shorten the date range or narrow the filters.'
                  )
                }
                lines.push(toCsvLine(getLogCsvRow(log, isAdminView, t)))
              },
            }
          )
          if (signal.aborted) return
          downloadCsv(
            `usage-logs-${dayjs(start).format('YYYYMMDD')}-${dayjs(end).format('YYYYMMDD')}.csv`,
            lines
          )
        },
      }}
      selection={{
        onOpen: changeRange,
        invalid:
          start === undefined || end === undefined || Boolean(rangeError),
        editor: (
          <div className='mb-3 space-y-2'>
            <p className='text-muted-foreground text-sm'>
              {t(
                'Choose a time range of up to {{days}} days. The other filters on this page also apply.',
                { days: maxDays }
              )}
            </p>
            <CompactDateTimeRangePicker
              start={range.start}
              end={range.end}
              onChange={setRange}
            />
            {rangeError ? (
              <p className='text-destructive text-sm' role='alert'>
                {rangeError}
              </p>
            ) : null}
          </div>
        ),
      }}
    />
  )
}
