import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { useState } from 'react'
import { toast } from 'sonner'
import { afterEach, expect, test, vi } from 'vitest'

import { api } from '@/lib/api'

import { SettingsPageProvider } from '../../components/settings-page-context'
import { getOperationsSectionContent } from '../../operations/section-registry'
import type { OperationsSettings } from '../../types'

const scope = 'failure.report.settings.write'
const endpoint = 'https://oss-cn-hongkong.aliyuncs.com'
const bucketURL = 'https://lightingoss.oss-cn-hongkong.aliyuncs.com'
const archive = {
  mode: 'errors',
  directory: '/data',
  oss: {
    region: 'cn-hongkong',
    endpoint,
    bucket: 'lightingoss',
    prefix: 'failure-reports',
    auth_mode: 'access_key',
    credentials_configured: true,
  },
}

function LogMaintenance() {
  const [container, setContainer] = useState<HTMLDivElement | null>(null)
  const settings = {
    LogConsumeEnabled: true,
    'log_setting.max_range_days': 30,
    'failure_report_setting.archive': JSON.stringify(archive),
  } as OperationsSettings
  return (
    <>
      <div ref={setContainer} />
      <SettingsPageProvider actionsContainer={container}>
        {getOperationsSectionContent('logs', settings, null, null)}
      </SettingsPageProvider>
    </>
  )
}

function renderMaintenance() {
  const client = new QueryClient()
  vi.spyOn(api, 'get').mockImplementation(async (url) => ({
    data: {
      success: true,
      data:
        url === '/api/verify/methods'
          ? { scope, methods: [{ method: 'session', available: true }] }
          : { enabled: false },
    },
  }))
  const verify = vi.spyOn(api, 'post').mockResolvedValue({
    data: {
      success: true,
      data: {
        scope,
        method: 'session',
        proof_token: 'test-proof',
        expires_at: Math.floor(Date.now() / 1000) + 60,
      },
    },
  })
  const put = vi
    .spyOn(api, 'put')
    .mockResolvedValue({ data: { success: true } })
  render(
    <QueryClientProvider client={client}>
      <LogMaintenance />
    </QueryClientProvider>
  )
  return {
    user: userEvent.setup(),
    client,
    save: screen.getByRole('button', { name: 'Save log settings' }),
    input: screen.getByLabelText('OSS public endpoint'),
    put,
    verify,
  }
}

afterEach(() => {
  vi.restoreAllMocks()
})

test('both save buttons stay disabled until the archive settings refresh finishes', async () => {
  const { client, input, put, save, user } = renderMaintenance()
  const bottom = screen.getByRole('button', { name: 'Save changes' })
  let finish!: () => void
  const refresh = new Promise<void>((resolve) => {
    finish = resolve
  })
  const invalidate = vi
    .spyOn(client, 'invalidateQueries')
    .mockReturnValueOnce(refresh)
  await user.clear(input)
  await user.paste(bucketURL)
  await user.click(bottom)
  await waitFor(() => expect(invalidate).toHaveBeenCalled())
  try {
    expect(save).toBeDisabled()
    expect(bottom).toBeDisabled()
    expect(input).toBeDisabled()
  } finally {
    finish()
  }
  await waitFor(() => expect(save).toBeEnabled())
  expect(bottom).toBeEnabled()
  expect(put).toHaveBeenCalledTimes(1)
})

test('the header saves a bucket URL through the verified archive form and displays the effective host', async () => {
  const { user, input, save, put, verify } = renderMaintenance()
  await user.clear(input)
  await user.paste(bucketURL)
  await user.click(save)
  await waitFor(() => expect(put).toHaveBeenCalledTimes(1))
  expect(verify).toHaveBeenCalledTimes(1)
  const [url, request, config] = put.mock.calls[0]
  expect(url).toBe('/api/option/')
  expect(config?.headers?.['X-Security-Proof']).toBe('test-proof')
  expect(request).toMatchObject({ key: 'failure_report_setting.archive' })
  expect(JSON.parse((request as { value: string }).value).oss).toEqual({
    region: 'cn-hongkong',
    endpoint,
    bucket: 'lightingoss',
    prefix: 'failure-reports',
    auth_mode: 'access_key',
  })
  expect(input).toHaveValue(endpoint)
  expect(input).toHaveAccessibleDescription(
    /lightingoss\.oss-cn-hongkong\.aliyuncs\.com/
  )
  await user.click(save)
  expect(put).toHaveBeenCalledTimes(1)
})

