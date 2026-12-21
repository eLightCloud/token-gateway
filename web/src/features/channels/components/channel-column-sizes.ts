import type { ColumnDef } from '@tanstack/react-table'

import type { Channel } from '../types'

// Use the same starting widths for layout, keyboard resizing and dragging.
// Leave optional columns and saved user preferences to TanStack.
const widths: Record<string, number> = {
  id: 58,
  name: 145,
  type: 112,
  status: 87,
  group: 72,
  priority: 100,
  weight: 90,
  balance: 123,
  response_time: 90,
  test_time: 86,
}

export function compactChannelColumns(columns: ColumnDef<Channel>[]) {
  return columns.map((column) => {
    if (!('accessorKey' in column)) return column
    const size = widths[column.accessorKey]
    if (!size) return column
    return column.accessorKey === 'name'
      ? { ...column, size, minSize: 120 }
      : { ...column, size }
  })
}
