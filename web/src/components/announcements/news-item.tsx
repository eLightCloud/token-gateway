import {
  ArrowRight,
  Box,
  Code2,
  Megaphone,
  TriangleAlert,
  Tag,
} from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import { normalizeInterfaceLanguage, toIntlLocale } from '@/i18n/languages'
import {
  translatedPublication,
  unreadPublication,
  urgentPublication,
} from '@/lib/platform-news'
import {
  announcementUrl,
  safePublicUrl,
  type Publication,
} from '@/lib/publications'
import { useNotificationStore } from '@/stores/notification-store'

import { preview, readNews } from './news-actions'

export function NewsItem({
  item,
  layout = 'row',
  onRead,
}: {
  item: Publication
  layout?: 'hero' | 'highlight' | 'row' | 'compact'
  onRead: (item: Publication) => void
}) {
  const { t, i18n } = useTranslation()
  const read = useNotificationStore((s) => s.readAnnouncementKeys)
  const notice = useNotificationStore((s) => s.lastReadNotice)
  const unread = unreadPublication(item, read, notice)
  const local = translatedPublication(item, i18n.language)
  const { title: previewTitle, summary } = preview(local)
  const title = previewTitle || t('Announcement Details')
  const cover = safePublicUrl(item.cover)
  const urgent = urgentPublication(item)
  const main = layout === 'hero' || layout === 'highlight'
  const labels = {
    product: t('Product update'),
    model: t('New model'),
    campaign: t('Promotion'),
    maintenance: t('Maintenance notice'),
  }
  const icons = {
    model: Box,
    maintenance: TriangleAlert,
    campaign: Tag,
    product: Code2,
  }
  const category = item.category
  const categoryIcon =
    category && Object.hasOwn(icons, category) ? icons[category] : Megaphone
  const Icon = urgent ? TriangleAlert : categoryIcon
  let priorityLabel = t('Featured')
  if (item.pinned) priorityLabel = t('Pinned')
  if (urgent) priorityLabel = t('Important announcement')
  const label =
    category && Object.hasOwn(labels, category)
      ? labels[category]
      : t('Announcement')
  const [currentYear] = useState(() => new Date().getFullYear())
  const date = item.publishDate ? new Date(item.publishDate) : null
  const href = item.standalone ? undefined : announcementUrl(item)
  const action = safePublicUrl(item.link)
  const original =
    normalizeInterfaceLanguage(i18n.language) === 'en' &&
    /[\u4e00-\u9fff]/.test(local.content || '') &&
    !item.contentEn
  const open = (event: React.MouseEvent) => {
    if (href && (event.ctrlKey || event.metaKey || event.shiftKey)) return
    event.preventDefault()
    onRead(item)
  }
  const detail = href ? (
    <a href={href} onClick={open}>
      {title}
    </a>
  ) : (
    <Button variant='link' onClick={open}>
      {title}
    </Button>
  )
  return (
    <article
      className={`bulletin-item bulletin-${layout}`}
      data-kind={urgent ? 'urgent' : category}
    >
      {layout === 'hero' && (
        <div className='bulletin-art' aria-hidden>
          {cover ? (
            <img
              src={cover}
              alt=''
              referrerPolicy='no-referrer'
              loading='lazy'
            />
          ) : (
            <Icon />
          )}
        </div>
      )}
      {!main && (
        <span className='bulletin-icon'>
          <Icon aria-hidden />
        </span>
      )}
      <div className='bulletin-copy'>
        <div className='bulletin-meta'>
          <strong>
            {main && <Icon aria-hidden />}
            {label}
          </strong>
          {main && (item.featured || item.pinned || urgent) && (
            <b>{priorityLabel}</b>
          )}
          {original && <span lang='zh-CN'>{t('Chinese original')}</span>}
          {date && Number.isFinite(date.getTime()) && (
            <time dateTime={date.toISOString()}>
              {new Intl.DateTimeFormat(toIntlLocale(i18n.language), {
                month: 'short',
                day: 'numeric',
                year: date.getFullYear() === currentYear ? undefined : 'numeric',
              }).format(date)}
            </time>
          )}
          {unread && (
            <span
              role='img'
              className='bulletin-dot'
              aria-label={t('Unread')}
            />
          )}
        </div>
        <h3>{detail}</h3>
        {layout !== 'compact' && summary && <p>{summary}</p>}
      </div>
      <div className='bulletin-actions'>
        {action && local.action && (
          <a
            className='bulletin-action'
            href={action}
            onClick={() => readNews([item])}
          >
            {local.action}
            <ArrowRight aria-hidden />
          </a>
        )}
        {(!action || !local.action || layout === 'hero') &&
          (href ? (
            <a
              className='bulletin-details'
              aria-label={
                layout === 'compact' ? t('Read announcement') : undefined
              }
              href={href}
              onClick={open}
            >
              {t('View details')} <ArrowRight aria-hidden />
            </a>
          ) : (
            <Button variant='link' onClick={open}>
              {t('View details')}
              <ArrowRight />
            </Button>
          ))}
      </div>
    </article>
  )
}
