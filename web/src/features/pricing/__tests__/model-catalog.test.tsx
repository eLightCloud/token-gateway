import {
  focusManager,
  QueryClient,
  QueryClientProvider,
} from '@tanstack/react-query'
import { act, fireEvent, render, screen, waitFor } from '@testing-library/react'
import type { ReactNode } from 'react'
import { afterEach, expect, test, vi } from 'vitest'

import { api } from '@/lib/api'
import { useAuthStore } from '@/stores/auth-store'

import { Pricing } from '..'
import { ModelDetails } from '../components/model-details'
import { useModelCatalog } from '../hooks/use-model-catalog'
import { withVerifiedCatalogEndpoints } from '../lib/verified-catalog-endpoints'

vi.mock('@/hooks/use-status', () => ({
  useStatus: () => ({ status: undefined }),
}))
vi.mock('@/components/layout', () => ({
  PublicLayout: ({ children }: { children: ReactNode }) => children,
}))
vi.mock('@visactor/react-vchart', () => ({ VChart: () => null }))
vi.mock('@tanstack/react-router', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@tanstack/react-router')>()),
  useSearch: () => ({}),
  useParams: () => ({ modelId: 'example-model' }),
  useNavigate: () => vi.fn(),
}))

afterEach(() => {
  focusManager.setFocused(undefined)
  useAuthStore.getState().auth.reset()
})

test('catalog isolates visitor and customer data and refreshes on focus', async () => {
  let visitorModel = 'domestic'
  const getCatalog = vi.spyOn(api, 'get').mockImplementation(async () => {
    const customer = useAuthStore.getState().auth.user
    return {
      data: {
        success: true,
        data: [{ model_name: customer ? 'foreign-discounted' : visitorModel }],
        vendors: [],
      },
    }
  })
  const client = new QueryClient({
    defaultOptions: {
      queries: { staleTime: Infinity, refetchOnWindowFocus: false },
    },
  })
  function CatalogNames() {
    const { models } = useModelCatalog()
    return <output>{models.map((model) => model.model_name).join(', ')}</output>
  }
  render(
    <QueryClientProvider client={client}>
      <CatalogNames />
    </QueryClientProvider>
  )

  expect(await screen.findByText('domestic')).toBeInTheDocument()
  act(() => {
    useAuthStore
      .getState()
      .auth.setUser({ id: 17, username: 'customer', role: 1 })
  })
  expect(screen.queryByText('domestic')).not.toBeInTheDocument()
  expect(await screen.findByText('foreign-discounted')).toBeInTheDocument()

  act(() => {
    useAuthStore.getState().auth.reset()
  })
  expect(screen.queryByText('foreign-discounted')).not.toBeInTheDocument()
  expect(await screen.findByText('domestic')).toBeInTheDocument()

  visitorModel = 'full-public-catalog'
  fireEvent.focus(window)
  expect(await screen.findByText('full-public-catalog')).toBeInTheDocument()
  await waitFor(() =>
    expect(getCatalog).toHaveBeenLastCalledWith(
      '/api/pricing/catalog',
      expect.anything()
    )
  )
})

test('an empty discounted catalog renders the customer empty state', async () => {
  vi.spyOn(api, 'get').mockResolvedValue({
    data: {
      success: true,
      data: [],
      vendors: [],
      visibility_filter: 'discounted',
    },
  })
  useAuthStore
    .getState()
    .auth.setUser({ id: 17, username: 'customer', role: 1 })
  const client = new QueryClient()
  render(
    <QueryClientProvider client={client}>
      <Pricing />
    </QueryClientProvider>
  )

  expect(
    await screen.findByText('No discounted models available')
  ).toBeInTheDocument()
})

const exampleCatalog = {
  success: true,
  data: [
    {
      model_name: 'example-model',
      model_ratio: 1,
      completion_ratio: 1,
      enable_groups: ['default'],
      supported_endpoint_types: [],
    },
  ],
  vendors: [],
}

test('API details keep Chat and list a verified image edit entry', async () => {
  vi.spyOn(api, 'get').mockImplementation(async (url) => {
    if (url !== '/api/pricing/catalog') {
      return { data: { success: true, data: {} } }
    }
    return {
      data: {
        ...exampleCatalog,
        data: [
          {
            ...exampleCatalog.data[0],
            model_name: 'gpt-image-2',
            supported_endpoint_types: ['image-generation', 'openai'],
          },
        ],
        supported_endpoint: {
          'image-generation': { path: '/v1/images/generations' },
          openai: { path: '/v1/chat/completions' },
        },
      },
    }
  })
  const client = new QueryClient()
  render(
    <QueryClientProvider client={client}>
      <Pricing />
    </QueryClientProvider>
  )

  fireEvent.click(await screen.findByRole('button', { name: 'Details' }))
  expect(await screen.findByText('/v1/images/edits')).toBeVisible()
  fireEvent.click(await screen.findByRole('tab', { name: 'API' }))
  expect(await screen.findByText('POST /v1/images/edits')).toBeVisible()
  expect(screen.getByRole('tab', { name: /^openai$/ })).toBeVisible()
})

