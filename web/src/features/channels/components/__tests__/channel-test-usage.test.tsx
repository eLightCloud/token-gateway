import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { act, cleanup, render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import i18next from 'i18next'
import { useEffect, useState } from 'react'
import { afterEach, expect, test, vi } from 'vitest'

import zh from '@/i18n/locales/zh.json'
import { api } from '@/lib/api'
import { ROLE } from '@/lib/roles'
import { useAuthStore } from '@/stores/auth-store'
import {
  DEFAULT_CURRENCY_CONFIG,
  useSystemConfigStore,
} from '@/stores/system-config-store'

import { channelSchema, type Channel } from '../../types'
import { ChannelsProvider, useChannels } from '../channels-provider'
import { ChannelTestDialog } from '../dialogs/channel-test-dialog'

const originalAuth = useAuthStore.getState().auth
const originalCurrency = useSystemConfigStore.getState().config.currency
const usage = {
  at: 1793462400,
  request_id: 'first-test',
  prompt_tokens: 1234,
  completion_tokens: 8,
  cache_read_tokens: 12,
  charged_quota: 1,
}

afterEach(async () => {
  vi.useRealTimers()
  useSystemConfigStore.getState().setConfig({ currency: originalCurrency })
  useAuthStore.setState({ auth: originalAuth })
  await i18next.changeLanguage('en')
  i18next.removeResourceBundle('zhCN', 'translation')
})

function OpenDialog(props: { channel: Channel }) {
  const { setCurrentRow } = useChannels()
  const [open, setOpen] = useState(true)
  useEffect(() => {
    setCurrentRow(props.channel)
  }, [props.channel, setCurrentRow])
  return (
    <>
      {!open && (
        <button type='button' onClick={() => setOpen(true)}>
          Reopen
        </button>
      )}
      <ChannelTestDialog open={open} onOpenChange={setOpen} />
    </>
  )
}

function renderTestDialog(models: string, role: number) {
  const channel = channelSchema.parse({
    id: 9,
    name: 'Test channel',
    type: 1,
    key: '',
    status: 1,
    created_time: 1,
    test_time: 0,
    response_time: 0,
    balance_updated_time: 0,
    models,
  })
  useAuthStore.setState({
    auth: { ...originalAuth, user: { id: 1, username: 'operator', role } },
  })
  const user = userEvent.setup()
  render(
    <QueryClientProvider client={new QueryClient()}>
      <ChannelsProvider>
        <OpenDialog channel={channel} />
      </ChannelsProvider>
    </QueryClientProvider>
  )
  return user
}

test('a manual test posts the selected endpoint and shows only the confirmed charge and token usage', async () => {
  useSystemConfigStore
    .getState()
    .setConfig({ currency: DEFAULT_CURRENCY_CONFIG })
  const post = vi.spyOn(api, 'post').mockResolvedValue({
    data: {
      success: true,
      time: 0.14,
      usage_log: {
        ...usage,
        estimated_quota: 999,
        charged_quota: 160,
        provider_cost_usd: '0.123456789',
      },
    },
  })
  const user = renderTestDialog('model-a', ROLE.SUPER_ADMIN)
  expect(
    await screen.findByText(
      /Manual tests are charged .*Common Logs for details\./
    )
  ).toBeVisible()
  await user.click(screen.getByRole('combobox', { name: 'Endpoint Type' }))
  await user.click(
    await screen.findByRole('option', { name: 'OpenAI (/v1/chat/completions)' })
  )
  await user.click(screen.getByRole('switch', { name: 'Stream Mode' }))
  await user.click(screen.getByRole('button', { name: 'Test Connection' }))
  expect(await screen.findByText('Input 1,234 · Output 8 Tokens')).toBeVisible()
  expect(post).toHaveBeenCalledExactlyOnceWith(
    '/api/channel/test/9',
    null,
    expect.objectContaining({
      params: { model: 'model-a', endpoint_type: 'openai', stream: true },
    })
  )
  const row = screen.getByRole('row', { name: /model-a/ })
  expect(row).toHaveTextContent('140ms')
  expect(row).toHaveTextContent('Account charge $0.00032 (160 quota)')
  expect(row).not.toHaveTextContent(
    /Gateway estimate|Upstream cost|0\.123456789/
  )
  expect(screen.queryByRole('button', { name: /Usage logs/ })).toBeNull()
  expect(screen.queryByText(/do not debit your account/)).toBeNull()
})

test('a nonzero charge below eight decimal places stays visible in the model result', async () => {
  useSystemConfigStore.getState().setConfig({
    currency: { ...DEFAULT_CURRENCY_CONFIG, quotaPerUnit: 1_000_000_000 },
  })
  vi.spyOn(api, 'post').mockResolvedValue({
    data: { success: true, usage_log: usage },
  })
  const user = renderTestDialog('model-a', ROLE.SUPER_ADMIN)
  await user.click(
    await screen.findByRole('button', { name: 'Test Connection' })
  )
  expect(
    await screen.findByText('Account charge $0.000000001 (1 quota)')
  ).toBeVisible()
})

test('a failed retest with an unconfirmed charge removes the previous usage without claiming a zero debit', async () => {
  vi.spyOn(api, 'post')
    .mockResolvedValueOnce({
      data: { success: true, time: 0.14, usage_log: usage },
    })
    .mockResolvedValueOnce({
      data: {
        success: false,
        message: 'Upstream error',
        usage_log: {
          at: usage.at + 5,
          request_id: 'retry',
          charged_quota: null,
        },
      },
    })
  const user = renderTestDialog('deepseek-flash', ROLE.ADMIN)
  await user.click(
    await screen.findByRole('button', { name: 'Test Connection' })
  )
  expect(
    await screen.findByText('Account charge $0.000002 (1 quota)')
  ).toBeVisible()
  await user.click(screen.getByRole('button', { name: 'Test Connection' }))
  expect(await screen.findByText('Upstream error')).toBeVisible()
  expect(screen.getByText('Account charge —')).toBeVisible()
  expect(screen.queryByText(/0\.000002|1,234/)).toBeNull()
})

test('batch tests keep confirmed charges and estimated token counts with the right model when the language changes', async () => {
  const post = vi
    .spyOn(api, 'post')
    .mockImplementation(async (_url, _body, options) => {
      const params = options?.params as { model: string }
      const record =
        params.model === 'model-a'
          ? usage
          : {
              ...usage,
              request_id: 'second-test',
              tokens_estimated: true,
              charged_quota: 0,
            }
      return { data: { success: true, time: 1.2, usage_log: record } }
    })
  const user = renderTestDialog('model-a,model-b', ROLE.SUPER_ADMIN)
  await user.click(
    await screen.findByRole('button', { name: 'Test all 2 models' })
  )
  expect(
    await screen.findByText('Account charge $0.000002 (1 quota)')
  ).toBeVisible()
  expect(screen.getByRole('row', { name: /model-a/ })).toHaveTextContent(
    'Account charge $0.000002 (1 quota)'
  )
  const estimated = screen.getByRole('row', { name: /model-b/ })
  expect(estimated).toHaveTextContent('Local estimate')
  expect(estimated).toHaveTextContent('Account charge $0')
  expect(post).toHaveBeenCalledTimes(2)
  i18next.addResourceBundle('zhCN', 'translation', zh.translation)
  await act(() => i18next.changeLanguage('zhCN'))
  expect(screen.getByRole('row', { name: /model-b/ })).toHaveTextContent(
    '账户实扣'
  )
  expect(
    screen.getByText(
      '手动测试按平台定价扣除发起人的账户余额，详情请查看通用日志。'
    )
  ).toBeVisible()
})

test('a response without a usage log keeps latency and marks its charge unknown', async () => {
  vi.spyOn(api, 'post').mockResolvedValue({
    data: { success: true, time: 0.3 },
  })
  const user = renderTestDialog('model-a', ROLE.ADMIN)
  await user.click(
    await screen.findByRole('button', { name: 'Test Connection' })
  )
  expect(await screen.findByText('300ms')).toBeVisible()
  expect(screen.getByText('Account charge —')).toBeVisible()
})

test('partial usage shows the known output without substituting an estimate for the missing debit', async () => {
  vi.spyOn(api, 'post').mockResolvedValue({
    data: {
      success: true,
      usage_log: {
        at: usage.at,
        request_id: 'partial',
        completion_tokens: 4,
        tokens_estimated: true,
        estimated_quota: 300,
      },
    },
  })
  const user = renderTestDialog('model-a', ROLE.ADMIN)
  await user.click(
    await screen.findByRole('button', { name: 'Test Connection' })
  )
  expect(
    await screen.findByText('Input - · Output 4 Tokens (Local estimate)')
  ).toBeVisible()
  expect(screen.getByText('Account charge —')).toBeVisible()
})

test('a late response cannot appear in a newly opened test session', async () => {
  let finish!: () => void
  const pending = new Promise<void>((resolve) => {
    finish = resolve
  })
  vi.spyOn(api, 'post').mockImplementationOnce(async () => {
    await pending
    return { data: { success: true, usage_log: usage } }
  })
  const user = renderTestDialog('model-a', ROLE.ADMIN)
  await user.click(
    await screen.findByRole('button', { name: 'Test Connection' })
  )
  await user.keyboard('{Escape}')
  await user.click(await screen.findByRole('button', { name: 'Reopen' }))
  await act(async () => {
    finish()
    await pending
  })
  expect(screen.getByRole('button', { name: 'Test Connection' })).toBeEnabled()
  expect(screen.queryByText(/Account charge/)).toBeNull()
})

test('leaving the channel page stops queued tests when the active requests finish', async () => {
  let finish!: () => void
  const pending = new Promise<void>((resolve) => {
    finish = resolve
  })
  const post = vi.spyOn(api, 'post').mockImplementation(async () => {
    await pending
    return { data: { success: true } }
  })
  const user = renderTestDialog('a,b,c,d,e,queued', ROLE.ADMIN)
  await user.click(
    await screen.findByRole('button', { name: 'Test all 6 models' })
  )
  expect(post).toHaveBeenCalledTimes(5)
  cleanup()
  vi.useFakeTimers()
  await act(async () => {
    finish()
    await pending
  })
  await vi.runOnlyPendingTimersAsync()
  expect(post).toHaveBeenCalledTimes(5)
})

test('changing display units converts the confirmed charge and labels raw quota', async () => {
  vi.spyOn(api, 'post').mockResolvedValue({
    data: {
      success: true,
      usage_log: usage,
    },
  })
  const user = renderTestDialog('model-a', ROLE.SUPER_ADMIN)
  await user.click(
    await screen.findByRole('button', { name: 'Test Connection' })
  )
  expect(
    await screen.findByText('Account charge $0.000002 (1 quota)')
  ).toBeVisible()
  act(() =>
    useSystemConfigStore.getState().setConfig({
      currency: {
        ...DEFAULT_CURRENCY_CONFIG,
        quotaDisplayType: 'CNY',
        usdExchangeRate: 7,
      },
    })
  )
  expect(screen.getByText('Account charge ¥0.000014 (1 quota)')).toBeVisible()
  act(() =>
    useSystemConfigStore.getState().setConfig({
      currency: { ...DEFAULT_CURRENCY_CONFIG, quotaDisplayType: 'TOKENS' },
    })
  )
  expect(screen.getByText('Account charge 1 quota')).toBeVisible()
})
