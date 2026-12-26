import { useNavigate } from '@tanstack/react-router'
import { useEffect, useRef } from 'react'

import { useDebounce } from '@/hooks/use-debounce'

import type { useFilters } from './use-filters'

export function useCatalogUrl(
  state: ReturnType<typeof useFilters>['filterState']
) {
  const navigate = useNavigate({ from: '/pricing/' })
  const settled = useDebounce(state, 200)
  const previous = useRef(settled)
  useEffect(() => {
    if (settled === previous.current) return
    previous.current = settled
    void navigate({ search: settled, replace: true, resetScroll: false })
  }, [navigate, settled])
}
