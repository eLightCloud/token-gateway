import { CursorPagination } from '@/components/lighting/cursor-pagination'

export function PersonalLogPager(props: {
  canGoBack: boolean
  canGoNext: boolean
  busy: boolean
  pageSize: number
  onPageSizeChange: (size: number) => void
  onRefresh: () => void
  onPrevious: () => void
  onNext: () => void
}) {
  return <CursorPagination {...props} />
}
