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
import { render, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, expect, it, vi } from 'vitest'

import { api } from '@/lib/api'

import { SettingsPageProvider } from '../../components/settings-page-context'
import { PerformanceSection } from '../performance-section'

afterEach(() => vi.restoreAllMocks())

const defaults = {
  'performance_setting.disk_cache_enabled': true,
  'performance_setting.disk_cache_threshold_mb': 10,
  'performance_setting.disk_cache_max_size_mb': 1024,
  'performance_setting.disk_cache_path': '',
  'performance_setting.monitor_enabled': true,
  'performance_setting.monitor_cpu_threshold': 90,
  'performance_setting.monitor_memory_threshold': 90,
  'performance_setting.monitor_disk_threshold': 95,
  'performance_setting.monitor_disk_path': '/srv/data',
}

function renderPerformance(values = defaults) {
  const actions = document.createElement('div')
  const view = render(
    <QueryClientProvider client={new QueryClient()}>
      <SettingsPageProvider actionsContainer={actions}>
        <PerformanceSection defaultValues={values} />
      </SettingsPageProvider>
    </QueryClientProvider>
  )
  view.container.appendChild(actions)
}

it('shows the saved and previewed deployment disks independently in Docker', async () => {
  const user = userEvent.setup()
  const space = {
    total: 500_000_000_000,
    free: 375_000_000_000,
    used: 125_000_000_000,
    used_percent: 25,
  }
  const get = vi.spyOn(api, 'get').mockImplementation(async (url) => ({
    data: url.endsWith('/deployment_disk')
      ? { success: true, data: { path: '/data', space } }
      : {
          success: true,
          data: {
            config: { is_running_in_container: true },
            deployment_disk: { path: '/srv/data', space },
          },
        },
  }))
  renderPerformance()
  await screen.findByText('/srv/data')
  expect(screen.getByRole('textbox', { name: 'Cache Directory' })).toBeEnabled()
  const path = screen.getByRole('textbox', { name: 'Deployment disk path' })
  await user.clear(path)
  await user.type(path, '/data')
  await user.click(screen.getByRole('button', { name: 'Check disk space' }))
  const preview = await screen.findByRole('region', {
    name: 'Disk path preview',
  })
  expect(within(preview).getByText('/data')).toBeVisible()
  expect(within(preview).getByText(/349\.25 GiB/)).toBeVisible()
  expect(screen.getByText('/srv/data')).toBeVisible()
  expect(get).toHaveBeenCalledWith(
    '/api/performance/deployment_disk',
    expect.objectContaining({ params: { path: '/data' } })
  )
})

it('shows a warning when the actual cache filesystem has zero free bytes', async () => {
  vi.spyOn(api, 'get').mockResolvedValue({
    data: {
      success: true,
      data: {
        disk_cache_info: {
          path: '/tmp/new-api-body-cache',
          file_count: 1,
          total_size: 1024,
        },
        disk_space_info: {
          total: 1073741824,
          free: 0,
          used: 1073741824,
          used_percent: 100,
        },
      },
    },
  })
  renderPerformance()
  expect(
    await screen.findByText('The cache filesystem has no available space.')
  ).toBeVisible()
})

it('saves the deployment path without changing the cache path', async () => {
  const user = userEvent.setup()
  vi.spyOn(api, 'get').mockResolvedValue({ data: { success: true, data: {} } })
  const patch = vi
    .spyOn(api, 'patch')
    .mockResolvedValue({ data: { success: true } })
  renderPerformance()
  const field = screen.getByRole('textbox', { name: 'Deployment disk path' })
  await user.clear(field)
  await user.type(field, '/data')
  await user.click(screen.getByRole('button', { name: 'Save Changes' }))
  await waitFor(() => {
    expect(patch).toHaveBeenCalledExactlyOnceWith('/api/option/performance', {
      options: { 'performance_setting.monitor_disk_path': '/data' },
    })
  })
})

it('submits the cache switch and path together and shows the failing field', async () => {
  const user = userEvent.setup()
  vi.spyOn(api, 'get').mockResolvedValue({ data: { success: true, data: {} } })
  const put = vi
    .spyOn(api, 'put')
    .mockResolvedValue({ data: { success: true } })
  const patch = vi.spyOn(api, 'patch').mockResolvedValue({
    data: {
      success: false,
      field: 'performance_setting.disk_cache_path',
      message: 'Cache directory is unavailable',
    },
  })
  renderPerformance({
    ...defaults,
    'performance_setting.disk_cache_enabled': false,
  })
  await user.click(screen.getByRole('switch', { name: 'Enable Disk Cache' }))
  const path = screen.getByRole('textbox', { name: 'Cache Directory' })
  await user.type(path, '/unmounted')
  await user.click(screen.getByRole('button', { name: 'Save Changes' }))
  expect(
    await screen.findByText('Cache directory is unavailable')
  ).toBeVisible()
  expect(path).toHaveValue('/unmounted')
  expect(patch).toHaveBeenCalledExactlyOnceWith('/api/option/performance', {
    options: {
      'performance_setting.disk_cache_enabled': 'true',
      'performance_setting.disk_cache_path': '/unmounted',
    },
  })
  expect(put).not.toHaveBeenCalled()
})

it('shows why a deployment path cannot be previewed and retains the active path', async () => {
  const user = userEvent.setup()
  vi.spyOn(api, 'get').mockImplementation(async (url) => ({
    data: url.endsWith('/deployment_disk')
      ? { success: false, message: 'Deployment disk directory is unavailable' }
      : { success: true, data: { deployment_disk: { path: '/srv/data' } } },
  }))
  renderPerformance()
  const field = screen.getByRole('textbox', { name: 'Deployment disk path' })
  await user.clear(field)
  await user.type(field, '/missing')
  await user.click(screen.getByRole('button', { name: 'Check disk space' }))
  const preview = await screen.findByRole('region', {
    name: 'Disk path preview',
  })
  expect(
    await within(preview).findByText('Deployment disk directory is unavailable')
  ).toBeVisible()
  expect(
    within(
      screen.getByRole('region', { name: 'Active deployment disk' })
    ).getByText('/srv/data')
  ).toBeVisible()
})

it('warns when the disk threshold is enabled and the saved deployment path is empty', async () => {
  vi.spyOn(api, 'get').mockResolvedValue({
    data: {
      success: true,
      data: {
        config: { monitor_enabled: true, monitor_disk_threshold: 95 },
        deployment_disk: { path: '' },
      },
    },
  })
  renderPerformance()
  const activeDisk = screen.getByRole('region', {
    name: 'Active deployment disk',
  })
  expect(await within(activeDisk).findByRole('alert')).toHaveTextContent(
    'Set a deployment disk path to enable disk overload protection.'
  )
})
