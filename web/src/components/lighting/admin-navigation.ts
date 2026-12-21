import type { TFunction } from 'i18next'

import type { NavGroup } from '@/components/layout/types'

// Never manufacture a link here. The upstream sidebar has already applied
// module visibility, organization membership, badges and role restrictions.
export function adminNavigation(groups: NavGroup[], t: TFunction): NavGroup[] {
  const api: NavGroup = {
    id: 'lighting-api',
    title: t('API services'),
    items: [],
  }
  const monitoring: NavGroup = {
    id: 'lighting-monitoring',
    title: t('Monitoring and analytics'),
    items: [],
  }
  const business: NavGroup = {
    id: 'lighting-business',
    title: t('Organizations and billing'),
    items: [],
  }
  const governance: NavGroup = {
    id: 'lighting-governance',
    title: t('Platform governance'),
    items: [],
  }
  const tools: NavGroup = {
    id: 'lighting-tools',
    title: t('Developer tools'),
    items: [],
  }
  const personal: NavGroup[] = []
  const remaining: NavGroup[] = []
  const workspace: NavGroup[] = []
  for (const group of groups) {
    switch (group.id) {
      case 'workspace':
        workspace.push(group)
        break
      case 'developer':
        for (const item of group.items) {
          if (item.url === '/playground' && workspace[0]) {
            workspace[0] = {
              ...workspace[0],
              items: [...workspace[0].items, item],
            }
          } else if (item.url === '/keys') api.items.push(item)
          else tools.items.push(item)
        }
        break
      case 'usage':
        for (const item of group.items) {
          if (item.url === '/wallet') business.items.push(item)
          else monitoring.items.push(item)
        }
        break
      case 'organization':
        business.items.unshift(...group.items)
        break
      case 'personal':
        personal.push(group)
        break
      case 'admin': {
        const unknown: NavGroup['items'] = []
        for (const item of group.items) {
          switch (item.url) {
            case '/models/metadata':
              api.items.push({
                ...item,
                activeUrls: [
                  ...(item.activeUrls ?? []),
                  '/models/vendors',
                  '/models/deployments',
                ],
              })
              break
            case '/channels':
              api.items.push(item)
              break
            case '/admin/organizations':
            case '/reconciliation':
            case '/subscriptions':
            case '/redemption-codes':
              business.items.push(item)
              break
            case '/users':
              governance.items.unshift(item)
              break
            case '/reseller/agents':
            case '/task-plugins':
            case '/request-processing':
            case '/system-info':
            case '/system-settings/site':
              governance.items.push(item)
              break
            default:
              unknown.push(item)
          }
        }
        if (unknown.length) remaining.push({ ...group, items: unknown })
        break
      }
      default:
        remaining.push(group)
    }
  }
  const order = [
    '/keys',
    '/models/metadata',
    '/channels',
    '/admin/organizations',
    '/organization/usage',
    '/organization/invoice',
    '/reconciliation',
    '/wallet',
  ]
  const rank = new Map(order.map((url, index) => [url, index]))
  for (const group of [api, business]) {
    group.items.sort(
      (a, b) =>
        (rank.get(a.url || '') ?? order.length) -
        (rank.get(b.url || '') ?? order.length)
    )
  }
  return [
    ...workspace,
    api,
    monitoring,
    business,
    governance,
    tools,
    ...remaining,
    ...personal,
  ].filter((group) => group.items.length > 0)
}
