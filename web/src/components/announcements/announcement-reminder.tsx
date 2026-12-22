import { ChevronLeft, ChevronRight } from 'lucide-react'
import { useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { AnnouncementDetailModal } from '@/components/announcements/announcement-detail-dialog'
import { Button } from '@/components/ui/button'
import {
  announcementUrl,
  getAnnouncementKey,
  type Publication,
} from '@/lib/publications'
import { useNotificationStore } from '@/stores/notification-store'

export function AnnouncementReminder(props: { items: Publication[] }) {
  const { t } = useTranslation()
  const read = useNotificationStore((state) => state.readAnnouncementKeys)
  const seen = useNotificationStore((state) => state.shownReminderKeys)
  const markShown = useNotificationStore((state) => state.markReminderShown)
  const markRead = useNotificationStore((state) => state.markAnnouncementsRead)
  const [open, setOpen] = useState(false)
  const [queue, setQueue] = useState<string[]>([])
  const [activeIndex, setActiveIndex] = useState(0)

  useEffect(() => {
    if (open) return
    const pending = props.items.filter((item) => {
      if (!item.popup) return false
      const key = getAnnouncementKey(item)
      return !read.includes(key) && !seen.includes(key)
    })
    if (!pending.length) return

    const keys = pending.map(getAnnouncementKey)
    setQueue(keys)
    setActiveIndex(0)
    setOpen(true)
    keys.forEach(markShown)
  }, [props.items, open, read, seen, markShown])

  const key = queue[activeIndex]
  const item = props.items.find(
    (announcement) => getAnnouncementKey(announcement) === key
  )
  if (!item) return null

  const close = () => {
    setOpen(false)
    setActiveIndex(0)
  }
  const detailsUrl = announcementUrl(item)

  return (
    <AnnouncementDetailModal
      announcement={item}
      open={open}
      onOpenChange={(nextOpen) => {
        if (!nextOpen) close()
      }}
      emphasized
      footer={
        <div className='flex w-full flex-col gap-3 sm:flex-row sm:items-center sm:justify-between'>
          {queue.length > 1 ? (
            <div
              className='flex items-center gap-2'
              role='group'
              aria-label={t('Announcement navigation')}
            >
              <Button
                variant='outline'
                size='icon'
                aria-label={t('Previous announcement')}
                disabled={activeIndex === 0}
                onClick={() => setActiveIndex((index) => index - 1)}
              >
                <ChevronLeft aria-hidden='true' />
              </Button>
              <span
                className='text-muted-foreground min-w-16 text-center text-xs tabular-nums'
                aria-live='polite'
                aria-atomic='true'
              >
                {t('Announcement {{current}} of {{total}}', {
                  current: activeIndex + 1,
                  total: queue.length,
                })}
              </span>
              <Button
                variant='outline'
                size='icon'
                aria-label={t('Next announcement')}
                disabled={activeIndex === queue.length - 1}
                onClick={() => setActiveIndex((index) => index + 1)}
              >
                <ChevronRight aria-hidden='true' />
              </Button>
            </div>
          ) : (
            <span className='hidden sm:block' />
          )}
          <div className='flex flex-col-reverse gap-2 sm:flex-row'>
            <Button variant='outline' onClick={close}>
              {t('Read later')}
            </Button>
            <Button
              role='link'
              render={
                <a
                  href={detailsUrl}
                  onClick={() => {
                    markRead([key])
                    close()
                  }}
                />
              }
            >
              {t('View details')}
              <ChevronRight data-icon='inline-end' aria-hidden='true' />
            </Button>
          </div>
        </div>
      }
    />
  )
}
