import {
  focusManager,
  QueryClient,
  QueryClientProvider,
} from '@tanstack/react-query'
import {
  act,
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from '@testing-library/react'
import type { ReactNode } from 'react'
import { afterEach, expect, test, vi } from 'vitest'

import { api } from '@/lib/api'
import { useAuthStore } from '@/stores/auth-store'

import { Pricing } from '..'
import { ModelDetails } from '../components/model-details'
import { useModelCatalog } from '../hooks/use-model-catalog'
import { catalogSample } from '../lib/catalog-api'
import { catalogQuote, estimateText } from '../lib/catalog-prices'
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
  fireEvent.click(await screen.findByRole('tab', { name: 'API calls' }))
  expect(await screen.findByText('POST /v1/images/edits')).toBeVisible()
  expect(screen.getByRole('tab', { name: 'Chat Completions' })).toBeVisible()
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
  expect(
    await screen.findByRole('tab', { name: 'Pricing and capabilities' })
  ).toBeVisible()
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

test('the catalog uses visible endpoints for categories, search and inline API calls', async () => {
  const base = exampleCatalog.data[0]
  const models = [
    { ...base, model_name: 'chat-model', supported_endpoint_types: ['openai'] },
    {
      ...base,
      model_name: 'vision-model',
      input_modalities: ['text', 'image'],
      output_modalities: ['text'],
    },
    {
      ...base,
      model_name: 'video-model',
      supported_endpoint_types: ['openai'],
      catalog_endpoint_display: {
        endpoints: [{ type: 'openai-video', path: '/v1/videos' }],
      },
    },
    {
      ...base,
      model_name: 'hidden-endpoint',
      supported_endpoint_types: ['openai'],
      catalog_endpoint_display: { status: 'disabled' },
    },
  ]
  vi.spyOn(api, 'get').mockImplementation(async (url) => {
    if (url !== '/api/pricing/catalog') {
      return { data: { success: true, data: {} } }
    }
    return {
      data: {
        ...exampleCatalog,
        data: models,
        supported_endpoint: { openai: { path: '/v1/chat/completions' } },
      },
    }
  })
  render(
    <QueryClientProvider client={new QueryClient()}>
      <Pricing />
    </QueryClientProvider>
  )
  expect(await screen.findByRole('table')).toBeVisible()
  fireEvent.click(
    within(screen.getByRole('group', { name: 'Model category' })).getByRole(
      'button',
      { name: /^Video\s*1$/ }
    )
  )
  expect(screen.getByText('video-model')).toBeVisible()
  expect(screen.queryByText('chat-model')).not.toBeInTheDocument()
  fireEvent.click(screen.getByRole('button', { name: /^Multimodal/ }))
  expect(screen.getByText('vision-model')).toBeVisible()
  fireEvent.click(
    within(screen.getByRole('group', { name: 'Model category' })).getByRole(
      'button',
      { name: /^All Models\s*4$/ }
    )
  )
  fireEvent.change(screen.getByRole('textbox', { name: 'Search models' }), {
    target: { value: '/v1/chat/completions' },
  })
  await waitFor(() =>
    expect(screen.getAllByRole('button', { name: 'Details' })).toHaveLength(1)
  )
  expect(screen.getByText('chat-model')).toBeVisible()
  fireEvent.click(screen.getByRole('button', { name: 'Details' }))
  fireEvent.click(await screen.findByRole('tab', { name: 'API calls' }))
  expect(
    screen.getByText(/\/v1\/chat\/completions$/, { selector: 'code' })
  ).toBeVisible()
  expect(
    screen.getByRole('link', { name: /Connection tests.*Chat Completions/ })
  ).toHaveAttribute('href', '/?model=chat-model&protocol=Chat+Completions#test')
})

test('the same personal price appears in the list and the drawer and is cleared on logout', async () => {
  const user = useAuthStore.getState().auth
  user.setUser({ id: 82, username: 'buyer', role: 1 })
  vi.spyOn(api, 'get').mockImplementation(async (url) => {
    if (url === '/api/perf-metrics') {
      return {
        data: {
          success: true,
          data: { summary: null, series: [], groups: [] },
        },
      }
    }
    if (url === '/api/reseller/personal/ratios') {
      return {
        data: {
          success: true,
          data: [{ model: 'example-model', min: '0.8', max: '0.8' }],
        },
      }
    }
    return {
      data: {
        ...exampleCatalog,
        data: [
          {
            ...exampleCatalog.data[0],
            quota_type: 0,
            billing_mode: 'tiered_expr',
            billing_expr: 'tier("base", p * 0.671 + cr * 0.0671 + c * 2.0129)',
          },
        ],
      },
    }
  })
  render(
    <QueryClientProvider client={new QueryClient()}>
      <Pricing />
    </QueryClientProvider>
  )
  expect(await screen.findByText(/0\.5368$/)).toBeVisible()
  expect(screen.queryByText('All Groups')).not.toBeInTheDocument()
  expect(screen.queryByText('Recharge')).not.toBeInTheDocument()
  fireEvent.click(screen.getByRole('button', { name: 'Details' }))
  const panel = within(await screen.findByRole('dialog'))
  expect(panel.getByText(/1\.61032$/)).toBeVisible()
  expect(panel.getByText(/0\.05368$/)).toBeVisible()
  expect(panel.getByText(/0\.671$/)).toBeVisible()
  fireEvent.click(panel.getByRole('tab', { name: 'Performance' }))
  expect(
    await panel.findByText(
      'Performance data is not yet available for this model.'
    )
  ).toBeVisible()
  act(() => user.reset())
  await waitFor(() => expect(screen.queryAllByText(/0\.5368$/)).toHaveLength(0))
})

test('performance is fetched on demand for the selected model and time window', async () => {
  const requests = vi
    .spyOn(api, 'get')
    .mockImplementation(async (url, config) => {
      if (url === '/api/pricing/catalog') return { data: exampleCatalog }
      if (url === '/api/perf-metrics') {
        return {
          data: {
            success: true,
            data: {
              model_name: 'example-model',
              summary: {
                avg_latency_ms: 1234,
                avg_tps: 52,
                success_rate:
                  (config?.params as { hours: number } | undefined)?.hours ===
                  168
                    ? 98.75
                    : 99.25,
              },
              groups: [{ group: 'default', avg_ttft_ms: 281 }],
              series: [
                { ts: 1770000000, avg_ttft_ms: 270, success_rate: 99.5 },
                { ts: 1770003600, avg_ttft_ms: 291, success_rate: 99 },
              ],
            },
          },
        }
      }
      throw new Error('Unexpected request')
    })
  render(
    <QueryClientProvider client={new QueryClient()}>
      <ModelDetails />
    </QueryClientProvider>
  )
  const performance = await screen.findByRole('tab', { name: 'Performance' })
  expect(requests.mock.calls.some(([url]) => url === '/api/perf-metrics')).toBe(
    false
  )
  fireEvent.click(performance)
  expect(await screen.findByText('99.25%')).toBeVisible()
  expect(screen.getByText('281ms')).toBeVisible()
  expect(
    screen.getByRole('heading', { name: 'Time to first token' })
  ).toBeVisible()
  expect(screen.getByRole('heading', { name: 'Success rate' })).toBeVisible()
  expect(screen.getByText('1.23s')).toBeVisible()
  expect(screen.queryByText('default')).not.toBeInTheDocument()
  fireEvent.click(screen.getByRole('tab', { name: 'Last 7 days' }))
  expect(await screen.findByText('98.75%')).toBeVisible()
  expect(requests).toHaveBeenCalledWith(
    '/api/perf-metrics',
    expect.objectContaining({ params: { model: 'example-model', hours: 168 } })
  )
})

test('a discount range is applied only once, including after changing units and filtering', async () => {
  useAuthStore.getState().auth.setUser({ id: 83, username: 'member', role: 1 })
  vi.spyOn(api, 'get').mockImplementation(async (url) => {
    if (url === '/api/reseller/personal/ratios') {
      return {
        data: {
          success: true,
          data: [{ model: 'example-model', min: '0.8', max: '0.9' }],
        },
      }
    }
    return {
      data: {
        ...exampleCatalog,
        data: [
          exampleCatalog.data[0],
          { ...exampleCatalog.data[0], model_name: 'regular-model' },
        ],
      },
    }
  })
  render(
    <QueryClientProvider client={new QueryClient()}>
      <Pricing />
    </QueryClientProvider>
  )
  expect(await screen.findAllByText(/1\.6.+1\.8$/)).toHaveLength(2)
  fireEvent.click(screen.getByRole('checkbox', { name: 'Discounted only' }))
  expect(screen.queryByText('regular-model')).not.toBeInTheDocument()
  fireEvent.click(screen.getByRole('button', { name: '/1K' }))
  expect(screen.getAllByText(/0\.0016.+0\.0018$/)).toHaveLength(2)
})

test('text estimates choose the tier from the full input before separating cache hits', () => {
  const quote = catalogQuote({
    ...exampleCatalog.data[0],
    id: 1,
    quota_type: 0,
    billing_mode: 'tiered_expr',
    billing_expr:
      'len <= 1000 ? tier("short", p * 1 + cr * 0.1 + c * 2) : tier("long", p * 2 + cr * 0.2 + c * 4)',
  })
  expect(estimateText(quote, 1000, 100, 500)).toBeCloseTo(0.00075, 9)
  expect(estimateText(quote, 1100, 100, 500)).toBeCloseTo(0.0017, 9)
  expect(estimateText(quote, 500, 100, 501)).toBeUndefined()
})

test('examples use the configured protocol, keep secrets local and omit unsafe or unsupported request templates', () => {
  const endpoint = {
    type: 'anthropic',
    label: 'Messages',
    method: 'POST',
    path: '/v1/messages',
  }
  const sample = catalogSample(
    'https://gateway.example.com/proxy/v1/',
    'example-model',
    endpoint
  )
  expect(sample?.url).toBe('https://gateway.example.com/proxy/v1/messages')
  expect(sample?.samples.cURL).toContain('x-api-key: ${LIGHTING_API_KEY')
  for (const snippet of Object.values(sample?.samples ?? {})) {
    expect(snippet).toContain('example-model')
    expect(snippet).toContain('anthropic-version')
  }
  expect(
    catalogSample('https://gateway.example.com', 'test$(variable)', endpoint)
  ).toBeUndefined()
  expect(
    catalogSample('http://gateway.example.com', 'model', endpoint)
  ).toBeUndefined()
  expect(
    catalogSample('https://gateway.example.com', 'model', {
      ...endpoint,
      path: '/v1/images/edits',
    })
  ).toBeUndefined()
})

test('API shortcuts keep the active model when changing language or protocol', async () => {
  vi.spyOn(api, 'get').mockResolvedValue({
    data: {
      ...exampleCatalog,
      data: [
        {
          ...exampleCatalog.data[0],
          supported_endpoint_types: ['openai', 'openai-response'],
        },
      ],
      supported_endpoint: {
        openai: { path: '/v1/chat/completions' },
        'openai-response': { path: '/v1/responses' },
      },
    },
  })
  render(
    <QueryClientProvider client={new QueryClient()}>
      <Pricing />
    </QueryClientProvider>
  )
  fireEvent.click(await screen.findByRole('button', { name: 'Call API' }))
  const panel = within(await screen.findByRole('dialog'))
  fireEvent.click(panel.getByRole('tab', { name: 'Responses' }))
  fireEvent.click(panel.getByRole('tab', { name: 'Python 3' }))
  expect(
    panel.getByText(/import getpass/, { selector: 'code' })
  ).toHaveTextContent('/v1/responses')
  expect(
    panel.getByText(/import getpass/, { selector: 'code' })
  ).toHaveTextContent('"model": "example-model"')
})

test('a failed personal price request leaves an explicit standard quote and can be retried', async () => {
  useAuthStore.getState().auth.setUser({ id: 86, username: 'member', role: 1 })
  let failed = true
  vi.spyOn(api, 'get').mockImplementation(async (url) => {
    if (url === '/api/pricing/catalog') return { data: exampleCatalog }
    if (failed) return { data: { success: false, message: 'Unavailable' } }
    return {
      data: {
        success: true,
        data: [{ model: 'example-model', min: '0.75', max: '0.75' }],
      },
    }
  })
  render(
    <QueryClientProvider client={new QueryClient()}>
      <ModelDetails />
    </QueryClientProvider>
  )
  const retry = await screen.findByRole('button', {
    name: /Personal prices unavailable/,
  })
  expect(screen.getByText('Standard price')).toBeVisible()
  expect(screen.queryByText('My price')).not.toBeInTheDocument()
  failed = false
  fireEvent.click(retry)
  expect(await screen.findByText('My price')).toBeVisible()
  expect(screen.getAllByText(/1\.5$/)).toHaveLength(2)
})
