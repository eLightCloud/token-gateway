import { useTranslation } from 'react-i18next'

import { useStatus } from '@/hooks/use-status'

import { SystemUpdateAction } from './system-update-action'

export function ConsoleVersion() {
  const { t } = useTranslation()
  const { status, error } = useStatus()
  const version = status?.version?.trim()
  const known = version && version !== 'v0.0.0' && version !== '0.0.0'

  return (
    <div className='console-status'>
      <span data-connected={Boolean(status && !error)}>
        {status && !error ? t('Site connected') : t('Site unavailable')}
      </span>
      {known && !error && (
        <span
          title={version}
          className='ms-auto min-w-0 truncate font-mono tabular-nums'
        >
          <span className='sr-only'>{t('Current version')} </span>
          {version}
        </span>
      )}
      <SystemUpdateAction presentation='version' />
    </div>
  )
}
