import {
  createRootRoute,
  createMemoryHistory,
  createRouter,
  RouterProvider,
} from '@tanstack/react-router'
import { render, screen } from '@testing-library/react'
import { test, expect } from 'vitest'

import { SectionPageLayout } from '@/components/layout/components/section-page-layout'

import { BusinessPageScope } from '../business-page'

test.each([
  ['/models/vendors', 'Manage providers'],
  ['/models/deployments', 'Check deployment progress'],
  ['/models/metadata', 'Review catalog visibility'],
  ['/users', 'Manage platform accounts'],
  ['/users?pricingUserId=5', null],
  ['/models/new-upstream-tool', null],
])(
  'page instructions match the current screen at %s without altering the heading or action',
  async (path, expected) => {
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
    if (expected) expect(screen.getByText(new RegExp(expected))).toBeVisible()
    else {
      expect(screen.getByRole('main')).toHaveTextContent(
        /^DirectoryManageContent$/
      )
    }
  }
)
