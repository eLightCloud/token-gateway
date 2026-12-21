import type { ReactNode } from 'react'

export function PageTitle(props: { children: ReactNode }) {
  return <h1 className='lighting-page-title'>{props.children}</h1>
}
