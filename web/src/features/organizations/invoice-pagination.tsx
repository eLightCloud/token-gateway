import { useState } from 'react'

import { OrganizationPager } from './organization-pager'

const pageSize = 20

// Only page the displayed rows. Totals and exports use the full publication.
export function useInvoicePagination<T>(
  rows: readonly T[] | null | undefined,
  label: string
) {
  const [page, setPage] = useState(1)
  const total = rows?.length ?? 0
  const current = (page - 1) * pageSize < total ? page : 1
  const start = (current - 1) * pageSize
  return {
    pageRows: rows?.slice(start, start + pageSize) ?? [],
    pager:
      total > pageSize ? (
        <div className='px-3'>
          <OrganizationPager
            label={label}
            page={current}
            pageSize={pageSize}
            total={total}
            onPageChange={setPage}
          />
        </div>
      ) : null,
  }
}
