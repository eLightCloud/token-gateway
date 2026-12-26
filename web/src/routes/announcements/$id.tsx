import { useQuery } from '@tanstack/react-query'
import { createFileRoute } from '@tanstack/react-router'
import { useEffect } from 'react'
import { useTranslation } from 'react-i18next'

import {
  AnnouncementDetailContent,
  AnnouncementTypeBadge,
} from '@/components/announcements/announcement-detail-content'
import { ErrorState } from '@/components/error-state'
import { PublicLayout } from '@/components/layout'
import { translatedPublication } from '@/lib/platform-news'
import { activePublications, getAnnouncementKey } from '@/lib/publications'
import { statusQueryOptions } from '@/lib/status-query'
import { formatDateTimeObject } from '@/lib/time'
import { useNotificationStore } from '@/stores/notification-store'

export const Route = createFileRoute('/announcements/$id')({
  component: AnnouncementPage,
})

function AnnouncementPage() {
  const { id } = Route.useParams()
  const { t, i18n } = useTranslation()
  const { data, isLoading, isError, refetch } = useQuery({
    ...statusQueryOptions,
  })
  const raw = activePublications(data).find(
    (announcement) => getAnnouncementKey(announcement) === id
  )
  const item = raw && translatedPublication(raw, i18n.language)
  const mark = useNotificationStore((s) => s.markAnnouncementsRead)
  useEffect(() => {
    if (raw) mark([id])
  }, [id, raw, mark])
  return (
    <PublicLayout className='portal-announcement-page'>
      <article className='portal-announcement-article'>
        {item ? (
          <>
            <header className='portal-announcement-header'>
              <div className='portal-announcement-meta'>
                <AnnouncementTypeBadge announcement={item} />
                {item.publishDate && (
                  <time>
                    {formatDateTimeObject(new Date(item.publishDate))}
                  </time>
                )}
              </div>
              <h1>{item.title || item.summary || t('Announcement Details')}</h1>
            </header>
            <AnnouncementDetailContent
              announcement={item}
              showAction
              showSummary={Boolean(item.title)}
            />
          </>
        ) : null}
        {!item && isLoading ? <p>{t('Loading...')}</p> : null}
        {!item && !isLoading && isError ? (
          <ErrorState
            title={t('Failed to load')}
            description={t('Please try again later.')}
            onRetry={() => void refetch()}
          />
        ) : null}
        {!item && !isLoading && !isError ? (
          <p>{t('This announcement is unavailable or has expired.')}</p>
        ) : null}
      </article>
    </PublicLayout>
  )
}
