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
import type { ConfigItem } from '../api'

export function modelAuthorizationTableLayout(label: string) {
  return {
    className:
      'h-[min(26rem,55dvh)] overflow-auto overscroll-contain focus-visible:outline-ring focus-visible:-outline-offset-2',
    containerProps: { role: 'region', 'aria-label': label, tabIndex: 0 },
    tableProps: { withContainer: false },
    tableClassName:
      '[&_thead]:sticky [&_thead]:top-0 [&_thead]:z-1 [&_thead]:bg-(--table-header)',
  }
}

export function authorizationChannelLabel(channelID: number, name?: string) {
  return name ? `${name} #${channelID}` : `#${channelID}`
}

// Workspace rows include display metadata. Only editable fields belong in a draft or write.
export function modelAuthorizationSetting(item: ConfigItem): ConfigItem {
  const { model, channel_id, authorized, ratio, ratio_configured } = item
  return { model, channel_id, authorized, ratio, ratio_configured }
}
