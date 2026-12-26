import { t } from 'i18next'

import { queryResellerAdminUsers } from '@/features/reseller/api'
import { createServerError } from '@/lib/server-error-message'

import { getUsers, searchUsers } from '../api'
import type { GetUsersResponse, SearchUsersParams } from '../types'

export type UserListFilters = Omit<SearchUsersParams, 'p' | 'page_size'> & {
  reseller_kind: string
  agent_id: string
  organization_id?: string
}

// Both the table and its export must use the same server-side filters and order.
export async function fetchUserPage(
  filters: UserListFilters,
  page: number,
  pageSize: number,
  signal?: AbortSignal
): Promise<NonNullable<GetUsersResponse['data']>> {
  const params = { ...filters, p: page, page_size: pageSize }
  let result: GetUsersResponse
  if (filters.reseller_kind || filters.agent_id || filters.organization_id) {
    result = await queryResellerAdminUsers(params, signal)
  } else if (
    filters.keyword?.trim() ||
    filters.group ||
    filters.role ||
    filters.status
  ) {
    result = await searchUsers(params, signal)
  } else {
    result = await getUsers(params, signal)
  }

  if (!result.success || !result.data) {
    throw createServerError(
      result,
      filters.keyword?.trim()
        ? t('Failed to search users')
        : t('Failed to load users')
    )
  }
  return result.data
}
