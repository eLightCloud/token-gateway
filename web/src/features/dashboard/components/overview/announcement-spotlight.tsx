import { ArrowRight, Megaphone, X } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { AnnouncementTypeBadge } from '@/components/announcements/announcement-detail-content'
import { AnnouncementReminder } from '@/components/announcements/announcement-reminder'
import {
  Alert,
  AlertAction,
  AlertDescription,
  AlertTitle,
} from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { useAnnouncements } from '@/features/dashboard/hooks/use-status-data'
import { getPreviewText } from '@/features/dashboard/lib/text'
import {
  currentPublication,
  orderedPublications,
  translatedPublication,
} from '@/lib/platform-news'
import {
  announcementUrl,
  getAnnouncementKey,
  isNewPublication,
} from '@/lib/publications'
import { formatDateTimeObject } from '@/lib/time'
import { useNotificationStore } from '@/stores/notification-store'

export function AnnouncementSpotlight() {
  const { t, i18n } = useTranslation()
  const { items } = useAnnouncements()
  const [dismissed, setDismissed] = useState<string[]>([])
  const markRead = useNotificationStore((state) => state.markAnnouncementsRead)
  const raw = orderedPublications(items)
    .filter((item) => currentPublication(item))
    .find(
      (announcement) => !dismissed.includes(getAnnouncementKey(announcement))
    )
  const itemKey = raw ? getAnnouncementKey(raw) : ''
  const item = raw && translatedPublication(raw, i18n.language)

  return (
    <>
      {item && raw && (
        <Alert
          aria-label={t('Latest announcement')}
          className='border-primary/25 from-primary/10 via-info/5 to-card overflow-hidden rounded-2xl bg-gradient-to-r px-4 py-3 shadow-xs sm:px-5'
        >
          <Megaphone
            className='text-primary mt-0.5 size-5!'
            aria-hidden='true'
          />
          <AlertTitle className='pr-8'>
            <div className='flex min-w-0 flex-wrap items-center gap-x-3 gap-y-1.5'>
              <AnnouncementTypeBadge announcement={item} />
              {isNewPublication(item) && (
                <span className='text-primary text-xs font-semibold tracking-wide'>
                  NEW
                </span>
              )}
              <h2 className='min-w-0 text-sm font-semibold text-pretty sm:text-base'>
                {item.title || getPreviewText(item.content ?? '', 90)}
              </h2>
            </div>
          </AlertTitle>
          <AlertDescription className='col-start-2 pr-6'>
            {(item.summary || item.content) && (
              <p className='line-clamp-2 max-w-4xl leading-6'>
                {item.summary || getPreviewText(item.content ?? '', 180)}
              </p>
            )}
            <div className='mt-2 flex flex-wrap items-center gap-x-4 gap-y-2'>
              {item.publishDate && (
                <time className='text-muted-foreground text-xs'>
                  {formatDateTimeObject(new Date(item.publishDate))}
                </time>
              )}
              <Button
                role='link'
                variant='link'
                size='sm'
                className='h-auto min-h-7 px-0'
                render={
                  <a
                    href={announcementUrl(raw)}
                    onClick={() => markRead([itemKey])}
                  />
                }
              >
                {t('View details')}
                <ArrowRight data-icon='inline-end' aria-hidden='true' />
              </Button>
              {items.length > 1 && (
                <a
                  href='#announcements'
                  className='text-muted-foreground hover:text-foreground text-xs underline-offset-4 hover:underline'
                >
                  {t('View all {{count}} announcements', {
                    count: items.length,
                  })}
                </a>
              )}
            </div>
          </AlertDescription>
          <AlertAction className='top-3 right-3'>
            <Button
              variant='ghost'
              size='icon-sm'
              aria-label={t('Dismiss announcement')}
              onClick={() => setDismissed((keys) => [...keys, itemKey])}
            >
              <X aria-hidden='true' />
            </Button>
          </AlertAction>
        </Alert>
      )}
      <AnnouncementReminder items={items} />
    </>
  )
}
