/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/
import { Link, useSearch } from '@tanstack/react-router'
import { useTranslation } from 'react-i18next'

import { useStatus } from '@/hooks/use-status'

import { AuthLayout } from '../auth-layout'
import { TermsFooter } from '../components/terms-footer'
import { sanitizeAuthRedirect } from '../lib/auth-redirect'
import { LoginHeading, LoginShowcase } from './components/login-presentation'
import { UserAuthForm } from './components/user-auth-form'

export function SignIn() {
  const { redirect } = useSearch({ from: '/(auth)/sign-in' })
  const { status } = useStatus()
  const { t } = useTranslation()
  const destination =
    sanitizeAuthRedirect(redirect, window.location.origin) ?? undefined
  const path = destination?.split(/[?#]/)[0] ?? ''
  const pricing = path === '/pricing' || path.startsWith('/pricing/')

  return (
    <AuthLayout
      showcase={<LoginShowcase />}
      pricingReturn={pricing ? destination : undefined}
    >
      <div className='w-full'>
        <LoginHeading pricing={pricing} path={path} />
        <UserAuthForm redirectTo={destination} />
        {status && (
          <p className='login-assist'>
            {status.register_enabled && !status.self_use_mode_enabled ? (
              <>
                {t('No account yet?')}{' '}
                <Link to='/sign-up'>{t('Create an account')}</Link>
              </>
            ) : (
              t('Need access? Contact your administrator.')
            )}
          </p>
        )}

        <TermsFooter
          variant='sign-in'
          status={status}
          className='text-center'
        />
      </div>
    </AuthLayout>
  )
}
