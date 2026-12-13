import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { render, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, expect, test, vi } from 'vitest'

import { api } from '@/lib/api'

import { FailureReportSettings } from '../failure-report-settings'

const verify = vi.hoisted(() => vi.fn())
vi.mock('@/features/auth/secure-verification', () => ({
  SecureVerificationDialog: () => null,
  useSecureVerification: () => ({
    requestVerification: verify,
    dialogProps: {},
  }),
}))

const internal = {
  region: 'cn-hongkong',
  bucket: 'test-reports',
  prefix: 'reports',
  endpoint: 'https://oss-cn-hongkong-internal.aliyuncs.com',
}
const external = {
  ...internal,
  endpoint: 'https://oss-cn-hongkong.aliyuncs.com',
  auth_mode: 'access_key',
  credentials_configured: true,
}
function renderArchive(oss: object, mode = 'off', deadline = 0) {
  const client = new QueryClient()
  const put = vi
    .spyOn(api, 'put')
    .mockResolvedValue({ data: { success: true } })
  verify.mockResolvedValue({ proof_token: 'one-time-proof' })
  render(
    <QueryClientProvider client={client}>
      <FailureReportSettings
        value={{ mode, directory: '/data', oss, oss_change_after: deadline }}
      />
    </QueryClientProvider>
  )
  const user = userEvent.setup()
  return {
    user,
    put,
    client,
    save: screen.getByRole('button', { name: 'Save changes' }),
  }
}

afterEach(() => {
  verify.mockReset()
  vi.restoreAllMocks()
})

test('switches a retained bucket to public access, verifies the change and clears both credentials', async () => {
  const { user, put, client, save } = renderArchive(
    internal,
    'off',
    4_102_444_800
  )
  expect(screen.getByLabelText('OSS internal endpoint')).toHaveValue(
    internal.endpoint
  )
  expect(screen.getByLabelText('Authentication method')).toHaveValue('ecs')
  expect(screen.getByLabelText('OSS bucket')).not.toHaveAttribute('readonly')
  await user.selectOptions(screen.getByLabelText('OSS network'), 'public')
  expect(screen.getByLabelText('OSS public endpoint')).toHaveValue(
    external.endpoint
  )
  await user.selectOptions(
    screen.getByLabelText('Report capture mode'),
    'errors'
  )
  const id = screen.getByLabelText('OSS access key ID')
  const secret = screen.getByLabelText('OSS access key secret')
  expect(secret).toHaveAttribute('type', 'password')
  await user.type(id, 'example-id')
  await user.click(save)
  expect(verify).not.toHaveBeenCalled()
  expect(put).not.toHaveBeenCalled()
  await user.type(secret, 'example-secret/+=')
  await user.click(save)
  await waitFor(() => expect(put).toHaveBeenCalledTimes(1))
  expect(verify).toHaveBeenCalledWith({
    scope: 'failure.report.settings.write',
  })
  const [url, request, config] = put.mock.calls[0]
  expect(url).toBe('/api/option/')
  expect(config?.headers?.['X-Security-Proof']).toBe('one-time-proof')
  expect(request).toMatchObject({ key: 'failure_report_setting.archive' })
  const payload = JSON.parse((request as { value: string }).value)
  expect(payload.mode).toBe('errors')
  expect(payload.oss).toEqual({
    ...internal,
    endpoint: external.endpoint,
    auth_mode: 'access_key',
    access_key_id: 'example-id',
    access_key_secret: 'example-secret/+=',
  })
  expect(id).toHaveValue('')
  expect(secret).toHaveValue('')
  expect(client.getMutationCache().getAll()).toHaveLength(0)
})

test('keeps saved credentials on a mode change and never submits display metadata', async () => {
  const { user, put, save } = renderArchive(external, 'errors')
  expect(screen.getByLabelText('OSS network')).toBeEnabled()
  expect(screen.getByLabelText('OSS access key ID')).toHaveValue('')
  await user.selectOptions(screen.getByLabelText('Report capture mode'), 'off')
  await user.click(save)
  await waitFor(() => expect(put).toHaveBeenCalledTimes(1))
  expect(
    JSON.parse((put.mock.calls[0][1] as { value: string }).value).oss
  ).toEqual({
    ...internal,
    endpoint: external.endpoint,
    auth_mode: 'access_key',
  })
})

test('rejects partial credential rotation and discards unsaved keys when switching back to ECS', async () => {
  const { user, put, save } = renderArchive(external)
  await user.type(screen.getByLabelText('OSS access key ID'), 'new-id')
  await user.click(save)
  expect(put).not.toHaveBeenCalled()
  await user.selectOptions(screen.getByLabelText('OSS network'), 'internal')
  expect(screen.queryByLabelText('OSS access key ID')).toBeNull()
  expect(screen.getByLabelText('Authentication method')).toHaveValue('ecs')
  verify.mockResolvedValueOnce(null)
  await user.click(save)
  await waitFor(() => expect(verify).toHaveBeenCalledTimes(1))
  expect(put).not.toHaveBeenCalled()
  await user.click(save)
  await waitFor(() => expect(put).toHaveBeenCalledTimes(1))
  expect(
    JSON.parse((put.mock.calls[0][1] as { value: string }).value).oss
  ).toEqual({
    ...internal,
    auth_mode: 'ecs',
  })
})

