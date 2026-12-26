import { useQuery } from '@tanstack/react-query'
import { ArrowDown, ArrowRight, ChevronDown } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import {
  DropdownMenu,
  DropdownMenuTrigger,
  DropdownMenuContent,
  DropdownMenuItem,
} from '@/components/ui/dropdown-menu'
import { useIsMobile } from '@/hooks/use-mobile'
import { noticeQueryOptions } from '@/hooks/use-notifications'
import { useStatus } from '@/hooks/use-status'
import { toIntlLocale } from '@/i18n/languages'
import { getModuleAccessFromStatus } from '@/lib/nav-modules'
import { homeContact } from '@/lib/publications'
import { useAuthStore } from '@/stores/auth-store'

export function HomeSections({
  catalog = false,
  mobile = false,
}: {
  catalog?: boolean
  mobile?: boolean
}) {
  const home = catalog ? '/' : ''
  const { t } = useTranslation()
  const { status } = useStatus()
  const { data: notice } = useQuery(noticeQueryOptions)
  const compact = useIsMobile() && mobile
  const more = [
    ['govern', t('Governance')],
    ['monitor', t('Usage monitoring')],
  ]
  if (status?.announcements_enabled || notice) {
    more.push(['news', t('Platform updates')])
  }
  if (homeContact(status?.home_contact)) more.push(['contact', t('Contact us')])
  return (
    <>
      <a href={`${home}#tools`}>{compact ? t('Tools') : t('Tool setup')}</a>
      {getModuleAccessFromStatus(status, 'pricing').enabled && (
        <a href='/pricing' aria-current={catalog ? 'page' : undefined}>
          {compact ? t('Models') : t('Models and pricing')}
        </a>
      )}
      <a href={`${home}#test`}>
        {compact ? t('API test') : t('Connection tests')}
      </a>
      {compact ? (
        <DropdownMenu modal={false}>
          <DropdownMenuTrigger render={<Button variant='ghost' size='sm' />}>
            {t('More')}
            <ChevronDown aria-hidden />
          </DropdownMenuTrigger>
          <DropdownMenuContent align='end'>
            {more.map(([hash, label]) => (
              <DropdownMenuItem
                key={hash}
                render={<a href={`${home}#${hash}`} />}
              >
                {label}
              </DropdownMenuItem>
            ))}
          </DropdownMenuContent>
        </DropdownMenu>
      ) : (
        more.map(([hash, label]) => (
          <a key={hash} href={`${home}#${hash}`}>
            {label}
          </a>
        ))
      )}
    </>
  )
}

export function HomeNavigation({ catalog = false }: { catalog?: boolean }) {
  const { t, i18n } = useTranslation()
  const member = useAuthStore((s) => !!s.auth.user)
  const tools = catalog ? '/#tools' : '#tools'
  const lang = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  return (
    <>
      <div className='home-anchors' lang={lang}>
        <HomeSections catalog={catalog} />
      </div>
      <a
        className='gateway-start'
        lang={lang}
        href={member ? '/dashboard' : tools}
      >
        {member ? (
          <>
            {t('Open console')} <ArrowRight aria-hidden size={16} />
          </>
        ) : (
          <>
            {t('Start building')} <ArrowDown aria-hidden size={16} />
          </>
        )}
      </a>
    </>
  )
}
