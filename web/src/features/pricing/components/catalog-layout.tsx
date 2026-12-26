import type { ReactNode } from 'react'

import { PortalLayout } from '@/features/home/components/portal-layout'

import './catalog.css'

export function CatalogLayout({
  children,
  detail,
}: {
  children: ReactNode
  detail?: boolean
}) {
  return (
    <PortalLayout catalog>
      {detail ? <main className='catalog-detail'>{children}</main> : children}
    </PortalLayout>
  )
}
