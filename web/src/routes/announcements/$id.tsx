import { useQuery } from '@tanstack/react-query'
import { createFileRoute } from '@tanstack/react-router'
import { useEffect } from 'react'
import { useTranslation } from 'react-i18next'

import { PublicLayout } from '@/components/layout'
import { RichContent } from '@/components/rich-content'
import {
  activePublications,
  getAnnouncementKey,
  safePublicUrl,
} from '@/lib/publications'
import { statusQueryOptions } from '@/lib/status-query'
import { formatDateTimeObject } from '@/lib/time'
import { useNotificationStore } from '@/stores/notification-store'

export const Route = createFileRoute('/announcements/$id')({
  component: AnnouncementPage,
})

function AnnouncementPage() {
  const { id } = Route.useParams()
  const { t } = useTranslation()
  const { data, isLoading } = useQuery({
    ...statusQueryOptions,
  })
  const item = activePublications(data).find(
    (announcement) => getAnnouncementKey(announcement) === id
  )
  const mark = useNotificationStore((s) => s.markAnnouncementsRead)
  useEffect(() => {
    if (item) mark([id])
  }, [id, item, mark])
  return (
    <PublicLayout>
      <article className='mx-auto max-w-3xl space-y-6 px-5 py-16 wrap-anywhere'>
        <a className='text-primary' href='/'>
          ← {t('Home')}
        </a>
        {item ? (
          <>
            <h1 className='text-3xl font-semibold'>
              {item.title || t('Announcement Details')}
            </h1>
            {item.publishDate && (
              <time className='text-muted-foreground block'>
                {formatDateTimeObject(new Date(item.publishDate))}
              </time>
            )}
            {safePublicUrl(item.cover) && (
              <img
                alt=''
                className='max-h-96 w-full rounded-xl object-cover'
                src={safePublicUrl(item.cover)}
                referrerPolicy='no-referrer'
              />
            )}
            {item.summary && (
              <p className='text-muted-foreground text-lg'>{item.summary}</p>
            )}
            <RichContent breaks content={item.content || ''} />
            {item.extra && <RichContent breaks content={item.extra} />}
            {item.action && safePublicUrl(item.link) && (
              <a
                className='bg-primary text-primary-foreground inline-block rounded-lg px-5 py-3'
                href={safePublicUrl(item.link)}
              >
                {item.action} →
              </a>
            )}
          </>
        ) : (
          <p>
            {isLoading
              ? t('Loading...')
              : t('This announcement is unavailable or has expired.')}
          </p>
        )}
      </article>
    </PublicLayout>
  )
}