test('edits all four destination fields during retention with capture enabled and requires fresh keys', async () => {
  const { user, put, save } = renderArchive(external, 'errors', 4_102_444_800)
  const region = screen.getByLabelText('OSS region')
  const endpoint = screen.getByLabelText('OSS public endpoint')
  const bucket = screen.getByLabelText('OSS bucket')
  const prefix = screen.getByLabelText('OSS object prefix')
  await user.clear(region)
  await user.type(region, 'cn-beijing')
  expect(endpoint).toHaveValue('https://oss-cn-beijing.aliyuncs.com')
  expect(
    screen.getByText(/Enter both keys for the new OSS destination/)
  ).toBeVisible()
  await user.clear(bucket)
  await user.type(bucket, 'new-reports')
  await user.clear(prefix)
  await user.type(prefix, 'reports/next')
  await user.clear(endpoint)
  await user.paste('https://new-reports.oss-cn-beijing.aliyuncs.com/')
  await user.click(save)
  expect(verify).not.toHaveBeenCalled()
  expect(put).not.toHaveBeenCalled()
  const id = screen.getByLabelText('OSS access key ID')
  expect(id).toHaveAttribute('aria-invalid', 'true')
  await user.type(id, 'replacement-id')
  await user.type(
    screen.getByLabelText('OSS access key secret'),
    'replacement-secret'
  )
  await user.click(save)
  await waitFor(() => expect(put).toHaveBeenCalledTimes(1))
  const payload = JSON.parse((put.mock.calls[0][1] as { value: string }).value)
  expect(payload.mode).toBe('errors')
  expect(payload.oss).toEqual({
    region: 'cn-beijing',
    endpoint: 'https://oss-cn-beijing.aliyuncs.com',
    bucket: 'new-reports',
    prefix: 'reports/next',
    auth_mode: 'access_key',
    access_key_id: 'replacement-id',
    access_key_secret: 'replacement-secret',
  })
  expect(id).toHaveValue('')
})

test('rejects mismatched endpoints before verification and normalizes a matching bucket hostname', async () => {
  const { user, put, save } = renderArchive(external)
  const endpoint = screen.getByLabelText('OSS public endpoint')
  for (const invalid of [
    'http://oss-cn-hongkong.aliyuncs.com',
    'https://oss-cn-hongkong.aliyuncs.com.example.org',
    'https://oss-cn-beijing.aliyuncs.com',
    'https://other.oss-cn-hongkong.aliyuncs.com',
    internal.endpoint,
  ]) {
    await user.clear(endpoint)
    await user.paste(invalid)
    await user.click(save)
    expect(endpoint).toHaveAttribute('aria-invalid', 'true')
    expect(verify).not.toHaveBeenCalled()
    expect(put).not.toHaveBeenCalled()
  }
  await user.clear(endpoint)
  await user.paste('test-reports.oss-cn-hongkong.aliyuncs.com')
  await user.click(save)
  await waitFor(() => expect(put).toHaveBeenCalledTimes(1))
  expect(endpoint).toHaveValue(external.endpoint)
  const payload = JSON.parse((put.mock.calls[0][1] as { value: string }).value)
  expect(payload.oss).toEqual({
    ...internal,
    endpoint: external.endpoint,
    auth_mode: 'access_key',
  })
})

test('changing an existing internal destination requires verification even during capture', async () => {
  const { user, put, save } = renderArchive(internal, 'errors')
  await user.type(screen.getByLabelText('OSS object prefix'), '/next')
  await user.click(save)
  await waitFor(() => expect(put).toHaveBeenCalledTimes(1))
  expect(verify).toHaveBeenCalledWith({
    scope: 'failure.report.settings.write',
  })
  expect(put.mock.calls[0][2]?.headers?.['X-Security-Proof']).toBe(
    'one-time-proof'
  )
})

test('preserves role-based access when stopping capture without changing the internal destination', async () => {
  const { user, put, save } = renderArchive(internal, 'errors')
  await user.selectOptions(screen.getByLabelText('Report capture mode'), 'off')
  await user.click(save)
  await waitFor(() => expect(put).toHaveBeenCalledTimes(1))
  expect(verify).not.toHaveBeenCalled()
  const payload = JSON.parse((put.mock.calls[0][1] as { value: string }).value)
  expect(payload.oss).toEqual({ ...internal, auth_mode: 'ecs' })
})

test('removing a retired archive does not submit pending directory changes', async () => {
  const user = userEvent.setup()
  const put = vi
    .spyOn(api, 'put')
    .mockResolvedValue({ data: { success: true } })
  const queryClient = new QueryClient()
  const view = render(
    <QueryClientProvider client={queryClient}>
      <FailureReportSettings
        value={{ directory: '/active', retired: ['/retired'] }}
      />
    </QueryClientProvider>
  )
  try {
    const directory = screen.getByLabelText('Archive directory')
    await user.clear(directory)
    await user.type(directory, '/next')
    await user.click(screen.getByRole('button', { name: 'Remove' }))
    expect(put).not.toHaveBeenCalled()
    const dialog = await screen.findByRole('alertdialog')
    await user.click(within(dialog).getByRole('button', { name: 'Remove' }))
    await waitFor(() =>
      expect(put).toHaveBeenCalledExactlyOnceWith('/api/option/', {
        key: 'failure_report_setting.archive',
        value: JSON.stringify({ forget_retired: '/retired' }),
      })
    )
    expect(directory).toHaveValue('/next')
  } finally {
    view.unmount()
    queryClient.clear()
    put.mockRestore()
  }
})
