import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import {
  createMemoryHistory,
  createRootRoute,
  createRouter,
  RouterProvider,
} from '@tanstack/react-router'
import { render, screen, within } from '@testing-library/react'
import { expect, test } from 'vitest'

import { HomeFooter } from '@/features/home/components/home-footer'
import { resolveSystemLogo } from '@/lib/branding'
import { DEFAULT_FAVICON, DEFAULT_LOGO } from '@/lib/constants'
import { resolveFaviconUrl } from '@/lib/dom-utils'
import { STATUS_QUERY_KEY } from '@/lib/status-query'

import { Brand } from '../brand'

test('homepage and console display the same mark beside the name', () => {
  const { rerender } = render(<Brand name='Lighting' />)
  expect(screen.getByRole('presentation')).toHaveAttribute('src', DEFAULT_LOGO)

  rerender(<Brand name='Lighting' logo={DEFAULT_LOGO} console />)
  expect(screen.getByRole('presentation')).toHaveAttribute('src', DEFAULT_LOGO)
})

test('homepage footer pairs the site name with the default mark', async () => {
  const client = new QueryClient()
  client.setQueryData(STATUS_QUERY_KEY, { system_name: 'Example' })
  const router = createRouter({
    history: createMemoryHistory(),
    routeTree: createRootRoute({ component: HomeFooter }),
  })
  await router.load()
  render(
    <QueryClientProvider client={client}>
      <RouterProvider router={router} />
    </QueryClientProvider>
  )

  const home = screen.getByRole('link', { name: /Example/ })
  expect(home).toHaveAttribute('href', '/')
  expect(within(home).getByRole('presentation')).toHaveAttribute(
    'src',
    DEFAULT_LOGO
  )
})

test.each([
  '/logo.png',
  '/lighting-logo.png',
  '/lighting-logo-a.png',
  '/lighting-logo-b.png',
  '/lighting-mark.png?v=old',
  '/lighting-favicon.png?v=20260715-1',
])('cached %s resolves to the current logo and tab icon', (url) => {
  expect(resolveSystemLogo(url)).toBe(DEFAULT_LOGO)
  expect(resolveFaviconUrl(url, '/dashboard')).toBe(DEFAULT_FAVICON)
})

test('a configured logo remains available outside the default homepage', () => {
  const logo = 'https://example.com/assets/company.svg'
  render(<Brand name='Company' logo={resolveSystemLogo(logo)} />)
  expect(screen.getByRole('presentation')).toHaveAttribute('src', logo)
  expect(resolveFaviconUrl(logo, '/dashboard')).toBe(logo)
  expect(resolveFaviconUrl(logo, '/')).toBe(DEFAULT_FAVICON)
})
