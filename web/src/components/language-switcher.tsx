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
import { Globe2 } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import { updateUserLanguage } from '@/features/profile/api'
import { parseUserSettings } from '@/features/profile/lib'
import { rememberGuestLanguage } from '@/i18n/guest-language'
import { normalizeInterfaceLanguage } from '@/i18n/languages'
import { handleServerError } from '@/lib/handle-server-error'
import { requireServerSuccess } from '@/lib/server-error-message'
import { useAuthStore } from '@/stores/auth-store'

export function LanguageSwitcher() {
  const { i18n, t } = useTranslation()
  const [saving, setSaving] = useState(false)
  const user = useAuthStore((s) => s.auth.user)
  const current = normalizeInterfaceLanguage(i18n.language)
  const next = current === 'en' ? 'zhCN' : 'en'
  const label =
    next === 'en' ? t('Switch to English') : t('Switch to Simplified Chinese')
  const change = async () => {
    const section =
      window.scrollY > 0
        ? [
            ...document.querySelectorAll('main .lighting-portal > section[id]'),
          ].find((element) => {
            const bounds = element.getBoundingClientRect()
            return (
              bounds.top <= window.innerHeight / 2 &&
              bounds.bottom > window.innerHeight / 2
            )
          })
        : undefined
    const top = section?.getBoundingClientRect().top
    setSaving(true)
    try {
      await i18n.changeLanguage(next)
      if (section && top !== undefined) {
        requestAnimationFrame(() => {
          if (section.isConnected) {
            window.scrollBy({
              top: section.getBoundingClientRect().top - top,
              behavior: 'instant',
            })
          }
        })
      }
      if (!user) {
        rememberGuestLanguage(next)
        return
      }
      if (
        user.reseller_kind === 'agent' ||
        useAuthStore.getState().auth.user !== user
      ) {
        return
      }
      requireServerSuccess(await updateUserLanguage(next))
      const auth = useAuthStore.getState().auth
      if (auth.user !== user) return
      const settings =
        typeof user.setting === 'string'
          ? parseUserSettings(user.setting)
          : user.setting
      auth.setUser({
        ...user,
        language: next,
        setting: JSON.stringify({ ...settings, language: next }),
      })
    } catch (error) {
      await i18n.changeLanguage(current)
      handleServerError(error, t('Failed to update settings'))
    } finally {
      setSaving(false)
    }
  }
  return (
    <Button
      className='portal-language'
      variant='ghost'
      aria-label={label}
      title={label}
      onClick={change}
      disabled={saving}
    >
      <Globe2 aria-hidden />
      <span lang={next === 'en' ? 'en' : 'zh-CN'}>
        {next === 'en' ? 'EN' : '中文'}
      </span>
    </Button>
  )
}
