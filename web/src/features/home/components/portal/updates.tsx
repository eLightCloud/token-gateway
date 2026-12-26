import { useTranslation } from 'react-i18next'

import type { homeContact } from '@/lib/publications'

import { Snippet } from './snippet'

export { AnnouncementReminder as Reminder } from '@/components/announcements/announcement-reminder'
export { Banner, Updates } from '@/components/announcements/product-updates'

export function Contacts({
  contact,
  hasUpdates,
}: {
  hasUpdates: boolean
  contact: ReturnType<typeof homeContact>
}) {
  const { t } = useTranslation()
  if (!contact) return null
  return (
    <section id='contact'>
      <div className='wrap'>
        <div className='k'>
          {hasUpdates ? '06' : '05'}　/　{t('Contact us')}
        </div>
        <h2>{t('Need help connecting or onboarding your team?')}</h2>
        <div className='support'>
          {contact.telegram && (
            <div className='panel'>
              <h3>Telegram · {t('Technical support')}</h3>
              <p>
                {t(
                  'Include the tool version, request ID, time and a redacted error message.'
                )}
              </p>
              <a
                href={`https://t.me/${contact.telegram}`}
                rel='noreferrer'
                target='_blank'
              >
                @{contact.telegram} ↗
              </a>

              <Snippet
                title={t('Support template')}
                code={t(
                  'Tool and version\nRequest ID\nTime and time zone\nRedacted error'
                )}
              />
            </div>
          )}
          {contact.email && (
            <div className='panel'>
              <h3>{t('Email · Enterprise inquiries')}</h3>
              <p>
                {t(
                  'Tell us about your team, use cases, models and deployment needs.'
                )}
              </p>
              <a href={`mailto:${contact.email}`}>{contact.email} ↗</a>

              <Snippet
                title={t('Inquiry template')}
                code={t(
                  'Team size\nUse cases\nRequired models\nDeployment needs'
                )}
              />
            </div>
          )}
        </div>
        <small>
          {t(
            'Never share API keys, login credentials, full request bodies or source code.'
          )}
        </small>
      </div>
    </section>
  )
}