test('the header validates the report before writing either section and saves both edited sections after correction', async () => {
  const { user, input, save, put, verify } = renderMaintenance()
  fireEvent.change(screen.getByLabelText('Longest log time range (days)'), {
    target: { value: '7' },
  })
  await user.clear(input)
  await user.click(save)
  expect(input).toBeInvalid()
  expect(put).not.toHaveBeenCalled()
  await user.type(input, 'https://other.oss-cn-hongkong.aliyuncs.com')
  await user.click(save)
  await waitFor(() => expect(input).toHaveAttribute('aria-invalid', 'true'))
  expect(verify).not.toHaveBeenCalled()
  expect(put).not.toHaveBeenCalled()
  await user.clear(input)
  await user.paste(endpoint)
  await user.selectOptions(screen.getByLabelText('Report capture mode'), 'off')
  await user.click(save)
  await waitFor(() => expect(put).toHaveBeenCalledTimes(2))
  expect(
    JSON.parse((put.mock.calls[0][1] as { value: string }).value).mode
  ).toBe('off')
  expect(put).toHaveBeenLastCalledWith('/api/option/', {
    key: 'log_setting.max_range_days',
    value: 7,
  })
})

test('the header reports no changes and a log-only edit never requests OSS verification', async () => {
  const info = vi.spyOn(toast, 'info')
  const { user, save, put, verify } = renderMaintenance()
  await user.click(save)
  await waitFor(() => expect(info).toHaveBeenCalledWith('No changes to save'))
  await user.click(screen.getByRole('switch', { name: 'Record quota usage' }))
  await user.click(save)
  await waitFor(() =>
    expect(put).toHaveBeenCalledExactlyOnceWith('/api/option/', {
      key: 'LogConsumeEnabled',
      value: false,
    })
  )
  expect(verify).not.toHaveBeenCalled()
})

test('cancelling verification blocks both writes, keeps edits and releases both save buttons', async () => {
  const { user, save, input, put } = renderMaintenance()
  const bottom = screen.getByRole('button', { name: 'Save changes' })
  vi.mocked(api.get).mockResolvedValue({
    data: {
      success: true,
      data: {
        scope,
        methods: [{ method: 'password', available: true }],
        oauth_providers: [],
        password_encryption_enabled: false,
      },
    },
  })
  await user.click(screen.getByRole('switch', { name: 'Record quota usage' }))
  await user.clear(input)
  await user.paste(bucketURL)
  await user.click(save)
  const cancel = await screen.findByRole('button', { name: 'Cancel' })
  expect(save).toBeDisabled()
  expect(bottom).toBeDisabled()
  await user.click(cancel)
  await waitFor(() => expect(save).toBeEnabled())
  expect(bottom).toBeEnabled()
  expect(put).not.toHaveBeenCalled()
  expect(input).toHaveValue(bucketURL)
  expect(
    screen.getByRole('switch', { name: 'Record quota usage' })
  ).not.toBeChecked()
})

test('an archive write failure leaves the new key pair editable without submitting unrelated settings', async () => {
  const { user, save, put } = renderMaintenance()
  put.mockResolvedValueOnce({ data: { success: false, message: 'Rejected' } })
  const success = vi.spyOn(toast, 'success')
  const id = screen.getByLabelText('OSS access key ID')
  const secret = screen.getByLabelText('OSS access key secret')
  await user.type(id, 'testId')
  await user.type(secret, 'testSecret')
  await user.click(screen.getByRole('switch', { name: 'Record quota usage' }))
  await user.click(save)
  await waitFor(() => expect(put).toHaveBeenCalledTimes(1))
  await waitFor(() => expect(save).toBeEnabled())
  expect(put.mock.calls[0][1]).toMatchObject({
    key: 'failure_report_setting.archive',
  })
  expect(put).toHaveBeenCalledTimes(1)
  expect(success).not.toHaveBeenCalled()
  expect(id).toHaveValue('testId')
  expect(secret).toHaveValue('testSecret')
})
