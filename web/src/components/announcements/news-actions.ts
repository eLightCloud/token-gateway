import { getPreviewText } from '@/features/dashboard/lib/text'
import { getAnnouncementKey, type Publication } from '@/lib/publications'
import { useNotificationStore } from '@/stores/notification-store'

export function readNews(items: Publication[]) {
  const store = useNotificationStore.getState()
  const notice = items.find((item) => item.standalone)
  if (notice?.content) store.markNoticeRead(notice.content)
  store.markAnnouncementsRead(
    items.filter((item) => !item.standalone).map(getAnnouncementKey)
  )
}

export function preview(item: Publication) {
  const [first, ...more] = (item.content || '').trim().split('\n')
  const title = item.title || getPreviewText(first, 76) || item.summary
  const summary =
    item.summary ||
    getPreviewText(
      item.title ? item.content || '' : more.join(' ') || item.extra || '',
      120
    )
  return { title, summary: title !== summary ? summary : '' }
}
