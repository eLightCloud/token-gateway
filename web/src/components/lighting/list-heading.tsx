import type { ReactNode } from 'react'

export function ListHeading({
  title,
  summary,
}: {
  title: ReactNode
  summary?: ReactNode
}) {
  return (
    <div className='console-table-title'>
      <h2>{title}</h2>
      {summary}
    </div>
  )
}
