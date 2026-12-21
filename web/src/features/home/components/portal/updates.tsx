import { useEffect, useState, useRef } from 'react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import { AnnouncementDetailModal } from '@/features/dashboard/components/overview/announcement-detail-dialog'
import { getPreviewText } from '@/features/dashboard/lib/text'
import {
  announcementUrl,
  getAnnouncementKey,
  isNewPublication,
  safePublicUrl,
  type Publication,
  type homeContact,
} from '@/lib/publications'
import { formatDateTimeObject } from '@/lib/time'
import { useNotificationStore } from '@/stores/notification-store'

import { Snippet } from './snippet'

function headline(item: Publication) {
  return item.title || getPreviewText(item.content || '', 76)
}

export function Banner({ item }: { item?: Publication }) {
  const { t } = useTranslation()
  if (!item) return null
  return (
    <a className='news' href={announcementUrl(item)}>
      {isNewPublication(item) ? 'NEW' : t('Featured')}
      <span>{headline(item)}</span>
      {t('View details')} →
    </a>
  )
}

export function Reminder({ items }: { items: Publication[] }) {
  const read = useNotificationStore((s) => s.readAnnouncementKeys)
  const seen = useNotificationStore((s) => s.shownReminderKeys)
  const mark = useNotificationStore((s) => s.markReminderShown)
  const [shown, setShown] = useState<string>()
  const [open, setOpen] = useState(false)
  const { t } = useTranslation()
  const deferred = useRef(new Set<string>())
  const item = items.find(
    (post) => post.popup && getAnnouncementKey(post) === shown
  )
  useEffect(() => {
    if (open && item) return
    const pending = items
      .filter((post) => post.popup)
      .map(getAnnouncementKey)
      .filter(
        (key) =>
          !read.includes(key) &&
          !seen.includes(key) &&
          !deferred.current.has(key)
      )
    const key = pending[0]
    if (!key) return
    // Only one automatic reminder per batch. Later publications can still appear.
    for (const id of pending) deferred.current.add(id)
    setShown(key)
    setOpen(true)
    mark(key)
  }, [items, item, open, read, seen, mark])
  if (!item || !shown) return null
  return (
    <AnnouncementDetailModal
      announcement={item}
      open={open}
      onOpenChange={setOpen}
      footer={
        <>
          <Button variant='outline' onClick={() => setOpen(false)}>
            {t('Read later')}
          </Button>
          <Button render={<a href={announcementUrl(item)} />}>
            {t('View details')}
          </Button>
        </>
      }
    />
  )
}

export function Updates({ items }: { items: Publication[] }) {
  const { t } = useTranslation()
  const [selected, setSelected] = useState('')
  const read = useNotificationStore((s) => s.readAnnouncementKeys)
  const highlights = items.filter((item) => item.featured)
  const featured =
    highlights.find((item) => getAnnouncementKey(item) === selected) ??
    highlights[0]
  const ordinary = items.filter((item) => !item.featured)
  const hasAction = featured?.action && safePublicUrl(featured.link)
  const labels = {
    product: t('Product update'),
    model: t('New model'),
    campaign: t('Promotion'),
    maintenance: t('Maintenance notice'),
  }
  if (!items.length) return null
  return (
    <section id='news'>
      <div className='wrap'>
        <div className='k'>05　/　{t('Product news')}</div>
        <h2>{t('Updates and announcements')}</h2>
        {featured && (
          <article className='promo'>
            <div>
              <div className='k'>
                {labels[featured.category ?? 'product']} · {t('Featured')}{' '}
                {featured.pinned && <span>{t('Pinned')} · </span>}
                {isNewPublication(featured) && 'NEW'}
                {!read.includes(getAnnouncementKey(featured)) && (
                  <span className='promo-unread'>{t('Unread')}</span>
                )}
              </div>
              <h3>{headline(featured)}</h3>
              <p>
                {featured.summary ||
                  getPreviewText(featured.content || '', 180)}
              </p>
              <div className='flex'>
                {hasAction && (
                  <a className='btn' href={hasAction}>
                    {featured.action} →
                  </a>
                )}
                <a
                  className={hasAction ? 'promo-details' : 'btn'}
                  href={announcementUrl(featured)}
                >
                  {t('View details')} →
                </a>
              </div>
            </div>
            {safePublicUrl(featured.cover) ? (
              <img
                className='w-full rounded-xl object-cover'
                loading='lazy'
                alt=''
                src={safePublicUrl(featured.cover)}
                referrerPolicy='no-referrer'
              />
            ) : (
              <div className='art'>
                <img src='/lighting-mark.svg' width='48' alt='' />
                <strong>Lighting</strong>
                <div>{labels[featured.category ?? 'product']}</div>
                <em>
                  {featured.publishDate &&
                    formatDateTimeObject(new Date(featured.publishDate))}
                </em>
              </div>
            )}
          </article>
        )}
        {highlights.length > 1 && (
          <div className='tabs'>
            {highlights.map((item) => (
              <Button
                key={getAnnouncementKey(item)}
                variant='outline'
                aria-pressed={item === featured}
                onClick={() => setSelected(getAnnouncementKey(item))}
              >
                {headline(item)}
              </Button>
            ))}
          </div>
        )}
        {ordinary.map((item, index) => (
          <a
            className={index === 0 ? 'update-row row panel' : 'update-row row'}
            key={getAnnouncementKey(item)}
            href={announcementUrl(item)}
          >
            <div>
              <div className='flex'>
                <small>
                  {labels[item.category ?? 'product']} ·{' '}
                  {item.publishDate &&
                    formatDateTimeObject(new Date(item.publishDate))}
                </small>
                {item.pinned && <span className='tag'>{t('Pinned')}</span>}
                {isNewPublication(item) && <span className='tag'>NEW</span>}
                {!read.includes(getAnnouncementKey(item)) && (
                  <span className='text-red-600' aria-label={t('Unread')}>
                    ●
                  </span>
                )}
              </div>
              <b>{headline(item)}</b>
              {item.summary && <p>{item.summary}</p>}
            </div>
            <span className={index === 0 ? 'btn' : 'small'}>
              {t('View details')} →
            </span>
          </a>
        ))}
      </div>
    </section>
  )
}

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
