import { useLocation } from '@tanstack/react-router'
import type { ReactNode } from 'react'
import { useTranslation } from 'react-i18next'

import { BusinessPageContext, describePage } from './business-page-context'

export function BusinessPageScope(props: { children: ReactNode }) {
  const { t } = useTranslation()
  const path = useLocation({
    select: (location) =>
      location.pathname === '/users' && 'pricingUserId' in location.search
        ? ''
        : location.pathname.replace(/\/+$/, ''),
  })
  const page = describePage(path, t)
  const guideRequested = useLocation({
    select: (l) => (l.hash === 'setup-guide' ? l.state.__TSR_key : undefined),
  })
  return (
    <BusinessPageContext value={page && { ...page, guideRequested }}>
      {props.children}
    </BusinessPageContext>
  )
}
