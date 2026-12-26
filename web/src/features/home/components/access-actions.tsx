import { ArrowRight } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { useStatus } from '@/hooks/use-status'
import { getModuleAccessFromStatus } from '@/lib/nav-modules'

import { HomeLink } from './home-link'

export function AccessActions(props: {
  isAuthenticated?: boolean
  destination?: '/keys'
  returnTo?: string
  showCatalog?: boolean
}) {
  const { t } = useTranslation()
  const { status } = useStatus()
  const pricing = getModuleAccessFromStatus(status, 'pricing')
  let href = '/sign-in'
  let label = t('Sign in to console')
  if (props.destination) {
    href = props.returnTo
      ? `/keys?connection=${encodeURIComponent(props.returnTo)}`
      : props.destination
    label = t('Get API key')
  } else if (props.isAuthenticated) {
    href = '/dashboard'
    label = t('Open console')
  } else if (status?.register_enabled && !status.self_use_mode_enabled) {
    href = '/sign-up'
    label = t('Start building')
  }
  return (
    <>
      <HomeLink
        href={href}
        className='home-button home-button-primary home-button-large'
      >
        {label}
        <ArrowRight className='size-4' aria-hidden='true' />
      </HomeLink>
      {props.showCatalog && pricing.enabled && (
        <HomeLink
          href='/pricing'
          className='home-button home-button-secondary home-button-large'
        >
          {t('Models and pricing')}
        </HomeLink>
      )}
    </>
  )
}
