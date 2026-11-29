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
import {
  BEIJING_OFFSET_SECONDS,
  getBeijingMonthDateRange,
} from '@/lib/beijing-time'

// Default invoice snapshot range: Beijing month start through yesterday, so
// every covered day is a complete natural day. On the first day of a month no
// complete day exists yet; the function then returns the previous full month
// and flags the fallback so the UI can explain why the current month has no
// data yet.
export function getBeijingInvoiceDefaultRange(timestamp = Date.now()): {
  startDate: string
  endDate: string
  effectiveMonth: string
  currentMonthPending: boolean
} {
  const beijingNow = new Date(timestamp + BEIJING_OFFSET_SECONDS * 1000)
  const year = beijingNow.getUTCFullYear()
  const month = beijingNow.getUTCMonth()
  const monthStart = new Date(Date.UTC(year, month, 1))
    .toISOString()
    .slice(0, 10)
  const yesterday = new Date(Date.UTC(year, month, beijingNow.getUTCDate() - 1))
    .toISOString()
    .slice(0, 10)
  if (yesterday >= monthStart) {
    return {
      startDate: monthStart,
      endDate: yesterday,
      effectiveMonth: monthStart.slice(0, 7),
      currentMonthPending: false,
    }
  }
  const previousMonth = getBeijingMonthDateRange(timestamp, -1)
  return { ...previousMonth, currentMonthPending: true }
}
