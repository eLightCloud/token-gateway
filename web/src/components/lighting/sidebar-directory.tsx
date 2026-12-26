import { useLocation } from '@tanstack/react-router'
import {
  Search,
  Layers,
  Server,
  ShieldCheck,
  ChartNoAxesCombined,
  LayoutDashboard,
  Play,
  FileText,
  Wallet,
  Users,
} from 'lucide-react'
import { useLayoutEffect, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { NavGroup } from '@/components/layout/components/nav-group'
import type { NavGroup as Group } from '@/components/layout/types'
import { SidebarInput, useSidebar } from '@/components/ui/sidebar'

import { consoleLabel } from './console-labels'
import { revealSettingsSubmenu } from './settings-menu-scroll'

// Use the prototype glyphs for known routes without changing the upstream registry.
const icons = new Map([
  ['/dashboard/overview', LayoutDashboard],
  ['/dashboard/models', ChartNoAxesCombined],
  ['/playground', Play],
  ['/models/metadata', Layers],
  ['/channels', Server],
  ['/usage-logs/common', FileText],
  ['/usage-logs/audit', ShieldCheck],
  ['/reconciliation', Wallet],
  ['/users', Users],
])

// In-place filtering is useful for long admin menus and nested settings.
// Keep the real links (including role and badge metadata) and render them
// through NavGroup so selecting a result also closes the mobile sidebar.
function filterGroups(groups: Group[], query: string): Group[] {
  const term = query.trim().toLowerCase()
  if (!term) return groups
  const matches = (title: string) => title.toLowerCase().includes(term)
  const result: Group[] = []
  for (const group of groups) {
    const items: Group['items'] = []
    for (const item of group.items) {
      if (item.items) {
        const links = matches(item.title)
          ? item.items
          : item.items.filter((child) => matches(child.title))
        if (links.length) {
          result.push({
            id: item.items[0]?.url,
            title: item.title,
            items: links,
          })
        }
      } else if (matches(group.title) || matches(item.title)) items.push(item)
    }
    if (items.length) result.push({ ...group, items })
  }
  return result
}

export function SidebarDirectory(props: { groups: Group[] }) {
  const { t } = useTranslation()
  const { isMobile, state } = useSidebar()
  const path = useLocation({ select: (l) => l.pathname })
  const [query, setQuery] = useState('')
  const searchable =
    (isMobile || state !== 'collapsed') &&
    props.groups.some((group) => group.id === 'system-administration')
  // The combined usage view exposes the configured task tabs. Keep the
  // task link when the common log module is disabled, and leave the
  // original groups intact for the command menu.
  const hasCommon = props.groups.some((group) =>
    group.items.some((item) => item.url === '/usage-logs/common')
  )
  const visible = searchable
    ? filterGroups(props.groups, query)
    : props.groups.map((group) => ({
        ...group,
        items: group.items
          .filter((item) => !hasCommon || item.url !== '/usage-logs/task')
          .map((item) => {
            if (
              item.url === '/usage-logs/common' &&
              (path === '/usage-logs/task' || path === '/usage-logs/drawing')
            ) {
              return { ...item, activeUrls: [...(item.activeUrls ?? []), path] }
            }
            if (
              item.url === '/system-settings/site' &&
              path.startsWith('/system-settings/')
            ) {
              return { ...item, activeUrls: [...(item.activeUrls ?? []), path] }
            }
            const title = item.url && consoleLabel(item.url, t)
            const icon = item.url && icons.get(item.url)
            return title || icon
              ? { ...item, title: title || item.title, icon: icon || item.icon }
              : item
          }),
      }))
  // Organization links can arrive after the active platform link is mounted.
  const itemCount = visible.reduce(
    (total, group) => total + group.items.length,
    0
  )
  const directory = useRef<HTMLDivElement>(null)
  useLayoutEffect(() => {
    const current =
      directory.current?.querySelector<HTMLElement>('a[data-active]')
    if (current && !query) current.scrollIntoView?.({ block: 'nearest' })
  }, [query, state, isMobile, path, itemCount])
  return (
    <div
      className='flex flex-col'
      ref={directory}
      onClickCapture={searchable ? revealSettingsSubmenu : undefined}
    >
      {searchable && (
        <div className='lighting-menu-search'>
          <Search aria-hidden />
          <SidebarInput
            type='search'
            value={query}
            placeholder={t('Filter navigation')}
            aria-label={t('Filter navigation')}
            onChange={(event) => setQuery(event.target.value)}
            onKeyDown={(event) => {
              if (event.key === 'Escape' && query) {
                event.preventDefault()
                event.stopPropagation()
                setQuery('')
              }
            }}
          />
        </div>
      )}
      {visible.length === 0 && searchable && (
        <p role='status' className='text-muted-foreground px-4 py-2 text-sm'>
          {t('No matching pages')}
        </p>
      )}
      {visible.map((group) => (
        <NavGroup key={group.id || group.title} {...group} />
      ))}
    </div>
  )
}
