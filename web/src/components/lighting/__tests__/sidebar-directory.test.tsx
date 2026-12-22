import {
  createRootRoute,
  createMemoryHistory,
  createRouter,
  RouterProvider,
} from '@tanstack/react-router'
import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { test, expect } from 'vitest'

import { SidebarProvider } from '@/components/ui/sidebar'

import { SidebarDirectory } from '../sidebar-directory'

test('settings search finds nested links in closed sections, preserves their destination and clears on Escape', async () => {
  const user = userEvent.setup()
  const router = createRouter({
    history: createMemoryHistory(),
    routeTree: createRootRoute({
      component: () => (
        <SidebarProvider>
          <SidebarDirectory
            groups={[
              {
                id: 'system-administration',
                title: 'System',
                items: [
                  {
                    title: 'Branding',
                    items: [
                      { title: 'Site name', url: '/site' },
                      { title: 'Notice', url: '/notice' },
                    ],
                  },
                ],
              },
            ]}
          />
        </SidebarProvider>
      ),
    }),
  })
  await router.load()
  render(<RouterProvider router={router} />)
  const input = screen.getByRole('searchbox', { name: 'Filter navigation' })
  await user.type(input, 'SITe')
  expect(screen.getByRole('link', { name: 'Site name' })).toHaveAttribute(
    'href',
    '/site'
  )
  expect(screen.queryByText('Notice')).toBeNull()
  await user.type(input, 'z')
  expect(screen.getByRole('status')).toHaveTextContent('No matching pages')
  await user.keyboard('{Escape}')
  expect(input).toHaveValue('')
  expect(input).toHaveFocus()
  expect(screen.getByRole('button', { name: /Branding/ })).toHaveAttribute(
    'aria-expanded',
    'false'
  )
})

test.each([true, false])(
  'task routes retain a single active log entry with common logs enabled=%s',
  async (enabled) => {
    const links = [{ title: 'Task Logs', url: '/usage-logs/task' }]
    if (enabled) {
      links.unshift({ title: 'Usage Logs', url: '/usage-logs/common' })
    }
    const router = createRouter({
      history: createMemoryHistory({ initialEntries: ['/usage-logs/task'] }),
      routeTree: createRootRoute({
        component: () => (
          <SidebarProvider>
            <SidebarDirectory
              groups={[{ id: 'usage', title: 'Usage', items: links }]}
            />
          </SidebarProvider>
        ),
      }),
    })
    await router.load()
    render(<RouterProvider router={router} />)
    const entry = screen.getByRole('link', { name: 'Usage Logs' })
    expect(entry).toHaveAttribute(
      'href',
      enabled ? '/usage-logs/common' : '/usage-logs/task'
    )
    expect(entry).toHaveAttribute('data-active')
  }
)

test.each([
  {
    currentPath: '/admin/organizations/42',
    url: '/admin/organizations',
    title: 'Organizations',
    label: 'Organization management',
    active: true,
  },
  {
    currentPath: '/reseller/agents/7',
    url: '/reseller/agents',
    title: 'Resellers',
    label: 'Reseller administration',
    active: true,
  },
  {
    currentPath: '/admin/organizations-archive',
    url: '/admin/organizations',
    title: 'Organizations',
    label: 'Organization management',
    active: false,
  },
])(
  'detail navigation at $currentPath has active=$active',
  async ({ currentPath, url, title, label, active }) => {
    const router = createRouter({
      history: createMemoryHistory({ initialEntries: [currentPath] }),
      routeTree: createRootRoute({
        component: () => (
          <SidebarProvider>
            <SidebarDirectory
              groups={[
                {
                  id: 'admin',
                  title: 'Admin',
                  items: [{ title, url, activeDescendants: true }],
                },
              ]}
            />
          </SidebarProvider>
        ),
      }),
    })
    await router.load()
    render(<RouterProvider router={router} />)
    const entry = screen.getByRole('link', { name: label })
    if (active) expect(entry).toHaveAttribute('data-active')
    else expect(entry).not.toHaveAttribute('data-active')
  }
)
