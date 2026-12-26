import { useQuery } from '@tanstack/react-query'
import type { ColumnFiltersState } from '@tanstack/react-table'
import { useTranslation } from 'react-i18next'

import { getAdminOrganizations } from '@/features/organizations/api'
import { createServerError } from '@/lib/server-error-message'

async function getUserOrganizationOptions() {
  const organizations = new Map<number, string>()
  const pageSize = 100
  for (let p = 1; ; p++) {
    const result = await getAdminOrganizations({ p, page_size: pageSize })
    if (!result.success || !result.data) throw createServerError(result)
    const { items, total } = result.data
    for (const { id, name } of items) {
      organizations.set(id, name)
    }
    if (!items.length || p * pageSize >= total) break
  }

  const names = new Map<string, number>()
  for (const name of organizations.values()) {
    names.set(name, (names.get(name) ?? 0) + 1)
  }
  return Array.from(organizations, ([id, name]) => ({
    value: String(id),
    label: names.get(name) === 1 ? name : `${name} #${id}`,
  }))
}

export function useUserOrganizationFilter(columnFilters: ColumnFiltersState) {
  const { t } = useTranslation()
  const selected = columnFilters.find(
    (f) => f.id === 'organization_name'
  )?.value
  const id = Array.isArray(selected) ? (selected[0] as string) : undefined
  const { data } = useQuery({
    queryKey: ['admin', 'organizations', 'user-filter'],
    queryFn: getUserOrganizationOptions,
    staleTime: 60_000,
  })
  const options = [{ label: t('No organization'), value: '0' }, ...(data ?? [])]
  if (id && !options.some((option) => option.value === id)) {
    options.push({ value: id, label: t('Organization #{{id}}', { id }) })
  }
  return {
    id,
    filter: {
      columnId: 'organization_name',
      title: t('Current organization'),
      options,
      singleSelect: true,
      translateOptionLabels: false,
    },
  }
}
