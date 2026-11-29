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
import type { QueryState, UseQueryOptions } from '@tanstack/react-query'

import type { OrganizationInvoice } from './invoice-types'
import type { ApiResponse } from './types'

export function isOrganizationInvoiceGenerating(
  invoice?: OrganizationInvoice
): boolean {
  return (
    invoice?.generation_status === 'generating' ||
    invoice?.build?.status === 'generating'
  )
}

function isInvoiceGenerating(
  state: QueryState<ApiResponse<OrganizationInvoice>>
): boolean {
  return (
    state.status === 'success' &&
    state.data?.success === true &&
    isOrganizationInvoiceGenerating(state.data.data)
  )
}

export function organizationInvoiceProgressOptions(
  active: boolean
): Pick<
  UseQueryOptions<ApiResponse<OrganizationInvoice>>,
  'enabled' | 'refetchInterval' | 'refetchIntervalInBackground'
> {
  return {
    enabled: (query) =>
      active &&
      (query.state.status === 'pending' || isInvoiceGenerating(query.state)),
    refetchInterval: (query) =>
      isInvoiceGenerating(query.state) ? 2_000 : false,
    refetchIntervalInBackground: false,
  }
}
