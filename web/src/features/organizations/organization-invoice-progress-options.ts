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
import { queryOptions } from '@tanstack/react-query'

import {
  getOrganizationInvoice,
  getOrganizationInvoiceStatus,
  type organizationInvoiceKeys,
} from './invoice-api'
import type {
  OrganizationInvoice,
  OrganizationInvoiceParams,
} from './invoice-types'
import type { ApiResponse } from './types'

type InvoiceQueryResult = ApiResponse<OrganizationInvoice> & {
  unchangedPolls?: number
}

// Stop checking after one minute without a new day, stage or percentage.
const maxUnchangedPolls = 30

export function isOrganizationInvoiceGenerating(
  invoice?: OrganizationInvoice
): boolean {
  return (
    invoice?.generation_status === 'generating' ||
    invoice?.build?.status === 'generating'
  )
}

export function invoiceProgressPaused(result?: InvoiceQueryResult): boolean {
  return (result?.unchangedPolls ?? 0) >= maxUnchangedPolls
}

export function organizationInvoiceProgressOptions(
  queryKey: ReturnType<typeof organizationInvoiceKeys.invoice>,
  params: OrganizationInvoiceParams,
  organizationId?: number
) {
  return queryOptions({
    queryKey,
    queryFn: async ({ client, signal }): Promise<InvoiceQueryResult> => {
      const previous = client.getQueryData<InvoiceQueryResult>(queryKey)
      const invoice = previous?.data
      if (invoice && isOrganizationInvoiceGenerating(invoice)) {
        const status = await getOrganizationInvoiceStatus(
          params,
          organizationId,
          signal
        )
        if (status.generating && status.version === invoice.progress_version) {
          const build = { ...status.build, status: 'generating' }
          const unchanged =
            invoice.build?.period?.start_date === build.period?.start_date &&
            invoice.build?.stage === build.stage &&
            invoice.build?.progress === build.progress
          return {
            success: true,
            data: { ...invoice, build },
            unchangedPolls: unchanged ? (previous.unchangedPolls ?? 0) + 1 : 0,
          }
        }
      }
      return getOrganizationInvoice(params, organizationId, signal)
    },
    refetchInterval: 2_000,
    refetchIntervalInBackground: false,
    staleTime: Infinity,
    retry: false,
    refetchOnMount: false,
    refetchOnWindowFocus: false,
    refetchOnReconnect: false,
  })
}
