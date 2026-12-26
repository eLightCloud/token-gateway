import {
  createRootRoute,
  createMemoryHistory,
  createRouter,
  RouterProvider,
} from '@tanstack/react-router'
import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { test, expect, vi } from 'vitest'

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

test.each([
  { height: 500, expectedScroll: 110, action: 'click' },
  { height: 240, expectedScroll: 180, action: 'keyboard' },
  { height: 600, expectedScroll: 30, action: 'click' },
])(
  'opening Operations by $action in a $height px directory reveals the submenu without hiding its trigger behind search',
  async ({ height, expectedScroll, action }) => {
    const user = userEvent.setup()
    const router = createRouter({
      history: createMemoryHistory({ initialEntries: ['/dashboard'] }),
      routeTree: createRootRoute({
        component: () => (
          <nav className='settings-directory'>
            <SidebarProvider embedded>
              <SidebarDirectory
                groups={[
                  {
                    id: 'system-administration',
                    title: 'System',
                    items: [
                      {
                        title: 'Console Content',
                        items: [{ title: 'Dashboard', url: '/dashboard' }],
                      },
                      {
                        title: 'Operations',
                        items: [
                          { title: 'Video enhancement and OSS', url: '/video' },
                          { title: 'System maintenance', url: '/maintenance' },
                        ],
                      },
                    ],
                  },
                ]}
              />
            </SidebarProvider>
          </nav>
        ),
      }),
    })
    await router.load()
    render(<RouterProvider router={router} />)

    const directory = screen.getByRole('navigation')
    const trigger = screen.getByRole('button', { name: 'Operations' })
    const search = screen.getByRole('searchbox').parentElement
    // The directory is already scrolled. The expanded group spans y=200..580
    // below a sticky search bar ending at y=50. jsdom provides no geometry.
    directory.scrollTop = 30
    vi.spyOn(HTMLElement.prototype, 'getBoundingClientRect').mockImplementation(
      function (this: HTMLElement) {
        if (this === directory) return new DOMRect(0, 0, 180, height)
        if (this === search) return new DOMRect(0, 0, 180, 50)
        if (this === trigger) return new DOMRect(0, 200, 180, 34)
        if (this.id && this.id === trigger.getAttribute('aria-controls')) {
          return new DOMRect(0, 234, 180, 346)
        }
        return new DOMRect()
      }
    )

    if (action === 'keyboard') {
      trigger.focus()
      await user.keyboard('{Enter}')
    } else {
      await user.click(trigger)
    }
    expect(trigger).toHaveAttribute('aria-expanded', 'true')
    expect(screen.getByRole('link', { name: 'Dashboard' })).toHaveAttribute(
      'data-active'
    )
    expect(
      screen.getByRole('link', { name: 'System maintenance' })
    ).toBeVisible()
    await new Promise(requestAnimationFrame)
    expect(directory.scrollTop).toBe(expectedScroll)
  }
)
