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
import { Link } from '@tanstack/react-router'
import { ArrowLeft } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { LanguageSwitcher } from '@/components/language-switcher'
import { Brand } from '@/components/lighting/brand'
import { Skeleton } from '@/components/ui/skeleton'
import { useSystemConfig } from '@/hooks/use-system-config'

import { AuthShowcase } from './components/auth-showcase'

type AuthLayoutProps = {
  children: React.ReactNode
}

export function AuthLayout({ children }: AuthLayoutProps) {
  const { t } = useTranslation()
  const { systemName, logo, loading } = useSystemConfig()

  return (
    <main className='auth-page lighting-access portal-auth'>
      <Link className='auth-home-link' to='/'>
        <ArrowLeft size={16} aria-hidden='true' />
        {t('Back to home')}
      </Link>
      <div className='auth-console-link'>
        <LanguageSwitcher />
      </div>
      <div className='auth-layout'>
        <AuthShowcase />
        <section className='auth-card' aria-label={t('Account access')}>
          <Link to='/' className='auth-brand'>
            {loading ? (
              <Skeleton className='h-9 w-40' />
            ) : (
              <Brand name={systemName} logo={logo} />
            )}
          </Link>
          {children}
        </section>
      </div>
    </main>
  )
}
