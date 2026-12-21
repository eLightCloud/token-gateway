import type { TFunction } from 'i18next'

import type { NavGroup } from '@/components/layout/types'

import { adminNavigation } from './admin-navigation'

// Adapt only visible root entries. Leave nested workspaces, reseller menus,
// future groups and unknown links in their upstream order.
export function consoleNavigation(
  groups: NavGroup[],
  t: TFunction
): NavGroup[] {
  const workspace: NavGroup = {
    id: 'workspace',
    title: t('Workspace'),
    items: [],
  }
  const developer: NavGroup = {
    id: 'developer',
    title: t('Developer tools'),
    items: [],
  }
  const usage: NavGroup = {
    id: 'usage',
    title: t('Usage and billing'),
    items: [],
  }
  const remaining: NavGroup[] = []
  for (const group of groups) {
    if (
      group.id !== 'general' &&
      group.id !== 'chat' &&
      group.id !== 'personal'
    ) {
      remaining.push(group)
      continue
    }
    const rest: NavGroup['items'] = []
    for (const item of group.items) {
      switch (item.url) {
        case '/dashboard/overview':
          workspace.items.push(item)
          break
        case '/dashboard/models':
          usage.items.unshift({
            ...item,
            title: t('Usage analytics'),
            activeUrls: [
              ...(item.activeUrls ?? []),
              '/dashboard/flow',
              '/dashboard/users',
            ],
          })
          break
        case '/keys':
          developer.items.unshift(item)
          break
        case '/seedance-assets':
        case '/playground':
          developer.items.push(item)
          break
        case '/usage-logs/common':
        case '/usage-logs/audit':
        case '/usage-logs/task':
        case '/wallet':
          usage.items.push(item)
          break
        default:
          if (item.type === 'chat-presets') developer.items.push(item)
          else rest.push(item)
      }
    }
    if (rest.length) remaining.push({ ...group, items: rest })
  }
  const visible = [workspace, developer, usage, ...remaining].filter(
    (group) => group.items.length > 0
  )
  return visible.some((group) => group.id === 'admin')
    ? adminNavigation(visible, t)
    : visible
}
