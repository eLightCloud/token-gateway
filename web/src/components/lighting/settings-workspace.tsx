import { useLocation } from '@tanstack/react-router'
import type { ReactNode } from 'react'
import { useTranslation } from 'react-i18next'

import { resolveSidebarView } from '@/components/layout/lib/sidebar-view-registry'
import { SidebarProvider } from '@/components/ui/sidebar'
import { useModelPricingIssueBadge } from '@/features/system-settings/models/pricing-issues'
import { useAuthStore } from '@/stores/auth-store'

import { SidebarDirectory } from './sidebar-directory'

export function SettingsWorkspace(props: {
  heading: ReactNode
  actions: ReactNode
  children: ReactNode
}) {
  const { t } = useTranslation()
  const path = useLocation({ select: (l) => l.pathname })
  const agent = useAuthStore((s) => s.auth.user?.reseller_kind === 'agent')
  const modelPricing = useModelPricingIssueBadge()
  const view = agent ? null : resolveSidebarView(path)
  return (
    <div className='settings-workspace'>
      {view && (
        <nav aria-label={t('System Settings')} className='settings-directory'>
          <SidebarProvider embedded>
            <SidebarDirectory
              key={path}
              groups={view.getNavGroups(t, { modelPricing })}
            />
          </SidebarProvider>
        </nav>
      )}
      <div className='settings-panel'>
        <header>
          <h2>{props.heading}</h2>
          {props.actions}
        </header>
        <div className='settings-body'>{props.children}</div>
      </div>
    </div>
  )
}
