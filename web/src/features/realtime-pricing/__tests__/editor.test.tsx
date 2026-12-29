/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import {
  createRootRoute,
  createRoute,
  createRouter,
  createMemoryHistory,
  RouterProvider,
  Outlet,
  Link,
} from '@tanstack/react-router'
import {
  cleanup,
  render,
  screen,
  waitFor,
  within,
} from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import i18next from 'i18next'
import { afterEach, expect, it, vi } from 'vitest'

import zhLocale from '@/i18n/locales/zh.json'
import { api } from '@/lib/api'
import { Route as UsersRoute } from '@/routes/_authenticated/users/index'
import { useAuthStore } from '@/stores/auth-store'

import type { PricingWorkspace } from '../api'
import { DiscountDialog } from '../discount-dialog'
import { RealtimePricingEditor } from '../editor'
import { PricingRuleDialog } from '../rule-dialog'

afterEach(async () => {
  cleanup()
  vi.restoreAllMocks()
  useAuthStore.getState().auth.reset()
  await i18next.changeLanguage('en')
})

const candidates = [
  { id: 1, name: 'B', status: 1, models: 'A' },
  { id: 2, name: 'C', status: 1, models: 'A' },
  { id: 3, name: 'D', status: 1, models: 'other' },
]

function mountWorkspace(
  subject: 'user' | 'organization' = 'user',
  override: Partial<PricingWorkspace> = {},
  initialError?: unknown,
  action = false
) {
  useAuthStore.getState().auth.setUser({ id: 1, username: 'root', role: 100 })
  const workspace: PricingWorkspace = {
    phase: 'active',
    config: {
      revision: 7,
      items: [{ model: 'A', ratio: '1', channel_ids: [1] }],
    },
    candidates,
    history: [],
    ...override,
  }
  const get = vi.spyOn(api, 'get').mockResolvedValue({
    data: { success: true, data: workspace },
  })
  if (action) {
    get.mockImplementation(async (path) => {
      if (path === '/api/group/') {
        return { data: { success: true, data: ['default'] } }
      }
      if (path === '/api/user/') {
        return {
          data: {
            success: true,
            data: {
              total: 1,
              items: [
                {
                  id: 2,
                  username: 'alice',
                  display_name: 'Alice',
                  status: 1,
                  role: 1,
                  quota: 0,
                  used_quota: 0,
                  request_count: 0,
                  group: 'default',
                },
              ],
            },
          },
        }
      }
      return {
        data: {
          success: true,
          data: path.startsWith('/api/realtime-pricing/')
            ? workspace
            : {
                ...workspace,
                pricing_phase: workspace.phase,
                config: {
                  revision: workspace.config.revision,
                  items: workspace.config.items.flatMap((rule) =>
                    rule.channel_ids.map((channel_id) => ({
                      model: rule.model,
                      ratio: rule.ratio,
                      channel_id,
                      authorized: true,
                    }))
                  ),
                },
                candidates: candidates.flatMap((channel) =>
                  channel.models.split(',').map((model) => ({
                    model,
                    channel_id: channel.id,
                    authorized: true,
                    ratio: '1',
                  }))
                ),
              },
        },
      }
    })
  }
  if (initialError) get.mockRejectedValue(initialError)
  vi.spyOn(window, 'scrollTo').mockImplementation(() => undefined)
  const post = vi.spyOn(api, 'post').mockResolvedValue({
    data: {
      success: true,
      data: {
        rows: [{ model: 'A', channel_id: 1, ratio: '1', source: 'user' }],
        user_revision: 7,
        organization_revision: 1,
        generated_at: 1,
        user_id: 4,
        organization_id: 2,
      },
    },
  })
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false }, mutations: { retry: false } },
  })
  const root = createRootRoute({ component: Outlet })
  const index = createRoute({
    getParentRoute: () => root,
    path: '/',
    component: () => (
      <>
        <RealtimePricingEditor subject={subject} subjectID={2} />
        <Link to='/dashboard'>Leave page</Link>
        <Link to='/about'>Switch subject</Link>
      </>
    ),
  })
  const destination = createRoute({
    getParentRoute: () => root,
    path: '/dashboard',
    component: () => <p>Destination</p>,
  })
  const other = createRoute({
    getParentRoute: () => root,
    path: '/about',
    component: () => <RealtimePricingEditor subject='user' subjectID={3} />,
  })
  const authenticated = createRoute({
    getParentRoute: () => root,
    id: '/_authenticated',
    component: Outlet,
  })
  const users = createRoute({
    path: '/users/',
    getParentRoute: () => authenticated,
    validateSearch: UsersRoute.options.validateSearch,
    component: UsersRoute.options.component,
  })
  const router = createRouter({
    routeTree: root.addChildren([
      index,
      destination,
      other,
      authenticated.addChildren([users]),
    ]),
    history: createMemoryHistory({ initialEntries: [action ? '/users' : '/'] }),
  })
  render(
    <QueryClientProvider client={client}>
      <RouterProvider router={router} />
    </QueryClientProvider>
  )
  return { post, client, get, workspace }
}

it('opens pricing from the Users list, matches model prefixes and keeps saved rules after returning', async () => {
  const { client, get, post, workspace } = mountWorkspace(
    'user',
    {
      candidates: [
        ...candidates,
        {
          id: 4,
          name: 'Production',
          status: 1,
          models: 'gpt-5,gpt-5-mini,proxy-gpt',
        },
        { id: 5, name: 'Backup', status: 1, models: 'gpt-5' },
      ],
    },
    undefined,
    true
  )
  let releaseRefresh!: () => void
  const refresh = new Promise<void>((resolve) => {
    releaseRefresh = resolve
  })
  const readWorkspace = get.getMockImplementation()
  const put = vi.spyOn(api, 'put').mockImplementation(async (path, body) => {
    const config = {
      revision: 8,
      items: (body as { items: PricingWorkspace['config']['items'] }).items,
    }
    get.mockImplementation(async (url) => {
      if (url !== path && readWorkspace) return readWorkspace(url)
      await refresh
      return {
        data: {
          success: true,
          data: { ...workspace, config },
        },
      }
    })
    return { data: { success: true, data: config } }
  })
  await userEvent.click(
    await screen.findByRole('button', { name: 'Open menu' })
  )
  await userEvent.click(
    await screen.findByRole('menuitem', { name: 'Personal ratio' })
  )
  const page = await screen.findByRole('heading', { name: 'Personal ratio' })
  expect(page).toBeVisible()
  expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
  const model = await screen.findByRole('combobox', {
    name: 'Add model',
  })
  await userEvent.type(model, 'GPT')
  expect(
    await screen.findByRole('option', { name: 'gpt-5-mini' })
  ).toBeVisible()
  expect(
    screen.queryByRole('option', { name: 'proxy-gpt' })
  ).not.toBeInTheDocument()
  expect(
    screen.queryByRole('option', { name: /Configured/ })
  ).not.toBeInTheDocument()
  expect(screen.getByText('A')).toBeVisible()
  await userEvent.click(await screen.findByRole('option', { name: 'gpt-5' }))
  const row = screen.getByRole('row', { name: /^gpt-5 / })
  const channels = within(row).getByRole('combobox', {
    name: 'Applicable channels',
  })
  expect(
    within(row).queryByRole('button', { name: 'Applicable channels' })
  ).not.toBeInTheDocument()
  await userEvent.click(channels)
  expect(
    await screen.findByRole('option', { name: 'Production #4' })
  ).toBeVisible()
  expect(screen.queryByRole('option', { name: 'B #1' })).not.toBeInTheDocument()
  await userEvent.type(channels, 'Prod')
  await userEvent.click(
    await screen.findByRole('option', { name: 'Production #4' })
  )
  await userEvent.type(channels, 'Backup')
  await userEvent.click(
    await screen.findByRole('option', { name: 'Backup #5' })
  )
  await userEvent.tab()
  const ratio = within(row).getByRole('textbox', { name: 'Ratio' })
  await userEvent.clear(ratio)
  await userEvent.type(ratio, '0.3')
  expect(within(row).getByText('0.3× · 70% discount')).toBeVisible()
  expect(
    screen.queryByText('Effective pricing preview')
  ).not.toBeInTheDocument()
  expect(post).not.toHaveBeenCalled()
  await userEvent.click(screen.getByRole('button', { name: 'Save changes' }))
  expect(await within(row).findByRole('button', { name: 'Edit' })).toBeVisible()
  expect(within(row).getByText('0.3× · 70% discount')).toBeVisible()
  expect(screen.getByText('Saved successfully')).toBeVisible()
  expect(put).toHaveBeenCalledWith(
    '/api/realtime-pricing/user/2',
    expect.objectContaining({
      expected_revision: 7,
      items: expect.arrayContaining([
        { model: 'gpt-5', ratio: '0.3', channel_ids: [4, 5] },
      ]),
    })
  )

  await userEvent.click(screen.getByRole('link', { name: 'Back to list' }))
  await screen.findByRole('heading', { name: 'Users and permissions' })
  client.removeQueries({ queryKey: ['realtime-pricing'] })
  releaseRefresh()
  await userEvent.click(screen.getByRole('button', { name: 'Open menu' }))
  await userEvent.click(
    await screen.findByRole('menuitem', { name: 'Personal ratio' })
  )
  expect(await screen.findByText('0.3× · 70% discount')).toBeVisible()
  expect(screen.getByRole('button', { name: 'Save changes' })).toBeDisabled()
})

