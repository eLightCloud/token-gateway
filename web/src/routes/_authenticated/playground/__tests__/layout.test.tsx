import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import {
  createMemoryHistory,
  createRootRoute,
  createRouter,
  RouterProvider,
} from '@tanstack/react-router'
import { render, screen } from '@testing-library/react'
import { beforeEach, expect, it, vi } from 'vitest'

import { Route } from '..'

const { isSidebarModuleEnabled } = vi.hoisted(() => ({
  isSidebarModuleEnabled: vi.fn(),
}))

vi.mock('@/lib/nav-modules', () => ({ isSidebarModuleEnabled }))
vi.mock('@/features/playground', async () => {
  const { PlaygroundWorkspace } =
    await import('@/features/playground/components/playground-workspace')
  return {
    Playground: () => (
      <PlaygroundWorkspace parameters={null}>
        <div>Conversation content</div>
      </PlaygroundWorkspace>
    ),
  }
})

beforeEach(() => {
  isSidebarModuleEnabled.mockReturnValue(true)
})

it('renders the playground workspace with exactly one main landmark', async () => {
  const Page = Route.options.component
  const router = createRouter({
    routeTree: createRootRoute({
      component: () => (Page ? <Page /> : null),
    }),
    history: createMemoryHistory(),
  })
  await router.load()
  render(
    <QueryClientProvider client={new QueryClient()}>
      <RouterProvider router={router} />
    </QueryClientProvider>
  )

  expect(await screen.findByText('Conversation content')).toBeVisible()
  expect(screen.getAllByRole('main')).toHaveLength(1)
  expect(screen.getByRole('main')).toHaveClass('lighting-section')
})

it('keeps the playground module guard redirect', () => {
  isSidebarModuleEnabled.mockReturnValue(false)
  const beforeLoad = Route.options.beforeLoad as () => void

  let thrown: unknown
  try {
    beforeLoad()
  } catch (error) {
    thrown = error
  }

  expect(isSidebarModuleEnabled).toHaveBeenCalledWith('chat', 'playground')
  expect(thrown).toMatchObject({ options: { to: '/dashboard' } })
})
