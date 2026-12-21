import i18next from 'i18next'
import { expect, test } from 'vitest'

import { consoleNavigation } from '../navigation'

test('groups only visible routes and preserves new upstream entries and badge metadata', () => {
  const future = { title: 'Future', url: '/future', badge: '2' }
  const tools = { id: 'tools', title: 'Tools', items: [future] }
  const result = consoleNavigation(
    [
      {
        id: 'chat',
        title: 'Chat',
        items: [{ title: 'Playground', url: '/playground' }],
      },
      {
        id: 'general',
        title: 'General',
        items: [
          { title: 'Overview', url: '/dashboard/overview' },
          { title: 'Keys', url: '/keys' },
          future,
        ],
      },
      {
        id: 'personal',
        title: 'Personal',
        items: [{ title: 'Wallet', url: '/wallet' }],
      },
      tools,
    ],
    i18next.t
  )
  expect(result.map((g) => [g.title, g.items.map((item) => item.url)])).toEqual(
    [
      ['Workspace', ['/dashboard/overview']],
      ['Developer tools', ['/keys', '/playground']],
      ['Usage and billing', ['/wallet']],
      ['General', ['/future']],
      ['Tools', ['/future']],
    ]
  )
  expect(result[3].items[0]).toEqual(future)
  expect(result[4]).toEqual(tools)
})
test('does not add missing modules to an agent workspace', () => {
  const agent = [
    {
      id: 'reseller',
      title: 'Agency',
      items: [{ title: 'Customers', url: '/reseller/customers' }],
    },
  ]
  expect(consoleNavigation(agent, i18next.t)).toEqual(agent)
})

test('admin entries follow the console work areas without restoring hidden links', () => {
  const settings = {
    title: 'Settings',
    url: '/system-settings/site',
    requiredRole: 100,
    badge: '3',
  }
  const result = consoleNavigation(
    [
      {
        id: 'general',
        title: 'General',
        items: [{ title: 'Audit', url: '/usage-logs/audit' }],
      },
      {
        id: 'admin',
        title: 'Admin',
        items: [
          { title: 'Users', url: '/users' },
          { title: 'Channels', url: '/channels' },
          { title: 'Organizations', url: '/admin/organizations' },
          settings,
          { title: 'New admin tool', url: '/future-admin' },
        ],
      },
    ],
    i18next.t
  )
  expect(
    result.map((group) => [group.title, group.items.map((item) => item.url)])
  ).toEqual([
    ['API services', ['/channels']],
    ['Monitoring and analytics', ['/usage-logs/audit']],
    ['Organizations and billing', ['/admin/organizations']],
    ['Platform governance', ['/users', '/system-settings/site']],
    ['Admin', ['/future-admin']],
  ])
  expect(result[3].items[1]).toEqual(settings)
})