it('keeps the saved personal mode when a switch is dismissed without any edits', async () => {
  mountWorkspace('user', { families: [] })
  const put = vi.spyOn(api, 'put')
  const selected = await screen.findByRole('radio', {
    name: 'Selected channels',
  })
  const all = screen.getByRole('radio', { name: 'All channels' })
  await userEvent.click(selected)
  expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument()
  await userEvent.click(all)
  const dialog = await screen.findByRole('alertdialog', {
    name: 'Switch to all channels?',
  })
  expect(dialog).toHaveTextContent(/Only one pricing mode/)
  expect(dialog).not.toHaveTextContent(/discards unsaved changes/)
  expect(selected).toBeChecked()
  expect(all).not.toBeChecked()
  await userEvent.keyboard('{Escape}')
  expect(selected).toBeChecked()
  expect(screen.getByText('B #1')).toBeVisible()
  expect(screen.getByRole('button', { name: 'Save changes' })).toBeDisabled()
  expect(put).not.toHaveBeenCalled()
})

it('previews matched models and saves a personal family and an exact model without channel bindings', async () => {
  const { post, workspace } = mountWorkspace('user', {
    candidates: [
      ...candidates,
      { id: 4, name: 'Main', status: 1, models: 'gpt-5,proxy-gpt' },
      { id: 5, name: 'Backup', status: 1, models: 'gpt-5,openai/gpt-5-mini' },
    ],
    families: [{ key: 'gpt', models: ['gpt-5', 'openai/gpt-5-mini'] }],
  })
  const items = [
    { scope: 'family', model: 'gpt', ratio: '0.8', channel_ids: [] },
    { scope: 'model', model: 'other', ratio: '0.8', channel_ids: [] },
  ]
  const put = vi.spyOn(api, 'put').mockResolvedValue({
    data: {
      success: true,
      data: {
        revision: 8,
        mode: 'discounts',
        items,
        inactive_items: workspace.config.items,
      },
    },
  })
  await userEvent.click(
    await screen.findByRole('radio', { name: 'All channels' })
  )
  const switchMode = await screen.findByRole('alertdialog', {
    name: 'Switch to all channels?',
  })
  await userEvent.click(
    within(switchMode).getByRole('button', { name: 'Confirm switch' })
  )
  expect(screen.getByRole('radio', { name: 'All channels' })).toBeChecked()
  expect(put).not.toHaveBeenCalled()
  expect(screen.queryByText('B #1')).not.toBeInTheDocument()
  await userEvent.click(screen.getByRole('button', { name: 'Batch discounts' }))
  const dialog = within(screen.getByRole('dialog'))
  const apply = dialog.getByRole('button', { name: 'Apply to draft' })
  expect(apply).toBeDisabled()
  expect(
    dialog.queryByRole('combobox', { name: 'Applicable channels' })
  ).not.toBeInTheDocument()
  await userEvent.click(
    dialog.getByRole('combobox', { name: 'Select model families' })
  )
  await userEvent.click(await screen.findByRole('option', { name: 'GPT' }))
  await userEvent.tab()
  expect(dialog.getByText(/openai\/gpt-5-mini/)).toBeVisible()
  expect(dialog.getByText(/chatgpt-\*/)).toBeVisible()
  expect(dialog.queryByText(/proxy-gpt/)).not.toBeInTheDocument()
  expect(dialog.queryByRole('combobox', { name: 'Select models' })).toBeNull()
  await userEvent.click(
    dialog.getByRole('button', { name: 'Individual models' })
  )
  await userEvent.click(dialog.getByRole('combobox', { name: 'Select models' }))
  await userEvent.click(await screen.findByRole('option', { name: 'other' }))
  await userEvent.tab()
  const ratio = dialog.getByRole('textbox', { name: 'Ratio' })
  await userEvent.type(ratio, '0.001')
  expect(ratio).toHaveAttribute('aria-invalid', 'true')
  expect(apply).toBeDisabled()
  await userEvent.clear(ratio)
  await userEvent.type(ratio, '0.8')
  await userEvent.click(apply)
  await userEvent.click(screen.getByRole('button', { name: 'Save changes' }))
  const confirm = await screen.findByRole('alertdialog', {
    name: 'Switch pricing mode?',
  })
  expect(post).toHaveBeenCalledWith('/api/realtime-pricing/user/2/preview', {
    mode: 'discounts',
    items,
  })
  expect(put).not.toHaveBeenCalled()
  await userEvent.click(
    within(confirm).getByRole('button', { name: 'Continue' })
  )
  await waitFor(() =>
    expect(put).toHaveBeenCalledWith('/api/realtime-pricing/user/2', {
      expected_revision: 7,
      mode: 'discounts',
      items,
    })
  )
})

it('inverts both selectors independently and only excludes applicable channels in a personal batch', async () => {
  const { post } = mountWorkspace('user', {
    config: { mode: 'discounts', revision: 7, items: [] },
    families: [
      { key: 'gpt', models: ['gpt-5'] },
      { key: 'kimi', models: ['kimi-k3'] },
    ],
    candidates: [
      { id: 1, name: 'Shared', status: 1, models: 'gpt-5,kimi-k3' },
      { id: 2, name: 'Premium', status: 1, models: 'kimi-k3' },
      { id: 3, name: 'Extras', status: 1, models: 'other,extra' },
    ],
  })
  await userEvent.click(
    await screen.findByRole('button', { name: 'Batch discounts' })
  )
  const modal = within(screen.getByRole('dialog', { name: 'Batch discounts' }))
  const fields = modal.getByRole('region', { name: 'Batch discounts' })
  expect(fields).toHaveClass('overflow-y-auto')
  expect(fields).not.toContainElement(
    modal.getByRole('button', { name: 'Apply to draft' })
  )
  const families = within(modal.getByRole('group', { name: 'Model families' }))
  const select = families.getByRole('button', { name: 'Select all' })
  const invert = families.getByRole('button', { name: 'Invert selection' })
  const original = modal.getByRole('combobox', {
    name: 'Select channels to exclude',
  })
  expect(original).toBeDisabled()
  await userEvent.click(select)
  expect(select).toBeDisabled()
  expect(modal.getByText('gpt-5, kimi-k3')).toBeVisible()
  await userEvent.click(original)
  await userEvent.click(
    await screen.findByRole('option', { name: 'Shared #1' })
  )
  await userEvent.tab()
  await userEvent.click(invert)
  expect(select).toBeEnabled()
  expect(modal.queryByText('gpt-5, kimi-k3')).toBeNull()
  expect(original).toBeDisabled()
  expect(modal.queryByText('Shared #1')).toBeNull()
  await userEvent.click(families.getByRole('combobox'))
  await userEvent.click(await screen.findByRole('option', { name: 'GPT' }))
  await userEvent.tab()
  await userEvent.click(invert)
  expect(modal.getByText('kimi-k3')).toBeVisible()
  const advanced = modal.getByRole('button', { name: 'Individual models' })
  expect(advanced).toHaveAttribute('aria-expanded', 'false')
  advanced.focus()
  await userEvent.keyboard('{Enter}')
  expect(advanced).toHaveAttribute('aria-expanded', 'true')
  const individual = within(
    modal.getByRole('group', { name: 'Individual models' })
  )
  const allModels = individual.getByRole('button', { name: 'Select all' })
  await userEvent.click(allModels)
  expect(individual.getByText('gpt-5')).toBeVisible()
  expect(individual.queryByText('kimi-k3')).toBeNull()
  await userEvent.click(
    individual.getByRole('button', { name: 'Invert selection' })
  )
  expect(individual.queryByText('gpt-5')).toBeNull()
  await userEvent.click(individual.getByRole('combobox'))
  await userEvent.click(await screen.findByRole('option', { name: 'other' }))
  await userEvent.tab()
  await userEvent.click(
    modal.getByRole('combobox', { name: 'Select channels to block' })
  )
  await userEvent.click(
    await screen.findByRole('option', { name: 'Premium #2' })
  )
  await userEvent.tab()
  expect(original).toHaveAccessibleDescription(/original price/)
  await userEvent.click(original)
  expect(await screen.findByRole('option', { name: 'Shared #1' })).toBeVisible()
  expect(screen.queryByRole('option', { name: 'Premium #2' })).toBeNull()
  await userEvent.type(original, '#1')
  await userEvent.keyboard('{ArrowDown}{Enter}')
  await userEvent.tab()
  expect(modal.queryByRole('alert')).toBeNull()
  await userEvent.click(
    modal.getByRole('combobox', { name: 'Select channels to block' })
  )
  expect(
    await screen.findByRole('option', { name: 'Premium #2' })
  ).toBeVisible()
  expect(screen.queryByRole('option', { name: 'Shared #1' })).toBeNull()
  await userEvent.tab()
  await userEvent.type(modal.getByRole('textbox', { name: 'Ratio' }), '0.8')
  await userEvent.click(modal.getByRole('button', { name: 'Apply to draft' }))
  expect(await screen.findByText('Premium #2')).toBeVisible()
  expect(screen.getByText('Original price')).toBeVisible()
  expect(screen.getByText('Shared #1')).toBeVisible()
  expect(screen.getByText('1 of 1 models available')).toBeVisible()
  const items = [
    {
      scope: 'family',
      model: 'kimi',
      ratio: '0.8',
      channel_ids: [],
      excluded_channel_ids: [2],
      original_price_channel_ids: [1],
    },
    { scope: 'model', model: 'other', ratio: '0.8', channel_ids: [] },
  ]
  const put = vi.spyOn(api, 'put').mockResolvedValue({
    data: { success: true, data: { revision: 8, mode: 'discounts', items } },
  })
  await userEvent.click(screen.getByRole('button', { name: 'Save changes' }))
  await waitFor(() =>
    expect(put).toHaveBeenCalledWith('/api/realtime-pricing/user/2', {
      mode: 'discounts',
      expected_revision: 7,
      items,
    })
  )
  expect(post).toHaveBeenCalledWith('/api/realtime-pricing/user/2/preview', {
    mode: 'discounts',
    items,
  })
})

