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
import { createFileRoute, Link, useNavigate } from '@tanstack/react-router'
import { Loader2 } from 'lucide-react'
import { useEffect, useMemo } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { ErrorState } from '@/components/error-state'
import { Main } from '@/components/layout'
import { Button } from '@/components/ui/button'
import { useActiveChatKey } from '@/features/chat/hooks/use-active-chat-key'
import { useChatPresets } from '@/features/chat/hooks/use-chat-presets'
import { resolveChatUrl } from '@/features/chat/lib/chat-links'
import { handleServerError } from '@/lib/handle-server-error'

export const Route = createFileRoute('/_authenticated/chat2link')({
  component: Chat2LinkPage,
})

function Chat2LinkPage() {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const { chatPresets, serverAddress } = useChatPresets()

  const firstWebPreset = useMemo(
    () => chatPresets.find((p) => p.type === 'web'),
    [chatPresets]
  )

  const { data: activeKey, error: keyError } = useActiveChatKey(
    Boolean(firstWebPreset)
  )

  const resolvedUrl = useMemo(() => {
    if (!firstWebPreset || activeKey === undefined) return ''
    return resolveChatUrl({
      template: firstWebPreset.url,
      apiKey: activeKey,
      serverAddress,
    })
  }, [activeKey, firstWebPreset, serverAddress])

  useEffect(() => {
    if (!firstWebPreset) {
      if (chatPresets.length > 0) {
        toast.error(t('No available Web chat links'))
      }
      return
    }

    if (activeKey === undefined && !keyError) return

    if (keyError || !activeKey) {
      const message =
        keyError instanceof Error
          ? keyError.message
          : t('No enabled tokens available')
      handleServerError(keyError, message)
      navigate({ to: '/keys' })
      return
    }

    if (resolvedUrl) {
      window.location.href = resolvedUrl
    }
  }, [
    firstWebPreset,
    activeKey,
    keyError,
    resolvedUrl,
    chatPresets.length,
    navigate,
    t,
  ])

  if (!firstWebPreset) {
    return (
      <Main className='flex h-full items-center justify-center p-6'>
        <ErrorState
          className='w-full'
          title={t('No available Web chat links')}
          description={t(
            'Unable to generate chat link. Please contact your administrator.'
          )}
          action={
            <Button variant='outline' render={<Link to='/dashboard' />}>
              {t('Return to dashboard')}
            </Button>
          }
        />
      </Main>
    )
  }

  if (activeKey && !keyError && !resolvedUrl) {
    return (
      <Main className='flex h-full items-center justify-center p-6'>
        <ErrorState
          className='w-full'
          title={t('Unable to open chat')}
          description={t(
            'Unable to generate chat link. Please contact your administrator.'
          )}
          action={
            <Button variant='outline' render={<Link to='/dashboard' />}>
              {t('Return to dashboard')}
            </Button>
          }
        />
      </Main>
    )
  }

  return (
    <Main className='flex h-full flex-col items-center justify-center gap-3'>
      <Loader2 className='text-muted-foreground h-8 w-8 animate-spin' />
      <p className='text-muted-foreground text-sm'>
        {t('Redirecting to chat page...')}
      </p>
    </Main>
  )
}
