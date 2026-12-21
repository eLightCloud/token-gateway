import { Link } from '@tanstack/react-router'
import { useTranslation } from 'react-i18next'

import { useStatus } from '@/hooks/use-status'

export function AccessHeading(props: { register?: boolean }) {
  const { t } = useTranslation()
  const { status } = useStatus()
  const registrationAvailable =
    !status?.self_use_mode_enabled && status?.register_enabled !== false
  return (
    <>
      <div className='auth-heading'>
        <h1>{props.register ? t('Create an account') : t('Welcome back')}</h1>
        <p>
          {props.register
            ? t('Create an account to access the AI gateway.')
            : t('Sign in to manage models, channels and enterprise usage.')}
        </p>
      </div>
      {(props.register || registrationAvailable) && (
        <nav className='auth-tabs' aria-label={t('Account access')}>
          <Link
            to='/sign-in'
            className='auth-tab'
            aria-current={!props.register ? 'page' : undefined}
          >
            {t('Account sign in')}
          </Link>
          {registrationAvailable && (
            <Link
              to='/sign-up'
              className='auth-tab'
              aria-current={props.register ? 'page' : undefined}
            >
              {t('Create an account')}
            </Link>
          )}
        </nav>
      )}
    </>
  )
}
