import {
  CalendarDays,
  ArrowRight,
  Megaphone,
  TriangleAlert,
  X,
} from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { EmptyState } from '@/components/empty-state'
import { Button } from '@/components/ui/button'
import { useStatus } from '@/hooks/use-status'
import {
  currentPublication,
  importantPublication,
  noticeFeed,
  orderedPublications,
  translatedPublication,
  urgentPublication,
} from '@/lib/platform-news'
import {
  activePublications,
  announcementUrl,
  getAnnouncementKey,
  safePublicUrl,
  type Publication,
} from '@/lib/publications'
import { useNotificationStore } from '@/stores/notification-store'

import { readNews, preview } from './news-actions'
import { useNewsDialogs } from './news-dialogs'
import { NewsItem } from './news-item'

export function Banner({ item }: { item?: Publication }) {
  const { t, i18n } = useTranslation()
  const hidden = useNotificationStore((s) => s.shownReminderKeys)
  const hide = useNotificationStore((s) => s.markReminderShown)
  const { dialogs, read } = useNewsDialogs(item ? [item] : [])
  if (!item) return null
  const key = `banner:${getAnnouncementKey(item)}`
  if (hidden.includes(key)) return null
  const local = translatedPublication(item, i18n.language)
  const { title, summary } = preview(local)
  const action = safePublicUrl(local.link)
  const urgent = urgentPublication(item)
  const Icon = urgent ? TriangleAlert : Megaphone
  return (
    <>
      <div className='bulletin-strip' data-urgent={urgent}>
        <div className='wrap'>
          <a
            href={announcementUrl(item)}
            onClick={(event) => {
              if (event.metaKey || event.ctrlKey) return
              event.preventDefault()
              read(item)
            }}
          >
            <Icon aria-hidden />
            <b>{urgent ? t('Important announcement') : t('Announcement')}</b>
            <strong>{title || t('Announcement Details')}</strong>
            {summary && <span>{summary}</span>}
            {(!action || !local.action) && (
              <em>
                {t('View details')} <ArrowRight aria-hidden />
              </em>
            )}
          </a>
          {action && local.action && (
            <a href={action} onClick={() => readNews([item])}>
              {local.action}
              <ArrowRight aria-hidden />
            </a>
          )}
          <Button
            variant='ghost'
            size='icon'
            aria-label={t('Dismiss announcement')}
            onClick={() => hide(key)}
          >
            <X />
          </Button>
        </div>
      </div>
      {dialogs}
    </>
  )
}

export function Updates({
  items,
  notice = '',
}: {
  items: Publication[]
  notice?: string
}) {
  const { t } = useTranslation()
  const archive = noticeFeed(items, notice)
  const feed = archive.filter((item) => currentPublication(item))
  const { dialogs, read, showArchive } = useNewsDialogs(archive)
  return (
    <section id='news'>
      <div className='wrap'>
        <div className='k'>05　/　{t('Platform updates')}</div>
        <div className='bulletin-heading'>
          <h2>{t('What’s new on the platform')}</h2>
          {!!archive.length && (
            <Button variant='link' onClick={showArchive}>
              {t('View all announcements')}
              <ArrowRight />
            </Button>
          )}
        </div>
        {feed.length ? (
          <NewsItem layout='hero' item={feed[0]} onRead={read} />
        ) : (
          <EmptyState
            icon={CalendarDays}
            className='min-h-48 rounded-2xl border border-solid bg-white'
            title={t('No recent updates')}
            description={t(
              'New product updates and platform announcements will appear here.'
            )}
          />
        )}
        {feed.length > 1 && (
          <div className='bulletin-recent'>
            {feed.slice(1, 4).map((item) => (
              <NewsItem
                key={getAnnouncementKey(item)}
                layout='compact'
                item={item}
                onRead={read}
              />
            ))}
          </div>
        )}
      </div>
      {dialogs}
    </section>
  )
}

export function ModelAnnouncement({ name }: { name: string }) {
  const { status } = useStatus()
  const { t, i18n } = useTranslation()
  const related = orderedPublications(activePublications(status)).find(
    (item) => {
      if (!importantPublication(item)) return false
      if (item.modelId) return item.modelId === name
      const href = safePublicUrl(item.link)
      if (!href) return false
      const target = new URL(href, window.location.origin)
      return (
        target.origin === window.location.origin &&
        target.pathname === `/pricing/${encodeURIComponent(name)}`
      )
    }
  )
  const { read, dialogs } = useNewsDialogs(related ? [related] : [])
  if (!related) return null
  return (
    <div className='bulletin-model' data-urgent={urgentPublication(related)}>
      <Megaphone aria-hidden />
      {preview(translatedPublication(related, i18n.language)).title}
      <Button variant='link' onClick={() => read(related)}>
        {t('Read announcement')}
        <ArrowRight />
      </Button>
      {dialogs}
    </div>
  )
}
