import {
  createRootRoute,
  createMemoryHistory,
  createRouter,
  RouterProvider,
} from '@tanstack/react-router'
import { render, screen } from '@testing-library/react'
import { test, expect } from 'vitest'

import { SectionPageLayout } from '@/components/layout/components/section-page-layout'
import { SidebarInset } from '@/components/ui/sidebar'

import { BusinessPageScope } from '../business-page'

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
