import { Link } from '@tanstack/react-router'
import { KeyRound, LayoutDashboard, ScrollText } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import {
  DropdownMenuItem,
  DropdownMenuSeparator,
} from '@/components/ui/dropdown-menu'
import { useIsSidebarModuleVisible } from '@/hooks/use-sidebar-config'
import { useAuthStore } from '@/stores/auth-store'

export function PortalAccountLinks() {
  const { t } = useTranslation()
  const agent = useAuthStore(
    (state) => state.auth.user?.reseller_kind === 'agent'
  )
  const keys = useIsSidebarModuleVisible('/keys')
  const logs = useIsSidebarModuleVisible('/usage-logs')
  return (
    <>
      <DropdownMenuItem
        render={<Link to={agent ? '/reseller/customers' : '/dashboard'} />}
      >
        <LayoutDashboard />
        {t('Open console')}
      </DropdownMenuItem>
      {!agent && keys && (
        <DropdownMenuItem render={<Link to='/keys' />}>
          <KeyRound />
          {t('API Keys')}
        </DropdownMenuItem>
      )}
      {!agent && logs && (
        <DropdownMenuItem render={<Link to='/usage-logs' />}>
          <ScrollText />
          {t('Usage Logs')}
        </DropdownMenuItem>
      )}
      <DropdownMenuSeparator />
    </>
  )
}
