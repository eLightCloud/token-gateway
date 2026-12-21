import { Link, useLocation } from '@tanstack/react-router'
import { BookOpen, ChevronsLeft, ChevronsRight, Server } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { AppHeader } from '@/components/layout/components/app-header'
import { checkIsActive } from '@/components/layout/lib/url-utils'
import {
  Breadcrumb,
  BreadcrumbItem,
  BreadcrumbList,
  BreadcrumbPage,
  BreadcrumbSeparator,
} from '@/components/ui/breadcrumb'
import {
  SidebarHeader,
  SidebarFooter,
  SidebarMenu,
  SidebarMenuButton,
  SidebarMenuItem,
  useSidebar,
} from '@/components/ui/sidebar'
import { SystemUpdateAction } from '@/features/system-update/system-update-action'
import { useSidebarView } from '@/hooks/use-sidebar-view'
import { useStatus } from '@/hooks/use-status'
import { useSystemConfig } from '@/hooks/use-system-config'
import { useUserDisplay } from '@/hooks/use-user-display'
import { ROLE } from '@/lib/roles'
import { useAuthStore } from '@/stores/auth-store'

import { Brand } from './brand'
import { consoleLabel } from './console-labels'

export function ConsoleBrand() {
  const { t } = useTranslation()
  const { systemName, logo } = useSystemConfig()
  return (
    <SidebarHeader>
      <Link to='/' aria-label={t('Back to home')}>
        <Brand name={systemName} logo={logo} console />
      </Link>
    </SidebarHeader>
  )
}

export function ConsoleScope() {
  const { t } = useTranslation()
  const user = useAuthStore((s) => s.auth.user)
  const { roleLabel } = useUserDisplay(user)
  const admin = (user?.role ?? 0) >= ROLE.ADMIN
  return (
    <div className='console-scope'>
      <Server aria-hidden />
      <div>
        <strong>{admin ? t('Platform console') : t('Personal console')}</strong>
        <small>
          {roleLabel} ·{' '}
          {admin ? t('Platform management') : t('Workspace access')}
        </small>
      </div>
    </div>
  )
}

export function ConsoleHeader() {
  const { t } = useTranslation()
  const { systemName } = useSystemConfig()
  const { navGroups } = useSidebarView()
  const href = useLocation({ select: (l) => l.href })
  const current = navGroups
    .flatMap((g) => g.items)
    .find((item) => checkIsActive(href, item))
  const child = current?.items?.find((item) => checkIsActive(href, item))
  const label =
    consoleLabel(href.split(/[?#]/)[0], t) || child?.title || current?.title
  return (
    <AppHeader
      leftContent={
        <Breadcrumb
          aria-label={t('Current location')}
          className='console-crumb'
        >
          <BreadcrumbList>
            <BreadcrumbItem>
              <Link to='/dashboard'>
                {t('{{name}} console', { name: systemName })}
              </Link>
            </BreadcrumbItem>
            {label && (
              <>
                <BreadcrumbSeparator />
                <BreadcrumbItem>
                  <BreadcrumbPage>{label}</BreadcrumbPage>
                </BreadcrumbItem>
              </>
            )}
          </BreadcrumbList>
        </Breadcrumb>
      }
    />
  )
}

export function ConsoleFooter({ overview }: { overview: boolean }) {
  const { t } = useTranslation()
  const { state, isMobile, toggleSidebar, setOpenMobile } = useSidebar()
  const { status, error } = useStatus()
  const collapsed = state === 'collapsed'
  const label = collapsed ? t('Expand navigation') : t('Collapse navigation')
  return (
    <SidebarFooter>
      <div className='console-status'>
        <span data-connected={Boolean(status && !error)}>
          {status && !error ? t('Site connected') : t('Site unavailable')}
        </span>
        <SystemUpdateAction presentation='version' />
      </div>
      <SidebarMenu>
        {overview && (
          <SidebarMenuItem>
            <SidebarMenuButton
              tooltip={t('First request guide')}
              render={
                <Link
                  to='/dashboard/$section'
                  params={{ section: 'overview' }}
                  hash='setup-guide'
                  onClick={() => setOpenMobile(false)}
                />
              }
            >
              <BookOpen aria-hidden />
              <span>{t('First request guide')}</span>
            </SidebarMenuButton>
          </SidebarMenuItem>
        )}
        {!isMobile && (
          <SidebarMenuItem>
            <SidebarMenuButton
              aria-label={label}
              tooltip={label}
              onClick={toggleSidebar}
              className='justify-end'
            >
              {collapsed ? <ChevronsRight /> : <ChevronsLeft />}
              <span>{label}</span>
            </SidebarMenuButton>
          </SidebarMenuItem>
        )}
      </SidebarMenu>
    </SidebarFooter>
  )
}
