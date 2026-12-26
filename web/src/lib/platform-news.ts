import { normalizeInterfaceLanguage } from '@/i18n/languages'

import { getAnnouncementKey, type Publication } from './publications'

export type PublicationCopy = {
  titleEn?: string
  summaryEn?: string
  contentEn?: string
  extraEn?: string
  actionEn?: string
  modelId?: string
}

export function translatedPublication(item: Publication, language: string) {
  if (normalizeInterfaceLanguage(language) !== 'en') return item
  const text = (value: unknown) =>
    typeof value === 'string' ? value.trim() : ''
  const body = text(item.contentEn)
  return {
    ...item,
    title: text(item.titleEn) || (!body ? item.title : undefined),
    summary: text(item.summaryEn) || (!body ? item.summary : undefined),
    content: body || item.content,
    extra: text(item.extraEn) || item.extra,
    action: text(item.actionEn) || item.action,
  }
}

export function urgentPublication(item: Publication) {
  return Boolean(item.popup || item.type === 'error' || item.type === 'warning')
}
export function importantPublication(item: Publication) {
  return Boolean(urgentPublication(item) || item.featured || item.pinned)
}

export function currentPublication(item: Publication, now = Date.now()) {
  return (
    importantPublication(item) ||
    !item.publishDate ||
    now - new Date(item.publishDate).getTime() < 7 * 86400000
  )
}

export function orderedPublications(items: Publication[]) {
  const priority = (item: Publication) =>
    Number(urgentPublication(item)) * 4 +
    Number(!!item.pinned) * 2 +
    Number(!!item.featured)
  return [...items].sort(
    (a, b) =>
      priority(b) - priority(a) ||
      new Date(b.publishDate || 0).getTime() -
        new Date(a.publishDate || 0).getTime()
  )
}

export function noticeFeed(items: Publication[], notice: string) {
  const message = typeof notice === 'string' ? notice.trim() : ''
  const feed = orderedPublications(items)
  if (!message || items.some((item) => item.content?.trim() === message)) {
    return feed
  }
  const position = feed.findIndex((item) => !importantPublication(item))
  feed.splice(position < 0 ? feed.length : position, 0, {
    content: message,
    standalone: true,
  })
  return feed
}

export function unreadPublication(
  item: Publication,
  read: string[],
  lastNotice: string
) {
  if (item.standalone) return item.content !== lastNotice
  return currentPublication(item) && !read.includes(getAnnouncementKey(item))
}
