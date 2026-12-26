import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import {
  createMemoryHistory,
  createRootRoute,
  createRouter,
  RouterProvider,
} from '@tanstack/react-router'
import {
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { test, expect } from 'vitest'

import { activePublications } from '@/lib/publications'
import { STATUS_QUERY_KEY } from '@/lib/status-query'
import { useNotificationStore } from '@/stores/notification-store'

import { EnterpriseHome } from '../components/enterprise-home'
import { EnterpriseHero } from '../components/enterprise/enterprise-hero'
import { Reminder, Banner, Updates } from '../components/portal/updates'

test.each([
  { signedIn: false, registration: true, privateSite: false, to: '/sign-up' },
  { signedIn: false, registration: false, privateSite: false, to: '/sign-in' },
  { signedIn: false, registration: true, privateSite: true, to: '/sign-in' },
  { signedIn: true, registration: false, privateSite: false, to: '/dashboard' },
])(
  'homepage directs users to $to with registration=$registration and self-use=$privateSite',
  async (scenario) => {
    const client = new QueryClient()
    client.setQueryData(STATUS_QUERY_KEY, {
      register_enabled: scenario.registration,
      self_use_mode_enabled: scenario.privateSite,
      HeaderNavModules: JSON.stringify({
        pricing: { enabled: !scenario.privateSite },
      }),
    })
    const router = createRouter({
      routeTree: createRootRoute({
        component: () => <EnterpriseHero isAuthenticated={scenario.signedIn} />,
      }),
      history: createMemoryHistory(),
    })
    await router.load()
    render(
      <QueryClientProvider client={client}>
        <RouterProvider router={router} />
      </QueryClientProvider>
    )
    expect(
      screen.getByRole('link', {
        name: /Start building|Open console|Sign in to console/,
      })
    ).toHaveAttribute('href', scenario.to)
    expect(
      screen.getByRole('link', { name: 'View integration steps' })
    ).toHaveAttribute('href', '#quickstart')
  }
)

test('homepage presents real employee tools and the complete integration lifecycle', async () => {
  const client = new QueryClient()
  client.setQueryData(STATUS_QUERY_KEY, {
    server_address: 'https://gateway.example.com',
    register_enabled: false,
    self_use_mode_enabled: true,
  })
  const router = createRouter({
    routeTree: createRootRoute({
      component: () => <EnterpriseHome isAuthenticated={false} />,
    }),
    history: createMemoryHistory(),
  })
  await router.load()
  render(
    <QueryClientProvider client={client}>
      <RouterProvider router={router} />
    </QueryClientProvider>
  )

  for (const tool of [
    'WorkBuddy',
    'DSH',
    'ZCode',
    'Claude Code',
    'Codex',
    'Qoder',
    'CC Switch',
  ]) {
    expect(screen.getAllByText(new RegExp(tool)).length).toBeGreaterThan(0)
  }
  expect(
    screen.getByRole('heading', {
      name: 'From the model list to your first reply',
    })
  ).toBeVisible()
  expect(
    screen.getByRole('heading', {
      name: 'Who gets the budget and where does it go?',
    })
  ).toBeVisible()
  expect(
    screen.getByRole('heading', {
      name: 'Trace request latency and cost',
    })
  ).toBeVisible()
  expect(screen.getByText('https://gateway.example.com/v1')).toBeVisible()
  expect(
    screen.getByRole('button', { name: 'Copy OpenAI Base URL' })
  ).toBeEnabled()
  expect(screen.getByText('Download template').closest('a')).toHaveAttribute(
    'download',
    'lighting-codex.example.toml'
  )
})

test('a featured announcement appears once and keeps its detail link alongside the main action', () => {
  render(
    <Updates
      items={[
        {
          id: 31,
          featured: true,
          title: 'New coding guide',
          content: 'Learn how to configure your tools.',
          action: 'Open the guide',
          link: '/guide',
        },
        { id: 32, title: 'Service update', content: 'Scheduled maintenance' },
      ]}
    />
  )
  expect(screen.getByText('New coding guide')).toBeVisible()
  expect(screen.getByRole('link', { name: /Open the guide/ })).toHaveAttribute(
    'href',
    '/guide'
  )
  expect(screen.getByRole('link', { name: /^View details/ })).toHaveAttribute(
    'href',
    '/announcements/id%3A31'
  )
  expect(screen.getByRole('link', { name: /Service update/ })).toHaveAttribute(
    'href',
    '/announcements/id%3A32'
  )
})

test('a legacy announcement uses its first line once and keeps its detail link', () => {
  render(<Banner item={{ id: 42, content: 'Pricing update\n\nNew rates' }} />)
  const banner = screen.getByRole('link', { name: /Pricing update/ })
  expect(banner).toHaveAttribute('href', '/announcements/id%3A42')
  expect(banner.textContent?.match(/Pricing update/g)).toHaveLength(1)
  expect(screen.getByText('Pricing update')).toBeVisible()
})

test('an ordinary announcement is visible in the top banner without requiring a click', () => {
  render(
    <Banner
      item={{
        id: 30,
        title: 'Gateway maintenance',
        summary: 'Maintenance starts at midnight.',
        content: 'Full maintenance schedule',
      }}
    />
  )
  const banner = screen.getByRole('link', { name: /Gateway maintenance/ })
  expect(banner).toHaveAttribute('href', '/announcements/id%3A30')
  expect(banner).toHaveTextContent('Maintenance starts at midnight.')
  expect(banner).toHaveTextContent('View details')
})

test('tool setup and test commands share the model without injecting shell code', async () => {
  const client = new QueryClient()
  client.setQueryData(STATUS_QUERY_KEY, {
    server_address: 'https://gateway.example.com',
  })
  const router = createRouter({
    routeTree: createRootRoute({ component: EnterpriseHome }),
    history: createMemoryHistory(),
  })
  await router.load()
  const { container } = render(
    <QueryClientProvider client={client}>
      <RouterProvider router={router} />
    </QueryClientProvider>
  )
  const user = userEvent.setup()
  expect(screen.getByText(/output\[\].*output_text.*\.text/)).toBeVisible()
  await user.click(screen.getByRole('button', { name: 'Qoder' }))
  expect(screen.getByText('Connect a custom model in Qoder')).toBeVisible()
  const field = screen.getByLabelText('Model ID for this protocol')
  fireEvent.change(field, { target: { value: 'custom-1' } })
  expect(container.querySelector('#guide pre')).toHaveTextContent('custom-1')
  await user.click(screen.getByRole('button', { name: 'Python 3' }))
  expect(container.querySelector('#test pre')).toHaveTextContent(
    'json.dumps(body).encode()'
  )
  expect(container.querySelector('#test pre')).toHaveTextContent(
    'https://gateway.example.com/v1/chat/completions'
  )
  expect(screen.getByRole('link', { name: 'Usage Logs' })).toHaveAttribute(
    'href',
    '/usage-logs'
  )
  expect(screen.getByRole('link', { name: 'Personal wallet' })).toHaveAttribute(
    'href',
    '/wallet'
  )
  expect(container.querySelector('#test')).toHaveTextContent('/api/usage/cost/')
  expect(container.querySelector('#test')).toHaveTextContent(
    '/api/billing/self/balance'
  )
  expect(screen.getByText(/read -rs LIGHTING_BALANCE_PAT/)).toHaveTextContent(
    '-H @- "https://gateway.example.com/api/billing/self/balance"'
  )
  expect(screen.getByText(/Read-Host "PAT"/)).toHaveTextContent(
    "Invoke-RestMethod -Uri 'https://gateway.example.com/api/billing/self/balance'"
  )
  expect(screen.getByText(/Invoke-RestMethod .*usage\/cost/)).toHaveTextContent(
    '$env:LIGHTING_API_KEY'
  )
  await user.click(screen.getByRole('button', { name: 'Claude Code' }))
  expect(container.querySelector('#test pre')).toHaveTextContent(
    'anthropic-version'
  )
  expect(container.querySelector('#test pre')).toHaveTextContent('/v1/messages')
  fireEvent.change(field, { target: { value: '$(untrusted)' } })
  expect(container.querySelector('#test pre')).toHaveTextContent(
    'YOUR_MODEL_ID'
  )
  const address = screen.getByLabelText('Gateway root URL without /v1')
  fireEvent.change(address, { target: { value: 'https://api.example.test' } })
  expect(container.querySelector('#test')).toHaveTextContent(
    'https://api.example.test/api/usage/cost/'
  )
  fireEvent.change(address, {
    target: { value: 'https://api.example.test/v1' },
  })
  expect(container.querySelector('#test')).not.toHaveTextContent(
    '/api/usage/cost/'
  )
  expect(container.querySelector('#test')).not.toHaveTextContent(
    '/api/billing/self/balance'
  )
  expect(container.querySelector('#guide')).not.toHaveTextContent('untrusted')
  expect(container.querySelector('#news')).toBeNull()
  expect(container.querySelector('#contact')).toBeNull()
})

test('popup announcements open automatically in one navigable dialog and defer without marking them read', async ({
  onTestFinished,
}) => {
  Object.defineProperty(Element.prototype, 'getAnimations', {
    configurable: true,
    value: () => [],
  })
  onTestFinished(() => {
    Reflect.deleteProperty(Element.prototype, 'getAnimations')
    useNotificationStore.setState({
      readAnnouncementKeys: [],
      shownReminderKeys: [],
    })
  })
  const user = userEvent.setup()
  const first = {
    id: 22,
    content: 'First release details',
    summary: 'A concise release summary',
    extra: 'Available to every workspace',
    title: 'First release',
    popup: true,
    featured: true,
    cover: '/release-cover.png',
  }
  const second = { ...first, id: 23, title: 'Next release', summary: '' }
  const third = { ...first, id: 24, title: 'Later release' }
  useNotificationStore.setState({
    readAnnouncementKeys: [],
    shownReminderKeys: [],
  })
  const view = render(<Reminder items={[first, second]} />)

  const dialog = await screen.findByRole('dialog', { name: 'First release' })
  expect(dialog).toHaveTextContent('Important announcement')
  expect(dialog).toHaveTextContent('A concise release summary')
  expect(dialog).toHaveTextContent('Available to every workspace')
  expect(within(dialog).queryByRole('heading', { name: 'Content' })).toBeNull()
  expect(screen.getAllByRole('dialog')).toHaveLength(1)

  await user.click(screen.getByRole('button', { name: 'Next announcement' }))
  expect(screen.getByRole('dialog', { name: 'Next release' })).toBeVisible()
  expect(
    screen.getByRole('button', { name: 'Next announcement' })
  ).toBeDisabled()
  await user.click(
    screen.getByRole('button', { name: 'Previous announcement' })
  )
  expect(screen.getByRole('dialog', { name: 'First release' })).toBeVisible()

  await user.click(screen.getByRole('button', { name: 'Read later' }))
  await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull())
  expect(useNotificationStore.getState().readAnnouncementKeys).toEqual([])

  view.rerender(<Reminder items={[third, first, second]} />)
  expect(
    await screen.findByRole('dialog', { name: 'Later release' })
  ).toBeVisible()
  expect(screen.getByRole('link', { name: 'View details' })).toHaveAttribute(
    'href',
    '/announcements/id%3A24'
  )
  view.unmount()
  render(<Reminder items={[first, third]} />)
  expect(screen.queryByRole('dialog')).toBeNull()
})

test('cached scheduled and expired announcements stay off the homepage', () => {
  const status = {
    announcements_enabled: true,
    announcements: [
      { content: 'future', publishDate: '2026-12-21T00:00:00Z' },
      { content: 'expired', expiresAt: '2026-12-18T00:00:00Z' },
      { content: 'current', publishDate: '2026-12-18T00:00:00Z' },
    ],
  }
  expect(
    activePublications(status, Date.parse('2026-12-18T00:00:00Z'))
  ).toEqual([status.announcements[2]])
  expect(
    activePublications({ ...status, announcements_enabled: false })
  ).toEqual([])
})
