import type { PublicationCopy } from './platform-news'

export const categories = [
  'product',
  'model',
  'campaign',
  'maintenance',
] as const

export type Publication = PublicationCopy & {
  standalone?: boolean
  id?: number | string
  content?: string
  extra?: string
  type?: string
  publishDate?: string | Date
  title?: string
  summary?: string
  category?: (typeof categories)[number]
  action?: string
  link?: string
  cover?: string
  expiresAt?: string
  featured?: boolean
  popup?: boolean
  pinned?: boolean
}

export function safePublicUrl(value?: string) {
  if (typeof value !== 'string' || !value || /[\s\\]/.test(value)) return ''
  if (/^\/(?!\/)/.test(value)) return value
  if (!value.startsWith('https://')) return ''
  try {
    const url = new URL(value)
    return url.username || url.password ? '' : url.href
  } catch {
    return ''
  }
}

export function activePublications(
  status?: Record<string, unknown> | null,
  now = Date.now()
): Publication[] {
  if (!status?.announcements_enabled || !Array.isArray(status.announcements)) {
    return []
  }
  return status.announcements.filter(
    (item: Publication) =>
      typeof item?.content === 'string' &&
      item.content.trim() &&
      !item.standalone &&
      (!item.category || categories.includes(item.category)) &&
      [item.title, item.extra, item.summary, item.action, item.link].every(
        (value) => value == null || typeof value === 'string'
      ) &&
      (!item.publishDate || new Date(item.publishDate).getTime() <= now) &&
      (!item.expiresAt || now < Date.parse(item.expiresAt))
  )
}

export function announcementUrl(item: Publication) {
  return `/announcements/${encodeURIComponent(getAnnouncementKey(item))}`
}

export function isNewPublication(item: Publication) {
  return (
    !!item.publishDate &&
    Date.now() - new Date(item.publishDate).getTime() < 72 * 3600000
  )
}
function hashString(input: string): string {
  let hash = 0
  if (!input) return '0'

  for (let i = 0; i < input.length; i += 1) {
    const chr = input.charCodeAt(i)
    hash = (hash << 5) - hash + chr
    hash |= 0
  }

  return hash.toString(36)
}

/**
 * Generate a unique key for an announcement
 * Prefer backend id, fall back to a content hash so edits register
 */
export function getAnnouncementKey(item: Publication): string {
  if (!item) return ''

  if (item.id !== undefined && item.id !== null) {
    return `id:${item.id}`
  }

  const fingerprint = JSON.stringify({
    publishDate: item?.publishDate || '',
    content: (item?.content || '').trim(),
    extra: (item?.extra || '').trim(),
    type: item?.type || '',
    title: (item?.title || '').trim(),
    link: (item?.link || '').trim(),
  })
  return `hash:${hashString(fingerprint)}`
}
export function homeContact(value: unknown) {
  const data = value as { telegram?: string; email?: string } | undefined
  const telegram =
    data?.telegram && /^[A-Za-z0-9_]{1,32}$/.test(data.telegram)
      ? data.telegram
      : ''
  const email =
    data?.email && /^[a-z0-9._+-]+@[a-z0-9.-]+$/i.test(data.email)
      ? data.email
      : ''
  return telegram || email ? { telegram, email } : null
}