it('previews the original and discounted prices separately when only a channel exclusion changes', async () => {
  const item = {
    scope: 'model' as const,
    model: 'A',
    ratio: '0.8',
    channel_ids: [],
  }
  const { post } = mountWorkspace('organization', {
    config: { mode: 'discounts', revision: 7, items: [item] },
    families: [],
  })
  await userEvent.click(await screen.findByRole('button', { name: 'Edit' }))
  const modal = within(screen.getByRole('dialog'))
  const picker = modal.getByRole('combobox', {
    name: 'Select channels to exclude',
  })
  await userEvent.click(picker)
  await userEvent.click(await screen.findByRole('option', { name: 'C #2' }))
  await userEvent.tab()
  post.mockResolvedValue({
    data: {
      success: true,
      data: {
        organization_revision: 7,
        generated_at: 5,
        rows: [
          { model: 'A', channel_id: 1, source: 'organization', ratio: '0.8' },
          { model: 'A', channel_id: 2, source: 'system', ratio: '1' },
        ],
      },
    },
  })
  await userEvent.click(modal.getByRole('button', { name: 'Apply to draft' }))
  expect(
    await screen.findByRole('row', {
      name: /A C #2 1× Effective System default/,
    })
  ).toBeVisible()
  expect(
    screen.getByRole('row', { name: /A B #1 0.8× Effective/ })
  ).toBeVisible()
  const items = [{ ...item, original_price_channel_ids: [2] }]
  const put = vi.spyOn(api, 'put').mockResolvedValue({
    data: { success: true, data: { revision: 8, mode: 'discounts', items } },
  })
  await userEvent.click(screen.getByRole('button', { name: 'Save changes' }))
  await waitFor(() =>
    expect(put).toHaveBeenCalledWith('/api/realtime-pricing/organization/2', {
      expected_revision: 7,
      mode: 'discounts',
      items,
    })
  )
})

it('shows blocked organization channels without a price and warns only for models losing their last route', async () => {
  const family = {
    scope: 'family' as const,
    model: 'gpt',
    ratio: '0.8',
    channel_ids: [],
  }
  const { post } = mountWorkspace('organization', {
    config: { mode: 'discounts', revision: 7, items: [family] },
    candidates: [
      { id: 1, name: 'Main', status: 1, models: 'gpt-5' },
      { id: 2, name: 'Premium', status: 1, models: 'gpt-5,gpt-6' },
      { id: 3, name: 'Other', status: 1, models: 'kimi-k3' },
    ],
    families: [{ key: 'gpt', models: ['gpt-5', 'gpt-6'] }],
  })
  await userEvent.click(await screen.findByRole('button', { name: 'Edit' }))
  const modal = within(screen.getByRole('dialog', { name: 'Edit discount' }))
  const fields = modal.getByRole('region', { name: 'Edit discount' })
  expect(fields).toHaveClass('overflow-y-auto')
  expect(fields).not.toContainElement(
    modal.getByRole('button', { name: 'Apply to draft' })
  )
  const channels = modal.getByRole('combobox', {
    name: 'Select channels to block',
  })
  expect(channels).toHaveAccessibleDescription(
    /cannot use the blocked channels/
  )
  await userEvent.click(channels)
  expect(await screen.findByRole('option', { name: 'Main #1' })).toBeVisible()
  expect(screen.queryByRole('option', { name: 'Other #3' })).toBeNull()
  await userEvent.type(channels, '#2')
  await userEvent.click(
    await screen.findByRole('option', { name: 'Premium #2' })
  )
  await userEvent.tab()
  expect(modal.getByRole('alert')).toHaveTextContent('gpt-6')
  expect(modal.getByRole('alert')).not.toHaveTextContent('gpt-5')
  post.mockResolvedValue({
    data: {
      success: true,
      data: {
        organization_revision: 7,
        generated_at: 5,
        unavailable_models: ['gpt-6'],
        rows: [
          {
            model: 'gpt-5',
            channel_id: 1,
            source: 'organization',
            ratio: '0.8',
          },
          {
            model: 'gpt-5',
            channel_id: 2,
            source: '',
            ratio: '',
            excluded: true,
            unavailable: true,
          },
          {
            model: 'gpt-6',
            channel_id: 2,
            source: '',
            ratio: '',
            excluded: true,
            unavailable: true,
          },
        ],
      },
    },
  })
  await userEvent.click(modal.getByRole('button', { name: 'Apply to draft' }))
  await waitFor(() =>
    expect(post).toHaveBeenCalledWith(
      '/api/realtime-pricing/organization/2/preview',
      { mode: 'discounts', items: [{ ...family, excluded_channel_ids: [2] }] }
    )
  )
  expect(screen.getByRole('button', { name: 'Save changes' })).toBeEnabled()
  expect(await screen.findByText('1 of 2 models available')).toBeVisible()
  expect(await screen.findByText('0.8×')).toBeVisible()
  const blocked = screen.getAllByRole('row', {
    name: /Premium #2 .*Blocked by rule/,
  })
  expect(blocked).toHaveLength(2)
  for (const row of blocked) {
    expect(within(row).getAllByText('—')).toHaveLength(2)
    expect(row).not.toHaveTextContent(/×|System default|Unknown pricing source/)
  }
  expect(screen.getAllByText('Premium #2')).toHaveLength(3)
  await userEvent.click(screen.getByRole('button', { name: 'Save changes' }))
  const confirm = await screen.findByRole('alertdialog', {
    name: 'Confirm changes',
  })
  expect(confirm).toHaveTextContent('Requests for gpt-6 will fail')
  expect(confirm).not.toHaveTextContent('gpt-5')
})

it('combines organization blocks with personal blocks by model without saving inherited blocks', async () => {
  const { post } = mountWorkspace('user', {
    config: { mode: 'discounts', revision: 7, items: [] },
    candidates: [
      {
        id: 1,
        name: 'Shared',
        status: 1,
        models: 'gpt-5,gpt-6,other',
        organization_blocked_models: ['gpt-5', 'other'],
      },
      { id: 2, name: 'Backup', status: 1, models: 'gpt-5,gpt-6' },
    ],
    families: [{ key: 'gpt', models: ['gpt-5', 'gpt-6'] }],
  })
  await userEvent.click(
    await screen.findByRole('button', { name: 'Batch discounts' })
  )
  const modal = within(screen.getByRole('dialog'))
  await userEvent.click(modal.getByRole('button', { name: 'Select all' }))
  expect(modal.queryByRole('alert')).toBeNull()
  await userEvent.click(
    modal.getByRole('combobox', { name: 'Select channels to block' })
  )
  const shared = await screen.findByRole('option', { name: 'Shared #1' })
  expect(shared).toHaveAccessibleDescription(
    'Blocked by organization for gpt-5'
  )
  expect(shared).toHaveAttribute('aria-selected', 'false')
  await userEvent.click(screen.getByRole('option', { name: 'Backup #2' }))
  await userEvent.tab()
  expect(modal.getByRole('alert')).toHaveTextContent('gpt-5')
  expect(modal.getByRole('alert')).not.toHaveTextContent(/gpt-6|other/)
  await userEvent.type(modal.getByRole('textbox', { name: 'Ratio' }), '0.8')
  await userEvent.click(modal.getByRole('button', { name: 'Apply to draft' }))
  expect(await screen.findByText('1 of 2 models available')).toBeVisible()
  expect(screen.getByText('Blocked by organization')).toBeVisible()
  expect(screen.getByText('Shared #1 · gpt-5')).toBeVisible()
  const items = [
    {
      scope: 'family',
      model: 'gpt',
      ratio: '0.8',
      channel_ids: [],
      excluded_channel_ids: [2],
    },
  ]
  const put = vi.spyOn(api, 'put').mockResolvedValue({
    data: { success: true, data: { revision: 8, mode: 'discounts', items } },
  })
  post.mockResolvedValue({
    data: { success: true, data: { rows: [], unavailable_models: ['gpt-5'] } },
  })
  await userEvent.click(screen.getByRole('button', { name: 'Save changes' }))
  await userEvent.click(await screen.findByRole('button', { name: 'Continue' }))
  await waitFor(() =>
    expect(put).toHaveBeenCalledWith('/api/realtime-pricing/user/2', {
      mode: 'discounts',
      expected_revision: 7,
      items,
    })
  )
})

it('does not report a disabled personal rule as blocking all routes', async () => {
  mountWorkspace('user', {
    config: {
      mode: 'discounts',
      revision: 7,
      items: [
        {
          scope: 'model',
          model: 'A',
          ratio: '0.8',
          channel_ids: [],
          excluded_channel_ids: [1, 2],
        },
      ],
    },
    families: [],
  })
  expect(
    await screen.findByText('No channels available for requests')
  ).toBeVisible()
  await userEvent.click(
    screen.getByRole('switch', { name: 'Enable personal pricing for A' })
  )
  expect(screen.getByText('Blocked when this rule is enabled')).toBeVisible()
  expect(screen.getByText('Inherited')).toBeVisible()
  expect(screen.queryByText('No channels available for requests')).toBeNull()
})

it('keeps a retired exclusion through a batch update and sends an explicit empty list when editing it out', async () => {
  const original = {
    scope: 'family' as const,
    model: 'gpt',
    channel_ids: [],
    ratio: '0.7',
    excluded_channel_ids: [42],
    original_price_channel_ids: [44],
  }
  const { post } = mountWorkspace('user', {
    config: { mode: 'discounts', revision: 7, items: [original] },
    families: [{ key: 'gpt', models: [] }],
    candidates: [],
  })
  await userEvent.click(
    await screen.findByRole('button', { name: 'Batch discounts' })
  )
  const modal = within(screen.getByRole('dialog'))
  await userEvent.click(modal.getByRole('button', { name: 'Select all' }))
  expect(
    modal.getByRole('combobox', { name: 'Select channels to block' })
  ).toBeDisabled()
  await userEvent.type(modal.getByRole('textbox', { name: 'Ratio' }), '0.8')
  await userEvent.click(modal.getByRole('button', { name: 'Apply to draft' }))
  const confirm = await screen.findByRole('alertdialog', {
    name: 'Replace matching rules?',
  })
  expect(confirm).toHaveTextContent(/Existing channel blocks/)
  await userEvent.click(
    within(confirm).getByRole('button', { name: 'Continue' })
  )
  expect(await screen.findByText('#42')).toBeVisible()
  expect(screen.getByText('#44')).toBeVisible()
  await userEvent.click(screen.getByRole('button', { name: 'Edit' }))
  const edit = within(screen.getByRole('dialog'))
  await userEvent.click(
    edit.getByRole('combobox', { name: 'Select channels to block' })
  )
  const stale = await screen.findByRole('option', { name: '#42' })
  expect(stale).toHaveAttribute('aria-selected', 'true')
  expect(stale).toHaveAccessibleDescription('Unavailable')
  await userEvent.click(stale)
  await userEvent.tab()
  await userEvent.click(
    edit.getByRole('combobox', { name: 'Select channels to exclude' })
  )
  const retired = await screen.findByRole('option', { name: '#44' })
  expect(retired).toHaveAttribute('aria-selected', 'true')
  expect(retired).toHaveAccessibleDescription('Unavailable')
  await userEvent.click(retired)
  await userEvent.tab()
  await userEvent.click(edit.getByRole('button', { name: 'Apply to draft' }))
  expect(screen.queryByText('#42')).toBeNull()
  const items = [
    {
      ...original,
      ratio: '0.8',
      excluded_channel_ids: [],
      original_price_channel_ids: [],
    },
  ]
  const put = vi.spyOn(api, 'put').mockResolvedValue({
    data: { success: true, data: { revision: 8, mode: 'discounts', items } },
  })
  await userEvent.click(screen.getByRole('button', { name: 'Save changes' }))
  await waitFor(() =>
    expect(put).toHaveBeenCalledWith('/api/realtime-pricing/user/2', {
      expected_revision: 7,
      mode: 'discounts',
      items,
    })
  )
  expect(post).toHaveBeenCalledWith('/api/realtime-pricing/user/2/preview', {
    mode: 'discounts',
    items,
  })
})

it('restores all channels when the same individual rule is deleted and recreated within a draft', async () => {
  const initial = {
    scope: 'model' as const,
    model: 'A',
    channel_ids: [],
    ratio: '0.7',
    excluded_channel_ids: [1],
    original_price_channel_ids: [2],
  }
  const { post } = mountWorkspace('user', {
    config: { mode: 'discounts', revision: 7, items: [initial] },
    families: [],
  })
  await userEvent.click(await screen.findByRole('button', { name: 'Delete' }))
  await userEvent.click(
    within(await screen.findByRole('alertdialog')).getByRole('button', {
      name: 'Continue',
    })
  )
  await userEvent.click(screen.getByRole('button', { name: 'Batch discounts' }))
  const dialog = within(screen.getByRole('dialog'))
  expect(dialog.getByRole('button', { name: 'Select all' })).toBeDisabled()
  await userEvent.click(
    dialog.getByRole('button', { name: 'Individual models' })
  )
  await userEvent.click(dialog.getByRole('combobox', { name: 'Select models' }))
  await userEvent.click(await screen.findByRole('option', { name: 'A' }))
  await userEvent.tab()
  await userEvent.type(dialog.getByRole('textbox', { name: 'Ratio' }), '0.7')
  await userEvent.click(dialog.getByRole('button', { name: 'Apply to draft' }))
  const items = [
    { ...initial, excluded_channel_ids: [], original_price_channel_ids: [] },
  ]
  vi.spyOn(api, 'put').mockResolvedValue({
    data: { success: true, data: { revision: 8, mode: 'discounts', items } },
  })
  await userEvent.click(screen.getByRole('button', { name: 'Save changes' }))
  await waitFor(() =>
    expect(post).toHaveBeenCalledWith('/api/realtime-pricing/user/2/preview', {
      mode: 'discounts',
      items,
    })
  )
  expect(await screen.findByText('Saved successfully')).toBeVisible()
  expect(screen.getByRole('button', { name: 'Save changes' })).toBeDisabled()
})

it('shows the expanded and retired channel exclusions before replacing a single model with its family', async () => {
  mountWorkspace('user', {
    config: {
      mode: 'discounts',
      revision: 7,
      items: [
        {
          scope: 'model',
          model: 'gpt-5',
          channel_ids: [],
          ratio: '0.8',
          excluded_channel_ids: [1, 99],
        },
      ],
    },
    families: [{ key: 'gpt', models: ['gpt-5', 'gpt-6'] }],
    candidates: [{ id: 1, name: 'Main', status: 1, models: 'gpt-5,gpt-6' }],
  })
  await userEvent.click(
    await screen.findByRole('button', { name: 'Batch discounts' })
  )
  const modal = within(screen.getByRole('dialog'))
  await userEvent.click(modal.getByRole('button', { name: 'Select all' }))
  await userEvent.type(modal.getByRole('textbox', { name: 'Ratio' }), '0.7')
  await userEvent.click(modal.getByRole('button', { name: 'Apply to draft' }))
  const confirm = await screen.findByRole('alertdialog', {
    name: 'Replace matching rules?',
  })
  expect(confirm).toHaveTextContent(/#1 will be blocked for the whole family/)
  expect(confirm).toHaveTextContent(/#99 no longer serve this family/)
  await userEvent.click(
    within(confirm).getByRole('button', { name: 'Continue' })
  )
  expect(await screen.findByText('Main #1')).toBeVisible()
  expect(screen.queryByText('#99')).toBeNull()
  expect(screen.getByText('No channels available for requests')).toBeVisible()
})

it('rejects a batch that exceeds the per-rule channel limit after retaining saved blocks', async () => {
  render(
    <DiscountDialog
      rules={[
        {
          scope: 'family',
          model: 'gpt',
          channel_ids: [],
          ratio: '0.8',
          excluded_channel_ids: Array.from({ length: 10_000 }, (_, i) => i + 2),
        },
      ]}
      families={[{ key: 'gpt', models: ['gpt-5'] }]}
      models={['gpt-5']}
      candidates={[{ id: 1, name: 'Main', status: 1, models: 'gpt-5' }]}
      onClose={vi.fn()}
      onApply={vi.fn()}
      onDirtyChange={vi.fn()}
    />
  )
  await userEvent.click(screen.getByRole('button', { name: 'Select all' }))
  await userEvent.type(screen.getByRole('textbox', { name: 'Ratio' }), '0.7')
  const apply = screen.getByRole('button', { name: 'Apply to draft' })
  expect(apply).toBeEnabled()
  await userEvent.click(
    screen.getByRole('combobox', { name: 'Select channels to exclude' })
  )
  await userEvent.click(await screen.findByRole('option', { name: 'Main #1' }))
  await userEvent.tab()
  expect(screen.getByRole('alert')).toHaveTextContent(
    /blocked and original-price channels combined/
  )
  expect(apply).toBeDisabled()
})

it('prioritizes channel blocks when exact rules with different prices are merged into one family', async () => {
  const item = { scope: 'model' as const, channel_ids: [], ratio: '0.8' }
  const { post } = mountWorkspace('user', {
    config: {
      mode: 'discounts',
      revision: 7,
      items: [
        { ...item, model: 'gpt-5', excluded_channel_ids: [1] },
        { ...item, model: 'gpt-6', original_price_channel_ids: [1, 2, 99] },
      ],
    },
    families: [{ key: 'gpt', models: ['gpt-5', 'gpt-6'] }],
    candidates: [
      { id: 1, name: 'Main', status: 1, models: 'gpt-5,gpt-6' },
      { id: 2, name: 'Backup', status: 1, models: 'gpt-5,gpt-6' },
    ],
  })
  await userEvent.click(
    await screen.findByRole('button', { name: 'Batch discounts' })
  )
  const modal = within(screen.getByRole('dialog'))
  await userEvent.click(modal.getByRole('button', { name: 'Select all' }))
  await userEvent.type(modal.getByRole('textbox', { name: 'Ratio' }), '0.7')
  await userEvent.click(modal.getByRole('button', { name: 'Apply to draft' }))
  const confirm = await screen.findByRole('alertdialog')
  expect(confirm).toHaveTextContent(/#1 will be blocked for the whole family/)
  expect(confirm).toHaveTextContent(
    /#2 will use the original price for the whole family/
  )
  expect(confirm).toHaveTextContent(/#99 no longer serve this family/)
  await userEvent.click(
    within(confirm).getByRole('button', { name: 'Continue' })
  )
  const items = [
    {
      scope: 'family',
      model: 'gpt',
      channel_ids: [],
      ratio: '0.7',
      excluded_channel_ids: [1],
      original_price_channel_ids: [2],
    },
  ]
  vi.spyOn(api, 'put').mockResolvedValue({
    data: { success: true, data: { revision: 8, mode: 'discounts', items } },
  })
  await userEvent.click(screen.getByRole('button', { name: 'Save changes' }))
  await waitFor(() =>
    expect(post).toHaveBeenCalledWith('/api/realtime-pricing/user/2/preview', {
      mode: 'discounts',
      items,
    })
  )
})

it('reports changes to exclusions alone in the history of an all-channel rule', async () => {
  const item = {
    scope: 'family' as const,
    model: 'gpt',
    channel_ids: [],
    ratio: '0.8',
  }
  mountWorkspace('organization', {
    history: [
      {
        id: 2,
        revision: 3,
        operator_id: 1,
        created_at: 2,
        mode: 'discounts',
        previous_mode: 'discounts',
        items: [{ ...item, original_price_channel_ids: [1] }],
        previous_items: [{ ...item, original_price_channel_ids: [2] }],
      },
      {
        id: 1,
        revision: 2,
        operator_id: 1,
        created_at: 1,
        mode: 'discounts',
        previous_mode: 'discounts',
        items: [{ ...item, excluded_channel_ids: [1] }],
        previous_items: [{ ...item, excluded_channel_ids: [2] }],
      },
    ],
  })
  await userEvent.click(
    await screen.findByRole('button', { name: 'Configuration history' })
  )
  const [original, entry] = await screen.findAllByRole('article')
  expect(original).toHaveTextContent('Channels excluded from discounts: B #1')
  expect(original).toHaveTextContent('Discount exclusions removed: C #2')
  expect(original).not.toHaveTextContent('No pricing changes')
  expect(entry).toHaveTextContent(/Blocked channels: B #1/)
  expect(entry).toHaveTextContent(/Unblocked channels: C #2/)
  expect(entry).not.toHaveTextContent('No pricing changes')
})

it('restores the saved organization channel rules only after confirming the switch back', async () => {
  const channels = [{ model: 'A', ratio: '0.9', channel_ids: [2] }]
  const { post, workspace } = mountWorkspace('organization', {
    families: [],
    config: {
      mode: 'discounts',
      revision: 7,
      items: [{ scope: 'model', model: 'A', ratio: '0.8', channel_ids: [] }],
      inactive_items: channels,
    },
  })
  const put = vi.spyOn(api, 'put').mockResolvedValue({
    data: {
      success: true,
      data: {
        revision: 8,
        mode: 'channels',
        items: channels,
        inactive_items: workspace.config.items,
      },
    },
  })
  expect(
    await screen.findByRole('radio', { name: 'All channels' })
  ).toBeChecked()
  await userEvent.click(
    screen.getByRole('radio', { name: 'Selected channels' })
  )
  const switchMode = await screen.findByRole('alertdialog', {
    name: 'Switch to selected channels?',
  })
  expect(screen.queryByText('C #2')).not.toBeInTheDocument()
  await userEvent.click(
    within(switchMode).getByRole('button', { name: 'Confirm switch' })
  )
  expect(put).not.toHaveBeenCalled()
  expect(screen.getByRole('radio', { name: 'Selected channels' })).toBeChecked()
  expect(screen.getByText('C #2')).toBeVisible()
  expect(
    screen.queryByRole('button', { name: 'Batch discounts' })
  ).not.toBeInTheDocument()
  await userEvent.click(screen.getByRole('button', { name: 'Save changes' }))
  const confirmation = await screen.findByRole('alertdialog', {
    name: 'Switch pricing mode?',
  })
  expect(post).toHaveBeenCalledWith(
    '/api/realtime-pricing/organization/2/preview',
    {
      mode: 'channels',
      items: channels,
    }
  )
  expect(put).not.toHaveBeenCalled()
  await userEvent.click(
    within(confirmation).getByRole('button', { name: 'Continue' })
  )
  await waitFor(() =>
    expect(put).toHaveBeenCalledWith('/api/realtime-pricing/organization/2', {
      expected_revision: 7,
      mode: 'channels',
      items: channels,
    })
  )
})

it('requires confirmation before a family replaces an overlapping exact discount', async () => {
  const { post } = mountWorkspace('user', {
    families: [{ key: 'gpt', models: ['gpt-5'] }],
    candidates: [{ id: 1, name: 'Main', status: 1, models: 'gpt-5' }],
    config: {
      mode: 'discounts',
      revision: 7,
      items: [
        { scope: 'model', model: 'gpt-5', ratio: '0.8', channel_ids: [] },
      ],
    },
  })
  await userEvent.click(
    await screen.findByRole('button', { name: 'Batch discounts' })
  )
  const dialog = within(screen.getByRole('dialog'))
  await userEvent.click(
    dialog.getByRole('combobox', { name: 'Select model families' })
  )
  await userEvent.click(await screen.findByRole('option', { name: 'GPT' }))
  await userEvent.tab()
  await userEvent.type(dialog.getByRole('textbox', { name: 'Ratio' }), '0.7')
  await userEvent.click(dialog.getByRole('button', { name: 'Apply to draft' }))
  const confirmation = await screen.findByRole('alertdialog', {
    name: 'Replace matching rules?',
  })
  expect(confirmation).toHaveTextContent('gpt-5')
  await userEvent.click(
    within(confirmation).getByRole('button', { name: 'Continue' })
  )
  expect(await screen.findByText('0.7× · 30% discount')).toBeVisible()
  expect(screen.queryByText('0.8× · 20% discount')).not.toBeInTheDocument()
  expect(post).not.toHaveBeenCalled()
})

it('keeps an unsaved family rate when switching is cancelled and identifies the earlier mode in history', async () => {
  const family = {
    scope: 'family' as const,
    model: 'gpt',
    ratio: '0.8',
    channel_ids: [],
  }
  mountWorkspace('user', {
    families: [{ key: 'gpt', models: ['gpt-5'] }],
    config: { mode: 'discounts', revision: 7, items: [family] },
    history: [
      {
        id: 1,
        operator_id: 1,
        created_at: 1,
        revision: 7,
        mode: 'discounts',
        previous_mode: 'channels',
        items: [family],
        previous_items: [{ model: 'A', ratio: '1', channel_ids: [1] }],
      },
    ],
  })
  await userEvent.click(await screen.findByRole('button', { name: 'Edit' }))
  const ratio = screen.getByRole('textbox', { name: 'Ratio' })
  await userEvent.clear(ratio)
  await userEvent.type(ratio, '0.9')
  await userEvent.click(screen.getByRole('button', { name: 'Apply to draft' }))
  await userEvent.click(
    screen.getByRole('radio', { name: 'Selected channels' })
  )
  const discard = await screen.findByRole('alertdialog', {
    name: 'Switch to selected channels?',
  })
  expect(discard).toHaveTextContent(/discards unsaved changes/)
  await userEvent.click(within(discard).getByRole('button', { name: 'Cancel' }))
  expect(screen.getByRole('radio', { name: 'All channels' })).toBeChecked()
  expect(screen.getByText('0.9× · 10% discount')).toBeVisible()
  await userEvent.click(
    screen.getByRole('button', { name: 'Configuration history' })
  )
  const entry = within(screen.getByRole('article'))
  expect(entry.getByText(/Selected channels → All channels/)).toBeVisible()
  expect(entry.getByText(/GPT family/)).toBeVisible()
  expect(entry.queryByText(/Channels removed/)).not.toBeInTheDocument()
})

it('searches organization channels by name and applies the selection and ratio', async () => {
  const apply = vi.fn()
  render(
    <PricingRuleDialog
      rule={{ model: 'A', ratio: '1', channel_ids: [1] }}
      creating={false}
      models={['A']}
      candidates={candidates}
      onApply={apply}
      onClose={vi.fn()}
      onDirtyChange={vi.fn()}
    />
  )
  const dialog = screen.getByRole('dialog')
  expect(
    within(dialog).queryByLabelText('Search channels')
  ).not.toBeInTheDocument()
  expect(
    within(dialog).queryByRole('button', { name: 'Select matching channels' })
  ).not.toBeInTheDocument()
  expect(
    within(dialog).queryByRole('button', { name: 'Clear' })
  ).not.toBeInTheDocument()

  const channels = within(dialog).getByRole('combobox', {
    name: 'Applicable channels',
  })
  const trigger = within(dialog).getByRole('button', {
    name: 'Applicable channels',
  })
  expect(trigger).toBeVisible()
  expect(trigger).toHaveAttribute('aria-expanded', 'false')
  await userEvent.click(trigger)
  expect(trigger).toHaveAttribute('aria-expanded', 'true')
  expect(await screen.findByRole('option', { name: 'B #1' })).toHaveAttribute(
    'aria-selected',
    'true'
  )
  expect(channels).toHaveFocus()
  expect(screen.queryByRole('option', { name: 'D #3' })).not.toBeInTheDocument()
  await userEvent.type(channels, 'c')
  expect(screen.queryByRole('option', { name: 'B #1' })).not.toBeInTheDocument()
  await userEvent.click(await screen.findByRole('option', { name: 'C #2' }))
  await userEvent.clear(screen.getByLabelText('Ratio'))
  await userEvent.type(screen.getByLabelText('Ratio'), '5')
  await userEvent.click(screen.getByRole('button', { name: 'Apply to draft' }))
  expect(apply).toHaveBeenCalledWith(
    { model: 'A', ratio: '5', channel_ids: [1, 2] },
    expect.anything()
  )
})

it('blocks saving an inline rule with excess precision or no channels', async () => {
  mountWorkspace()
  await userEvent.click(await screen.findByRole('button', { name: 'Edit' }))
  const ratio = screen.getByRole('textbox', { name: 'Ratio' })
  expect(ratio).toHaveFocus()
  await userEvent.clear(ratio)
  await userEvent.type(ratio, '0.001')
  expect(ratio).toHaveAttribute('aria-invalid', 'true')
  const save = screen.getByRole('button', { name: 'Save changes' })
  expect(save).toBeDisabled()
  await userEvent.clear(ratio)
  await userEvent.type(ratio, '0.01')
  expect(save).toBeEnabled()
  await userEvent.click(
    screen.getByRole('combobox', { name: 'Applicable channels' })
  )
  await userEvent.click(
    await screen.findByRole('option', { name: 'B #1', selected: true })
  )
  await userEvent.tab()
  expect(screen.getByText('Please select at least one channel')).toBeVisible()
  expect(save).toBeDisabled()
  await userEvent.click(screen.getByRole('button', { name: 'Cancel' }))
  expect(screen.getByText('B #1')).toBeVisible()
  expect(save).toBeDisabled()
})

it('deletes an explicit base-price rule only after confirmation and submits the subject revision', async () => {
  mountWorkspace()
  const put = vi.spyOn(api, 'put').mockResolvedValue({
    data: { success: true, data: { revision: 8, items: [] } },
  })
  await userEvent.click(await screen.findByRole('button', { name: 'Delete' }))
  expect(put).not.toHaveBeenCalled()
  expect(
    await screen.findByText(
      'After saving, this model inherits the organization rule if one exists. Otherwise it uses default pricing and routing.'
    )
  ).toBeVisible()
  await userEvent.click(await screen.findByRole('button', { name: 'Continue' }))
  await userEvent.click(screen.getByRole('button', { name: 'Save changes' }))
  await waitFor(() =>
    expect(put).toHaveBeenCalledWith('/api/realtime-pricing/user/2', {
      expected_revision: 7,
      items: [],
    })
  )
})

it('keeps the inline edit when a concurrent save returns a revision conflict', async () => {
  mountWorkspace()
  vi.spyOn(api, 'put').mockResolvedValue({
    data: {
      success: false,
      code: 'RESELLER_REVISION_CONFLICT',
      data: { revision: 8 },
    },
  })
  await userEvent.click(await screen.findByRole('button', { name: 'Edit' }))
  await userEvent.clear(screen.getByRole('textbox', { name: 'Ratio' }))
  await userEvent.type(screen.getByRole('textbox', { name: 'Ratio' }), '0.7')
  await userEvent.click(screen.getByRole('button', { name: 'Save changes' }))
  expect(
    await screen.findByText(
      'Configuration changed on the server (revision 8). Your draft is preserved.'
    )
  ).toBeVisible()
  expect(screen.getByRole('textbox', { name: 'Ratio' })).toHaveValue('0.7')
  expect(screen.getByText('B #1')).toBeVisible()
  expect(
    screen.getByRole('button', { name: 'Reload configuration' })
  ).toBeVisible()
})

it('keeps pricing guidance behind a disclosure and migration status visible', async () => {
  mountWorkspace('organization', { phase: 'legacy' })
  const rules = await screen.findByRole('button', { name: 'Pricing rules' })
  expect(rules).toHaveAttribute('aria-expanded', 'false')
  expect(
    screen.queryByText(/^A model with an enabled pricing rule/)
  ).not.toBeInTheDocument()
  expect(
    screen.getByRole('button', { name: 'Freeze legacy consumption pricing' })
  ).toBeVisible()
  await userEvent.click(rules)
  expect(
    screen.getByText(/^A model with an enabled pricing rule/)
  ).toBeVisible()
})

it('shows organization defaults without requesting a member', async () => {
  const { post } = mountWorkspace('organization')
  expect(
    await screen.findByRole('heading', {
      name: 'Organization default discounts',
    })
  ).toBeVisible()
  await waitFor(() =>
    expect(post).toHaveBeenCalledWith(
      '/api/realtime-pricing/organization/2/preview',
      { items: [{ model: 'A', ratio: '1', channel_ids: [1] }] }
    )
  )
  expect(screen.queryByRole('combobox')).not.toBeInTheDocument()
  expect(screen.queryByRole('switch')).not.toBeInTheDocument()
  expect(screen.queryByText(/User revision/)).not.toBeInTheDocument()
})

it('blocks real navigation with a draft and supports staying then leaving', async () => {
  mountWorkspace()
  await userEvent.click(await screen.findByRole('button', { name: 'Delete' }))
  await userEvent.click(await screen.findByRole('button', { name: 'Continue' }))
  await userEvent.click(screen.getByRole('link', { name: 'Leave page' }))
  await userEvent.click(await screen.findByRole('button', { name: 'Stay' }))
  expect(screen.getByRole('button', { name: 'Save changes' })).toBeEnabled()
  await userEvent.click(screen.getByRole('link', { name: 'Leave page' }))
  await userEvent.click(await screen.findByRole('button', { name: /^Leave$/ }))
  expect(await screen.findByText('Destination')).toBeVisible()
})

it('shows discount and markup meaning while editing', async () => {
  render(
    <PricingRuleDialog
      rule={{ model: 'A', ratio: '1', channel_ids: [1] }}
      creating={false}
      models={['A']}
      candidates={candidates}
      onApply={vi.fn()}
      onClose={vi.fn()}
      onDirtyChange={vi.fn()}
    />
  )
  await userEvent.clear(screen.getByLabelText('Ratio'))
  await userEvent.type(screen.getByLabelText('Ratio'), '0.8')
  expect(await screen.findByText('0.8× · 20% discount')).toBeVisible()
  await userEvent.clear(screen.getByLabelText('Ratio'))
  await userEvent.type(screen.getByLabelText('Ratio'), '1.5')
  expect(await screen.findByText('1.5× · 50% markup')).toBeVisible()
})

it('keeps a no-op edit clean even when decimal spelling changes', async () => {
  mountWorkspace('user', {
    config: {
      revision: 7,
      items: [
        { model: 'A', ratio: '0.8', channel_ids: [1] },
        { model: 'other', ratio: '1', channel_ids: [3] },
      ],
    },
  })
  await userEvent.click(
    (await screen.findAllByRole('button', { name: 'Edit' }))[0]
  )
  await userEvent.clear(screen.getByLabelText('Ratio'))
  await userEvent.type(screen.getByLabelText('Ratio'), '0.80')
  expect(screen.getByRole('button', { name: 'Save changes' })).toBeDisabled()
})

it('opens an already configured model in its existing row via the keyboard', async () => {
  mountWorkspace()
  const model = await screen.findByRole('combobox', { name: 'Add model' })
  const row = screen.getByRole('row', { name: /^A / })
  await userEvent.type(model, 'A')
  expect(
    within(await screen.findByRole('option', { name: /^A/ })).getByText(
      'Configured'
    )
  ).toBeVisible()
  await userEvent.keyboard('{ArrowDown}{Enter}')
  expect(within(row).getByRole('textbox', { name: 'Ratio' })).toHaveValue('1')
  expect(screen.getAllByRole('row', { name: /^A / })).toHaveLength(1)
  expect(screen.getByRole('button', { name: 'Save changes' })).toBeDisabled()
})

it('shows ratio and channel changes with the operator in immutable history', async () => {
  mountWorkspace('organization', {
    history: [
      {
        id: 1,
        revision: 2,
        operator_id: 1,
        operator_name: 'operator',
        created_at: 1,
        items: [{ model: 'A', ratio: '1.5', channel_ids: [2] }],
        previous_items: [{ model: 'A', ratio: '0.8', channel_ids: [1] }],
      },
    ],
  })
  await userEvent.click(
    await screen.findByRole('button', { name: 'Configuration history' })
  )
  expect(screen.getByText(/Channels added: C #2/)).toBeVisible()
  expect(screen.getByText(/Channels removed: B #1/)).toBeVisible()
  expect(screen.getByText(/1.5× · 50% markup/)).toBeVisible()
  expect(screen.getByText(/operator/)).toBeVisible()
})

it('finds organization channels by #ID and keeps existing selections', async () => {
  const apply = vi.fn()
  render(
    <PricingRuleDialog
      rule={{ model: 'A', ratio: '1', channel_ids: [1] }}
      creating={false}
      models={['A']}
      candidates={candidates}
      onApply={apply}
      onClose={vi.fn()}
      onDirtyChange={vi.fn()}
    />
  )
  const channels = screen.getByRole('combobox', { name: 'Applicable channels' })
  await userEvent.type(channels, '#999')
  expect(await screen.findByText('No matching items')).toBeVisible()
  await userEvent.clear(channels)
  await userEvent.type(channels, '#2')
  expect(await screen.findByRole('option', { name: 'C #2' })).toBeVisible()
  expect(screen.getByText('B #1')).toBeVisible()
  await userEvent.keyboard('{ArrowDown}{Enter}')
  expect(apply).not.toHaveBeenCalled()
  await userEvent.click(screen.getByRole('button', { name: 'Apply to draft' }))
  expect(apply).toHaveBeenCalledWith(
    expect.objectContaining({ channel_ids: [1, 2] }),
    expect.anything()
  )
})

it('saves a keyboard-disabled personal rule with its original ratio and channels', async () => {
  const { workspace } = mountWorkspace()
  const disabledRule = { ...workspace.config.items[0], disabled: true }
  const put = vi.spyOn(api, 'put').mockResolvedValue({
    data: { success: true, data: { revision: 8, items: [disabledRule] } },
  })
  const toggle = await screen.findByRole('switch', {
    name: 'Enable personal pricing for A',
  })
  expect(toggle).toBeChecked()
  toggle.focus()
  await userEvent.keyboard(' ')
  expect(toggle).not.toBeChecked()
  expect(screen.getByText('Disabled')).toBeVisible()
  expect(screen.getByText('Inherited')).toBeVisible()
  await userEvent.click(screen.getByRole('button', { name: 'Save changes' }))
  await waitFor(() =>
    expect(put).toHaveBeenCalledWith('/api/realtime-pricing/user/2', {
      expected_revision: 7,
      items: [disabledRule],
    })
  )
  expect(toggle).not.toBeChecked()
})

it('refreshes the server revision without overwriting a draft or silently rebasing its save', async () => {
  const { client, get, workspace } = mountWorkspace()
  await userEvent.click(await screen.findByRole('button', { name: 'Delete' }))
  await userEvent.click(await screen.findByRole('button', { name: 'Continue' }))
  get.mockResolvedValue({
    data: {
      success: true,
      data: {
        ...workspace,
        config: { revision: 8, items: workspace.config.items },
      },
    },
  })
  await client.invalidateQueries({ queryKey: ['realtime-pricing'] })
  expect(
    await screen.findByText(
      'Configuration changed on the server (revision 8). Your draft is preserved.'
    )
  ).toBeVisible()
  expect(screen.getByText('No models configured')).toBeVisible()
  const put = vi.spyOn(api, 'put').mockResolvedValue({
    data: { success: true, data: { revision: 9, items: [] } },
  })
  await userEvent.click(screen.getByRole('button', { name: 'Save changes' }))
  await waitFor(() =>
    expect(put).toHaveBeenCalledWith(
      '/api/realtime-pricing/user/2',
      expect.objectContaining({ expected_revision: 7 })
    )
  )
})

it('renders Chinese discount meaning and responds when the language changes', async () => {
  render(
    <PricingRuleDialog
      rule={{ model: 'A', ratio: '0.8', channel_ids: [1] }}
      creating={false}
      models={['A']}
      candidates={candidates}
      onApply={vi.fn()}
      onClose={vi.fn()}
      onDirtyChange={vi.fn()}
    />
  )
  i18next.addResourceBundle('zh', 'translation', zhLocale.translation)
  await i18next.changeLanguage('zh')
  expect(await screen.findByText('0.8× · 8 折')).toBeVisible()
  await i18next.changeLanguage('en')
  expect(await screen.findByText('0.8× · 20% discount')).toBeVisible()
})

it('hides cached editing controls after a permission rejection', async () => {
  const { client, get } = mountWorkspace()
  await screen.findByRole('combobox', { name: 'Add model' })
  get.mockRejectedValue({ response: { status: 403 } })
  await client.invalidateQueries({ queryKey: ['realtime-pricing'] })
  expect(await screen.findByRole('alert')).toHaveTextContent(
    'You do not have permission to manage realtime pricing.'
  )
  expect(
    screen.queryByRole('combobox', { name: 'Add model' })
  ).not.toBeInTheDocument()
})

it('retries an initial loading failure without presenting an empty editable configuration', async () => {
  const { get, workspace } = mountWorkspace('user', {}, new Error('offline'))
  expect(await screen.findByRole('alert')).toHaveTextContent(
    'Failed to load data'
  )
  expect(
    screen.queryByRole('combobox', { name: 'Add model' })
  ).not.toBeInTheDocument()
  get.mockResolvedValue({ data: { success: true, data: workspace } })
  await userEvent.click(screen.getByRole('button', { name: 'Retry' }))
  expect(
    await screen.findByRole('combobox', { name: 'Add model' })
  ).toBeEnabled()
})

it('does not carry a discarded draft into another subject', async () => {
  mountWorkspace()
  await userEvent.click(await screen.findByRole('button', { name: 'Delete' }))
  await userEvent.click(await screen.findByRole('button', { name: 'Continue' }))
  await userEvent.click(screen.getByRole('link', { name: 'Switch subject' }))
  await userEvent.click(await screen.findByRole('button', { name: /^Leave$/ }))
  expect(await screen.findByRole('button', { name: 'Edit' })).toBeVisible()
  expect(screen.getByRole('button', { name: 'Save changes' })).toBeDisabled()
  expect(screen.queryByText('No models configured')).not.toBeInTheDocument()
})

it('protects unsaved modal input when Escape is pressed and preserves input on cancel', async () => {
  const close = vi.fn()
  render(
    <PricingRuleDialog
      rule={{ model: 'A', ratio: '1', channel_ids: [1] }}
      creating={false}
      models={['A']}
      candidates={candidates}
      onApply={vi.fn()}
      onClose={close}
      onDirtyChange={vi.fn()}
    />
  )
  await userEvent.clear(screen.getByLabelText('Ratio'))
  await userEvent.type(screen.getByLabelText('Ratio'), '0.9')
  await userEvent.keyboard('{Escape}')
  expect(await screen.findByText('Discard this rule edit?')).toBeVisible()
  await userEvent.click(screen.getByRole('button', { name: 'Cancel' }))
  expect(screen.getByLabelText('Ratio')).toHaveValue('0.9')
  expect(close).not.toHaveBeenCalled()
})

it('hides the legacy editor after activation and protects the pricing page draft when returning to the list', async () => {
  mountWorkspace('user', {}, undefined, true)
  await userEvent.click(
    await screen.findByRole('button', { name: 'Open menu' })
  )
  await userEvent.click(
    await screen.findByRole('menuitem', { name: 'Personal ratio' })
  )
  await userEvent.click(await screen.findByRole('button', { name: 'Delete' }))
  expect(
    screen.queryByText(
      'Ratios must be greater than 0 and at most 2, with up to six decimal places. Missing ratios use 1.'
    )
  ).not.toBeInTheDocument()
  await userEvent.click(await screen.findByRole('button', { name: 'Continue' }))
  await userEvent.click(screen.getByRole('link', { name: 'Back to list' }))
  expect(await screen.findByRole('alertdialog')).toHaveTextContent(
    'You have unsaved changes'
  )
  await userEvent.click(screen.getByRole('button', { name: 'Stay' }))
  expect(screen.getByRole('button', { name: 'Save changes' })).toBeEnabled()
  await userEvent.click(screen.getByRole('link', { name: 'Back to list' }))
  await userEvent.click(await screen.findByRole('button', { name: /^Leave$/ }))
  expect(
    await screen.findByRole('heading', { name: 'Users and permissions' })
  ).toBeVisible()
})

it('retains ratio, availability and editing actions in the mobile card layout', async () => {
  const width = window.innerWidth
  Object.defineProperty(window, 'innerWidth', {
    configurable: true,
    value: 390,
  })
  try {
    mountWorkspace('user', {
      config: {
        revision: 7,
        items: [{ model: 'A', ratio: '0.8', channel_ids: [1, 99] }],
      },
    })
    await waitFor(() =>
      expect(screen.getByText('Some channels unavailable')).toBeVisible()
    )
    expect(screen.getByText('0.8× · 20% discount')).toBeVisible()
    expect(
      screen.queryByRole('columnheader', { name: 'Status' })
    ).not.toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: 'Edit' }))
    expect(screen.getByLabelText('Ratio')).toHaveValue('0.8')
  } finally {
    Object.defineProperty(window, 'innerWidth', {
      configurable: true,
      value: width,
    })
  }
})

it('keeps the legacy draft protected when a clean realtime editor mounts after activation', async () => {
  const { get, client, workspace } = mountWorkspace(
    'user',
    { phase: 'legacy' },
    undefined,
    true
  )
  await userEvent.click(
    await screen.findByRole('button', { name: 'Open menu' })
  )
  await userEvent.click(
    await screen.findByRole('menuitem', { name: 'Personal ratio' })
  )
  const ratio = await screen.findByLabelText('Ratio for A channel 1')
  await userEvent.clear(ratio)
  await userEvent.type(ratio, '0.9')
  get.mockResolvedValue({
    data: { success: true, data: { ...workspace, phase: 'active' } },
  })
  await client.invalidateQueries({ queryKey: ['realtime-pricing'] })
  await waitFor(() =>
    expect(screen.getByRole('combobox', { name: 'Add model' })).toBeEnabled()
  )
  await userEvent.click(screen.getByRole('link', { name: 'Back to list' }))
  expect(await screen.findByRole('alertdialog')).toHaveTextContent(
    'You have unsaved changes'
  )
})

it('does not describe an unknown preview source as system default', async () => {
  const { post, client } = mountWorkspace('organization')
  await screen.findByText('Organization revision 1')
  post.mockResolvedValue({
    data: {
      success: true,
      data: {
        rows: [
          {
            model: 'A',
            channel_id: 1,
            ratio: '1',
            source: 'future-source',
            unavailable: true,
          },
        ],
        user_revision: 7,
        organization_revision: 1,
        user_id: 4,
        organization_id: 2,
        generated_at: 1,
      },
    },
  })
  await client.invalidateQueries({ queryKey: ['realtime-preview'] })
  expect(await screen.findByText('Unknown pricing source')).toBeVisible()
  expect(screen.getByText('Unavailable')).toBeVisible()
  expect(screen.queryByText('System default')).not.toBeInTheDocument()
})

it('warns before saving personal selections blocked by the organization even if other channels work', async () => {
  const { post } = mountWorkspace('user', {
    candidates: [
      { ...candidates[0], organization_blocked_models: ['A'] },
      ...candidates.slice(1),
    ],
    families: [],
    config: {
      revision: 7,
      mode: 'channels',
      items: [{ model: 'A', ratio: '0.8', channel_ids: [1, 2] }],
    },
  })
  const blocked = { excluded: true, unavailable: true, source: '', ratio: '' }
  post.mockResolvedValue({
    data: {
      success: true,
      data: {
        rows: [
          { model: 'A', channel_id: 1, ...blocked },
          { model: 'A', channel_id: 2, source: 'user', ratio: '0.7' },
          { model: 'other', channel_id: 3, ...blocked },
        ],
      },
    },
  })
  const put = vi.spyOn(api, 'put').mockResolvedValue({
    data: { success: true, data: { revision: 8, items: [] } },
  })
  expect(
    await screen.findByText('B #1 · Blocked by organization')
  ).toBeVisible()
  expect(screen.getByText('Some channels unavailable')).toBeVisible()
  await userEvent.click(await screen.findByRole('button', { name: 'Edit' }))
  await userEvent.click(
    screen.getByRole('combobox', { name: 'Applicable channels' })
  )
  expect(
    await screen.findByRole('option', { name: 'B #1' })
  ).toHaveAccessibleDescription('Blocked by organization')
  await userEvent.tab()
  const ratio = screen.getByRole('textbox', { name: 'Ratio' })
  await userEvent.clear(ratio)
  await userEvent.type(ratio, '0.7')
  await userEvent.click(screen.getByRole('button', { name: 'Save changes' }))
  const confirmation = await screen.findByRole('alertdialog')
  expect(confirmation).toHaveTextContent(
    'The organization blocks these selected channels'
  )
  expect(confirmation).toHaveTextContent('A · B #1')
  expect(confirmation).not.toHaveTextContent(/C #2|D #3|No eligible channels/)
  await userEvent.click(
    within(confirmation).getByRole('button', { name: 'Cancel' })
  )
  expect(put).not.toHaveBeenCalled()
})

it('requires confirmation before saving a draft with no eligible channels', async () => {
  const { post } = mountWorkspace('user')
  post.mockResolvedValue({
    data: {
      success: true,
      data: { rows: [], unavailable_models: ['A'] },
    },
  })
  const put = vi.spyOn(api, 'put').mockResolvedValue({
    data: { success: true, data: { revision: 8, items: [] } },
  })
  await userEvent.click(await screen.findByRole('button', { name: 'Edit' }))
  const ratio = screen.getByRole('textbox', { name: 'Ratio' })
  await userEvent.clear(ratio)
  await userEvent.type(ratio, '0.7')
  await userEvent.click(screen.getByRole('button', { name: 'Save changes' }))
  const confirmation = await screen.findByRole('alertdialog')
  expect(confirmation).toHaveTextContent('No eligible channels for A')
  expect(put).not.toHaveBeenCalled()
  await userEvent.click(
    within(confirmation).getByRole('button', { name: 'Continue' })
  )
  await waitFor(() => expect(put).toHaveBeenCalledTimes(1))
})

it('shows group availability and confirms a change that blocks one organization group', async () => {
  const { post, client } = mountWorkspace('organization')
  await screen.findByText('Organization revision 1')
  post.mockResolvedValue({
    data: {
      success: true,
      data: {
        rows: [],
        group_status: [
          { model: 'A', group: 'default', available: true },
          { model: 'A', group: 'partner', available: false },
        ],
        organization_revision: 1,
        organization_id: 2,
        generated_at: 1,
      },
    },
  })
  await client.invalidateQueries({ queryKey: ['realtime-preview'] })
  expect(
    await screen.findByRole('row', { name: /A partner Unavailable/ })
  ).toBeVisible()
  expect(screen.getByRole('row', { name: /A default Effective/ })).toBeVisible()

  const put = vi.spyOn(api, 'put')
  await userEvent.click(await screen.findByRole('button', { name: 'Edit' }))
  const dialog = screen.getByRole('dialog')
  const ratio = within(dialog).getByLabelText('Ratio')
  await userEvent.clear(ratio)
  await userEvent.type(ratio, '0.8')
  await userEvent.click(
    within(dialog).getByRole('button', { name: 'Apply to draft' })
  )
  await userEvent.click(screen.getByRole('button', { name: 'Save changes' }))
  expect(await screen.findByRole('alertdialog')).toHaveTextContent(
    'No eligible channels for A (partner)'
  )
  expect(put).not.toHaveBeenCalled()
})
