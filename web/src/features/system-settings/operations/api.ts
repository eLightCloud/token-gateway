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

export type OrganizationDigestSettings = {
  enabled: boolean
  recipient: string
  send_at: string
}

export type OperationsSettings = {
  daily_enabled: boolean
  emergency_enabled: boolean
  preview_only: boolean
  recipients: string
}
export type OperationsDelivery = {
  key: string
  day: string
  kind: string
  status: string
  recipient: string
  subject: string
  body: string
  reason: string
}
export type OperationsResponse = {
  settings: OperationsSettings
  organization_digest?: OrganizationDigestSettings
  runtime: { mail_ready: boolean; paused: boolean }
}
type Response<T> = { success: boolean; data: T; message?: string }
export const operationsQueryKey = ['operations-notifications']
export async function getOperations() {
  const response = await api.get<Response<OperationsResponse>>(
    '/api/option/operations',
    { params: { scope: 'settings' } }
  )
  return requireServerSuccess(response.data).data
}
export const operationsDeliveriesQueryKey = [
  'operations-notification-deliveries',
]
export async function getOperationsDeliveries(
  page: number,
  pageSize: number,
  signal: AbortSignal
) {
  const response = await api.get<
    Response<{ items: OperationsDelivery[]; total: number }>
  >('/api/option/operations', {
    params: { scope: 'deliveries', p: page, page_size: pageSize },
    signal,
    disableDuplicate: true,
  })
  return requireServerSuccess(response.data).data
}
export async function saveOperations(settings: OperationsSettings) {
  const response = await api.put<Response<OperationsSettings>>(
    '/api/option/operations',
    settings
  )
  return requireServerSuccess(response.data).data
}
export async function saveOrganizationDigest(
  settings: OrganizationDigestSettings
) {
  const response = await api.put<Response<OrganizationDigestSettings>>(
    '/api/option/operations/organization-digest',
    settings
  )
  return requireServerSuccess(response.data).data
}
export async function retryOperationsDelivery(key: string) {
  const response = await api.post<Response<null>>(
    `/api/option/operations/deliveries/${encodeURIComponent(key)}/retry`
  )
  return requireServerSuccess(response.data).data
}
