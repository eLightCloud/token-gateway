import { readFileSync } from 'node:fs'

import {
  createRootRoute,
  createMemoryHistory,
  createRouter,
  RouterProvider,
} from '@tanstack/react-router'
import { render, screen, within } from '@testing-library/react'
import type { ReactNode } from 'react'
import { test, expect, vi } from 'vitest'

import { SectionPageLayout } from '@/components/layout/components/section-page-layout'
import { SidebarInset } from '@/components/ui/sidebar'

import { BusinessPageScope } from '../business-page'
import { ConsoleHeader } from '../console-frame'

vi.mock('@/components/layout/components/app-header', () => ({
  AppHeader: (props: { leftContent: ReactNode }) => (
    <header>{props.leftContent}</header>
  ),
}))
vi.mock('@/hooks/use-sidebar-view', () => ({
  useSidebarView: () => ({ navGroups: [] }),
}))
vi.mock('@/hooks/use-system-config', () => ({
  useSystemConfig: () => ({ systemName: 'Lighting' }),
}))

test('console shows the page heading and instructions once in the top bar and keeps actions in main', async () => {
  const router = createRouter({
    history: createMemoryHistory({ initialEntries: ['/reseller/agents'] }),
    routeTree: createRootRoute({
      component: () => (
        <ConsoleHeader>
          <BusinessPageScope>
            <SectionPageLayout>
              <SectionPageLayout.Title>
                Reseller administration
              </SectionPageLayout.Title>
              <SectionPageLayout.Actions>Manage</SectionPageLayout.Actions>
              <SectionPageLayout.Content>List</SectionPageLayout.Content>
            </SectionPageLayout>
          </BusinessPageScope>
        </ConsoleHeader>
      ),
    }),
  })
  await router.load()
  render(
    <>
      <style>{readFileSync('src/styles/lighting/frame.css', 'utf8')}</style>
      <RouterProvider router={router} />
    </>
  )
  const header = screen.getByRole('banner')
  const title = 'Reseller administration'
  expect(header).toContainElement(screen.getByRole('heading', { name: title }))
  expect(within(header).queryByRole('link', { name: title })).toBeNull()
  expect(header).toContainElement(screen.getByText(/Check reseller activation/))
  expect(
    within(header).getByRole('link', { name: /Lighting/ })
  ).toHaveAttribute('href', '/dashboard')
  expect(screen.getByRole('main')).toHaveTextContent(/^ManageList$/)
})

test('system settings use the full content width on wide screens', () => {
  const style = document.createElement('style')
  style.textContent = readFileSync('src/styles/lighting/business.css', 'utf8')
  document.head.append(style)
  try {
    render(
      <main className='lighting-section' data-area='settings'>
        <div data-slot='section-content' style={{ width: '1536px' }}>
          <div className='settings-workspace'>Settings</div>
        </div>
      </main>
    )
    const workspace = screen.getByText('Settings')
    expect(getComputedStyle(workspace).maxWidth).toBe('100%')
  } finally {
    style.remove()
  }
})

test.each([
  ['/models/vendors', 'Manage providers', 'models'],
  ['/models/deployments', 'Check deployment progress', 'models'],
  ['/models/metadata', 'Review catalog visibility', 'models'],
  ['/users', 'Manage platform accounts', 'users'],
  ['/users?pricingUserId=5', null, 'default'],
  ['/models/new-upstream-tool', null, 'default'],
  ['/profile', null, 'account'],
  ['/admin/organizations', 'Manage organizations', 'organization'],
  ['/reseller/agents/7', null, 'partners'],
  ['/reseller/customers/8', null, 'partners'],
  ['/reseller/observe/overview', null, 'analytics'],
])(
  'page instructions and Lighting scope match the current screen at %s',
  async (path, expected, area) => {
    const router = createRouter({
      history: createMemoryHistory({ initialEntries: [path] }),
      routeTree: createRootRoute({
        component: () => (
          <BusinessPageScope>
            <SectionPageLayout fixedContent>
              <SectionPageLayout.Title>Directory</SectionPageLayout.Title>
              <SectionPageLayout.Actions>Manage</SectionPageLayout.Actions>
              <SectionPageLayout.Content>Content</SectionPageLayout.Content>
            </SectionPageLayout>
          </BusinessPageScope>
        ),
      }),
    })
    await router.load()
    render(<RouterProvider router={router} />)
    expect(
      screen.getByRole('heading', { name: 'Directory', level: 1 })
    ).toBeVisible()
    expect(screen.getByText('Manage')).toBeVisible()
    expect(screen.getByRole('main')).toHaveAttribute('data-area', area)
    if (expected) expect(screen.getByText(new RegExp(expected))).toBeVisible()
    else {
      expect(screen.getByRole('main')).toHaveTextContent(
        /^DirectoryManageContent$/
      )
    }
  }
)

test('sidebar inset and section expose exactly one main landmark', () => {
  const { container } = render(
    <SidebarInset>
      <SectionPageLayout>
        <SectionPageLayout.Title>Directory</SectionPageLayout.Title>
        <SectionPageLayout.Content>Content</SectionPageLayout.Content>
      </SectionPageLayout>
    </SidebarInset>
  )

  expect(container.querySelectorAll('main')).toHaveLength(1)
  expect(screen.getByRole('main')).toHaveClass('lighting-section')
})