test('Kimi K2.6 Messages is listed only when a verified group is usable', () => {
  const model = {
    ...exampleCatalog.data[0],
    id: 1,
    model_name: 'kimi-k2.6',
    quota_type: 0,
    supported_endpoint_types: ['openai'],
  }
  expect(withVerifiedCatalogEndpoints(model)).toBe(model)
  expect(
    withVerifiedCatalogEndpoints({
      ...model,
      enable_groups: ['default', '内部组'],
    }).catalog_endpoint_display?.additional_endpoints
  ).toEqual([{ path: '/v1/messages', type: 'anthropic' }])
})

test.each([
  { name: 'catalog list', Component: Pricing, status: 403 },
  { name: 'model detail', Component: ModelDetails, status: 403 },
  { name: 'catalog list', Component: Pricing, status: 401 },
  { name: 'model detail', Component: ModelDetails, status: 401 },
])(
  '$name hides cached models after HTTP $status and recovers on retry',
  async ({ Component, status }) => {
    let denied = false
    vi.spyOn(api, 'get').mockImplementation(async (url) => {
      if (url === '/api/pricing/catalog') {
        if (denied) throw { response: { status } }
        return { data: exampleCatalog }
      }
      return { data: { success: true, data: {} } }
    })
    render(
      <QueryClientProvider
        client={
          new QueryClient({ defaultOptions: { queries: { retry: false } } })
        }
      >
        <Component />
      </QueryClientProvider>
    )

    expect(await screen.findByText('example-model')).toBeVisible()
    denied = true
    act(() => focusManager.setFocused(false))
    act(() => focusManager.setFocused(true))
    expect(await screen.findByText('Failed to load models')).toBeVisible()
    expect(screen.queryByText('example-model')).not.toBeInTheDocument()
    expect(screen.queryByText('Model not found')).not.toBeInTheDocument()

    denied = false
    fireEvent.click(screen.getByRole('button', { name: 'Retry' }))
    expect(await screen.findByText('example-model')).toBeVisible()
  }
)

test('the agent catalog shows model pricing without requesting performance data', async () => {
  useAuthStore.getState().auth.setUser({
    id: 17,
    username: 'agent',
    role: 1,
    reseller_kind: 'agent',
  })
  const requests = vi.spyOn(api, 'get').mockImplementation(async (url) => {
    if (url === '/api/pricing/catalog') return { data: exampleCatalog }
    return { data: { success: true, data: {} } }
  })
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  })
  const { rerender } = render(
    <QueryClientProvider client={client}>
      <Pricing />
    </QueryClientProvider>
  )
  expect(await screen.findByText('example-model')).toBeVisible()
  expect(requests).not.toHaveBeenCalledWith(
    '/api/perf-metrics/summary',
    expect.anything()
  )

  rerender(
    <QueryClientProvider client={client}>
      <ModelDetails />
    </QueryClientProvider>
  )
  expect(await screen.findByRole('tab', { name: 'Overview' })).toBeVisible()
  expect(
    screen.queryByRole('tab', { name: 'Performance' })
  ).not.toBeInTheDocument()
  expect(requests).not.toHaveBeenCalledWith(
    '/api/perf-metrics',
    expect.anything()
  )
})

test('empty catalog offers refresh instead of suggesting filters and recovers when models appear', async () => {
  let populated = false
  vi.spyOn(api, 'get').mockImplementation(async (url) => {
    if (url !== '/api/pricing/catalog') {
      return { data: { success: true, data: {} } }
    }
    return {
      data: populated ? exampleCatalog : { ...exampleCatalog, data: [] },
    }
  })
  render(
    <QueryClientProvider client={new QueryClient()}>
      <Pricing />
    </QueryClientProvider>
  )
  expect(await screen.findByText('No models available')).toBeVisible()
  expect(
    screen.queryByRole('textbox', { name: 'Search models' })
  ).not.toBeInTheDocument()
  expect(
    screen.queryByText('No models match your current filters.')
  ).not.toBeInTheDocument()
  populated = true
  fireEvent.click(screen.getByRole('button', { name: 'Refresh' }))
  expect(await screen.findByRole('button', { name: 'Details' })).toBeVisible()
})
