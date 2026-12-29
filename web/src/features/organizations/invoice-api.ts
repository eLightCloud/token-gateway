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
import { api } from '@/lib/api'
import { requireServerSuccess } from '@/lib/server-error-message'

import type {
  OrganizationInvoice,
  OrganizationInvoiceDetails,
  OrganizationInvoiceParams,
  OrganizationInvoiceProgress,
} from './invoice-types'
import type { ApiResponse } from './types'

type OrganizationInvoiceScope = {
  mode: 'admin' | 'current'
  organizationId?: number
  authenticatedUserId?: number
}

export function organizationInvoiceBasePath(organizationId?: number): string {
  if (organizationId) {
    return `/api/admin/organizations/${organizationId}/invoice`
  }
  return '/api/organization/current/invoice'
}

function organizationInvoiceQuery(params: OrganizationInvoiceParams): string {
  return new URLSearchParams(params).toString()
}

export const organizationInvoiceKeys = {
  scope: (scope: OrganizationInvoiceScope) =>
    [
      scope.mode,
      'organization',
      scope.organizationId ?? 'unknown',
      scope.authenticatedUserId ?? 'anonymous',
      'invoice',
    ] as const,
  invoice: (
    scope: OrganizationInvoiceScope,
    params: OrganizationInvoiceParams
  ) =>
    [
      ...organizationInvoiceKeys.scope(scope),
      params.start_date,
      params.end_date,
    ] as const,
}

export async function getOrganizationInvoice(
  params: OrganizationInvoiceParams,
  organizationId?: number,
  signal?: AbortSignal
): Promise<ApiResponse<OrganizationInvoice>> {
  const query = organizationInvoiceQuery(params)
  const response = await api.get<ApiResponse<OrganizationInvoice>>(
    `${organizationInvoiceBasePath(organizationId)}?${query}&view=overview`,
    { signal, disableDuplicate: Boolean(signal) }
  )
  return requireServerSuccess(response.data)
}

export const invoiceDetailsChanged =
  'The invoice has changed. Refresh it before loading details.'

export async function getOrganizationInvoiceDetails(
  params: OrganizationInvoiceParams,
  organizationId: number | undefined,
  version: string,
  signal: AbortSignal
): Promise<OrganizationInvoiceDetails> {
  const query = new URLSearchParams(params)
  query.set('view', 'details')
  query.set('version', version)
  const response = await api.get<ApiResponse<OrganizationInvoiceDetails>>(
    `${organizationInvoiceBasePath(organizationId)}?${query}`,
    { signal, disableDuplicate: true }
  )
  const { data } = requireServerSuccess(response.data)
  if (!data) throw new Error('Failed to load')
  if (data.version !== version) throw new Error(invoiceDetailsChanged)
  return data
}

export async function getOrganizationInvoiceStatus(
  params: OrganizationInvoiceParams,
  organizationId: number | undefined,
  signal: AbortSignal
): Promise<OrganizationInvoiceProgress> {
  const response = await api.get<ApiResponse<OrganizationInvoiceProgress>>(
    `${organizationInvoiceBasePath(organizationId)}/status?${organizationInvoiceQuery(params)}`,
    { signal, disableDuplicate: true }
  )
  const { data } = requireServerSuccess(response.data)
  if (!data) throw new Error('Failed to load')
  return data
}

export function buildOrganizationInvoiceExportUrl(
  params: OrganizationInvoiceParams,
  organizationId: number | undefined,
  delivery: NonNullable<OrganizationInvoice['export']>
): string {
  const query = new URLSearchParams(params)
  query.set('version', delivery.version)
  return `${organizationInvoiceBasePath(organizationId)}/export?${query}`
}
