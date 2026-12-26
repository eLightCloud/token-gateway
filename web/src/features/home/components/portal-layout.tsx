import type { ReactNode } from 'react'

import { Banner } from '@/components/announcements/product-updates'
import { PublicLayout } from '@/components/layout'
import { Brand } from '@/components/lighting/brand'
import { useStatus } from '@/hooks/use-status'
import { orderedPublications, urgentPublication } from '@/lib/platform-news'
import { activePublications } from '@/lib/publications'

import { HomeNavigation, HomeSections } from './home-navigation'

import './portal-navigation.css'

export function PortalLayout({
  children,
  catalog = false,
}: {
  children: ReactNode
  catalog?: boolean
}) {
  return (
    <PublicLayout
      showMainContainer={false}
      className={catalog ? 'catalog-page pt-0' : 'pt-0'}
      navContent={<HomeNavigation catalog={catalog} />}
      headerProps={{
        variant: 'reference',
        logo: <Brand name='Lighting' />,
        siteName: '',
        className: 'portal-header',
        showMobileMenu: false,
      }}
    >
      {catalog && (
        <div className='lighting-portal'>
          <CatalogBanner />
          <nav className='mobile-sections'>
            <HomeSections catalog mobile />
          </nav>
        </div>
      )}
      {children}
    </PublicLayout>
  )
}

function CatalogBanner() {
  const { status } = useStatus()
  return (
    <Banner
      item={orderedPublications(activePublications(status)).find(
        urgentPublication
      )}
    />
  )
}
