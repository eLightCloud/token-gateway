import { ArrowRight, Bell, CheckCheck, X } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { EmptyState } from '@/components/empty-state'
import { Button } from '@/components/ui/button'
import {
  Drawer,
  DrawerContent,
  DrawerTitle,
  DrawerTrigger,
} from '@/components/ui/drawer'
import {
  Popover,
  PopoverContent,
  PopoverTitle,
  PopoverTrigger,
} from '@/components/ui/popover'
import { useIsMobile } from '@/hooks/use-mobile'
import { formatNumber } from '@/lib/format'
import {
  currentPublication,
  importantPublication,
  noticeFeed,
  unreadPublication,
  urgentPublication,
} from '@/lib/platform-news'
import { getAnnouncementKey, type Publication } from '@/lib/publications'
import { cn } from '@/lib/utils'
import { useNotificationStore } from '@/stores/notification-store'

import { readNews } from './news-actions'
import { useNewsDialogs } from './news-dialogs'
import { NewsItem } from './news-item'

interface FeedProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  unreadCount: number
  notice: string
  announcements: Publication[]
  loading: boolean
  failed?: boolean
  className?: string
}
export function NotificationPopover(props: FeedProps) {
  const { t } = useTranslation()
  const mobile = useIsMobile()
  const items = noticeFeed(props.announcements, props.notice)
  const { read, dialogs, showArchive } = useNewsDialogs(items)
  const keys = useNotificationStore((s) => s.readAnnouncementKeys)
  const last = useNotificationStore((s) => s.lastReadNotice)
  const unread = (item: Publication) => unreadPublication(item, keys, last)
  const current = items.filter((item) => currentPublication(item))
  const top = current.find(importantPublication)
  const recent = current
    .filter((item) => item !== top)
    .sort((a, b) => Number(unread(b)) - Number(unread(a)))
    .slice(0, top ? 2 : 3)
  const close = () => props.onOpenChange(false)
  const openItem = (item: Publication) => {
    close()
    read(item)
  }
  const count = props.unreadCount
  const trigger = (
    <Button
      variant='ghost'
      size='icon'
      className={cn('relative size-10', props.className)}
      aria-label={
        count
          ? t('Platform announcements, {{total}} unread', {
              total: formatNumber(count),
            })
          : t('Platform announcements')
      }
    >
      <Bell className='size-5' aria-hidden />
      {count > 0 && (
        <span
          className='bulletin-count'
          data-urgent={top && urgentPublication(top) && unread(top)}
        >
          {count > 9 ? '9+' : formatNumber(count)}
        </span>
      )}
    </Button>
  )
  const Title = mobile ? DrawerTitle : PopoverTitle
  const feed = (
    <>
      <div className='bulletin-title'>
        <Title>{t('Platform announcements')}</Title>
        {count > 0 ? (
          <>
            <span role='status'>
              {t('{{total}} unread', { total: formatNumber(count) })}
            </span>
            <Button variant='ghost' size='sm' onClick={() => readNews(current)}>
              <CheckCheck />
              {t('Mark all as read')}
            </Button>
          </>
        ) : (
          !!current.length && <span role='status'>{t('All caught up')}</span>
        )}
        <Button
          variant='ghost'
          size='icon'
          aria-label={t('Close')}
          onClick={close}
        >
          <X />
        </Button>
      </div>
      <div className='bulletin-list min-h-0 overflow-y-auto overscroll-contain'>
        {top && <NewsItem item={top} layout='highlight' onRead={openItem} />}
        {recent.map((item) => (
          <NewsItem
            key={getAnnouncementKey(item)}
            item={item}
            onRead={openItem}
          />
        ))}
        {props.failed && (
          <p role='status' className='py-4 text-center text-sm'>
            {t('Some announcements could not be loaded.')}
          </p>
        )}
        {!current.length && !!items.length && !props.failed && (
          <EmptyState
            icon={Bell}
            className='min-h-40'
            title={t('No new announcements')}
            description={t('You can still browse earlier announcements.')}
          />
        )}
        {!items.length && !props.failed && (
          <EmptyState
            icon={Bell}
            className='min-h-44'
            title={
              props.loading ? t('Loading...') : t('No system announcements')
            }
          />
        )}
      </div>
      {!!items.length && (
        <Button
          variant='ghost'
          className='bulletin-more'
          onClick={() => {
            close()
            showArchive()
          }}
        >
          {t('View all announcements')}
          <ArrowRight />
        </Button>
      )}
    </>
  )
  const controls = { open: props.open, onOpenChange: props.onOpenChange }
  return (
    <>
      {mobile ? (
        <Drawer {...controls}>
          <DrawerTrigger asChild>{trigger}</DrawerTrigger>
          <DrawerContent aria-describedby={undefined} className='bulletin-feed'>
            {feed}
          </DrawerContent>
        </Drawer>
      ) : (
        <Popover {...controls}>
          <PopoverTrigger render={trigger} />
          <PopoverContent
            align='end'
            sideOffset={10}
            collisionPadding={10}
            className='bulletin-feed'
          >
            {feed}
          </PopoverContent>
        </Popover>
      )}
      {dialogs}
    </>
  )
}
