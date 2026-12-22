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
import { Button } from '@/components/ui/button'
import { activePublications, getAnnouncementKey } from '@/lib/publications'
import { statusQueryOptions } from '@/lib/status-query'
import { formatDateTimeObject } from '@/lib/time'
import { useNotificationStore } from '@/stores/notification-store'

export const Route = createFileRoute('/announcements/$id')({
  component: AnnouncementPage,
})

function AnnouncementPage() {
  const { id } = Route.useParams()
  const { t } = useTranslation()
  const { data, isLoading, isError, refetch } = useQuery({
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
      <article className='mx-auto max-w-4xl space-y-7 px-5 py-10 wrap-anywhere sm:py-14'>
        <Button
          role='link'
          variant='ghost'
          size='sm'
          className='-ml-2'
          render={<a href='/' />}
        >
          ← {t('Home')}
        </Button>
        {item ? (
          <>
            <header className='space-y-4'>
              <div className='flex flex-wrap items-center gap-3'>
                <AnnouncementTypeBadge announcement={item} />
                {item.publishDate && (
                  <time className='text-muted-foreground text-sm'>
                    {formatDateTimeObject(new Date(item.publishDate))}
                  </time>
                )}
              </div>
              <h1 className='text-3xl leading-tight font-semibold text-balance sm:text-4xl'>
                {item.title || t('Announcement Details')}
              </h1>
            </header>
            <AnnouncementDetailContent announcement={item} showAction />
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
