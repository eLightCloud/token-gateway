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
import { USER_ROLE, USER_STATUS } from '@/features/users/constants'
import { api } from '@/lib/api'
import { requireServerSuccess } from '@/lib/server-error-message'

import type { ApiResponse, PaginatedResponse } from './types'

export type OrganizationMemberCandidate = {
  id: number
  username: string
  display_name?: string
}

export async function searchOrganizationMemberCandidates(
  keyword: string,
  platform: boolean,
  signal: AbortSignal
): Promise<OrganizationMemberCandidate[]> {
  if (platform) {
    const response = await api.get<
      ApiResponse<PaginatedResponse<OrganizationMemberCandidate>>
    >('/api/user/search', {
      params: {
        keyword,
        reseller_kind: 'ordinary',
        role: USER_ROLE.USER,
        status: USER_STATUS.ENABLED,
        page_size: 8,
      },
      signal,
      disableDuplicate: true,
    })
    return requireServerSuccess(response.data).data?.items ?? []
  }

  const response = await api.get<ApiResponse<OrganizationMemberCandidate[]>>(
    '/api/organization/current/members/candidates',
    { params: { keyword }, signal, disableDuplicate: true }
  )
  return requireServerSuccess(response.data).data ?? []
}
