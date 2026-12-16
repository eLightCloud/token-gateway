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
import type { TFunction } from 'i18next'

import type { Asset } from '../api'

export function assetOwner(asset: Asset, t: TFunction) {
  if (asset.token_id === null) return t('Unassigned')
  if (asset.token_deleted) return `${t('Deleted API key')} #${asset.token_id}`
  const name = `${asset.token_name} #${asset.token_id}`
  return asset.token_enabled ? name : `${name} · ${t('Inactive API key')}`
}
