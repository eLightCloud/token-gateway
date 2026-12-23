import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { act, cleanup, render, screen, within } from '@testing-library/react'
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
  estimated_quota: 1,
  charged_quota: 0,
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

test('retesting replaces the inline amount but keeps both requests for the operator', async () => {
  vi.spyOn(api, 'get')
    .mockResolvedValueOnce({
      data: { success: true, time: 0.14, usage_log: usage },
    })
    .mockResolvedValueOnce({
      data: {
        success: false,
        message: 'Upstream error',
        usage_log: { at: usage.at + 5, request_id: 'retry', charged_quota: 0 },
      },
    })
  const user = renderTestDialog('deepseek-flash', ROLE.ADMIN)
  const testButton = await screen.findByRole('button', {
    name: 'Test Connection',
  })
  await user.click(testButton)
  expect(await screen.findByText('Gateway estimate $0.000002')).toBeVisible()
  expect(screen.getByText('Account charge $0')).toBeVisible()
  expect(screen.getByText('140ms')).toBeVisible()
  expect(screen.getByText('Input 1,234 · Output 8 Tokens')).toBeVisible()
  await user.click(screen.getByRole('button', { name: 'Test Connection' }))
  expect(await screen.findByText('Upstream error')).toBeVisible()
  expect(screen.getByText('Gateway estimate —')).toBeVisible()
  expect(screen.queryByText(/0\.000002/)).toBeNull()
  await user.click(screen.getByRole('button', { name: 'Usage logs (2)' }))
  const logs = within(await screen.findByRole('dialog', { name: 'Usage logs' }))
  expect(logs.queryByRole('tab', { name: 'Test history' })).toBeNull()
  expect(logs.queryByText('Upstream cost')).toBeNull()
  expect(logs.getByText('Estimated subtotal (1/2 tests)')).toHaveTextContent(
    '$0.000002'
  )
  const first = logs.getByRole('row', { name: /Success/ })
  expect(first).toHaveTextContent('first-test')
  expect(first).toHaveTextContent('Cache Read 12')
  expect(first).toHaveTextContent('$0.000002')
  const failed = logs.getByRole('row', { name: /Failed/ })
  expect(failed).toHaveTextContent('retry')
  expect(failed).not.toHaveTextContent('1,234')
  await user.keyboard('{Escape}')
  expect(
    await screen.findByRole('button', { name: 'Test Connection' })
  ).toBeEnabled()
})

test('batch tests keep estimated tokens and precise provider costs with the right model', async () => {
  const get = vi.spyOn(api, 'get').mockImplementation(async (url, options) => {
    if (url === '/api/reconciliation/transactions/channel-bill') {
      return { data: { success: true, data: { entries: [] } } }
    }
    const params = options?.params as { model: string }
    const record =
      params.model === 'model-a'
        ? { ...usage, provider_cost_usd: '0.000000013' }
        : {
            ...usage,
            request_id: 'second-test',
            tokens_estimated: true,
            estimated_quota: 0,
          }
    return { data: { success: true, time: 1.2, usage_log: record } }
  })
  const user = renderTestDialog('model-a,model-b', ROLE.SUPER_ADMIN)
  await user.click(
    await screen.findByRole('button', { name: 'Test all 2 models' })
  )
  expect(await screen.findByText('Upstream cost $0.000000013')).toBeVisible()
  expect(screen.getByText('Gateway estimate $0')).toBeVisible()
  await user.click(
    await screen.findByRole('button', { name: 'Usage logs (2)' })
  )
  const logs = within(await screen.findByRole('dialog', { name: 'Usage logs' }))
  expect(logs.getByRole('row', { name: /model-a/ })).toHaveTextContent(
    '$0.000000013'
  )
  const estimated = logs.getByRole('row', { name: /model-b/ })
  expect(logs.getByText('Estimated subtotal (2/2 tests)')).toHaveTextContent(
    '$0.000002'
  )
  expect(logs.getByText('Total account charge')).toHaveTextContent('$0')
  expect(estimated).toHaveTextContent('Local estimate')
  expect(estimated).toHaveTextContent('Not reported')
  expect(get).toHaveBeenCalledTimes(2)
  await user.click(logs.getByRole('tab', { name: 'Test history' }))
  expect(await logs.findByText('No channel tests in this period')).toBeVisible()
  await user.click(logs.getByRole('tab', { name: 'Current tests' }))
  i18next.addResourceBundle('zhCN', 'translation', zh.translation)
  await act(() => i18next.changeLanguage('zhCN'))
  expect(logs.getByText('账户实扣')).toBeVisible()
  expect(logs.getByText('网关估算')).toBeVisible()
  expect(logs.getByText('未提供')).toBeVisible()
})

test('a response without a usage log keeps latency and does not invent a zero charge', async () => {
  vi.spyOn(api, 'get').mockResolvedValue({ data: { success: true, time: 0.3 } })
  const user = renderTestDialog('model-a', ROLE.ADMIN)
  await user.click(
    await screen.findByRole('button', { name: 'Test Connection' })
  )
  expect(await screen.findByText('300ms')).toBeVisible()
  expect(screen.queryByText(/Account charge/)).toBeNull()
  await user.click(screen.getByRole('button', { name: 'Usage logs' }))
  expect(
    await screen.findByText('Run a model test to see its usage here.')
  ).toBeVisible()
})

test('partial usage shows the known output without assuming free input', async () => {
  vi.spyOn(api, 'get').mockResolvedValue({
    data: {
      success: true,
      usage_log: {
        at: usage.at,
        request_id: 'partial',
        completion_tokens: 4,
        tokens_estimated: true,
        charged_quota: 0,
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
  expect(screen.getByText('Gateway estimate —')).toBeVisible()
  await user.click(screen.getByRole('button', { name: 'Usage logs (1)' }))
  const logs = within(await screen.findByRole('dialog', { name: 'Usage logs' }))
  expect(logs.getByText('- / 4')).toBeVisible()
  expect(logs.getByText('Estimated subtotal (0/1 tests)')).toHaveTextContent(
    '—'
  )
})

test('a late response cannot appear in a newly opened test session', async () => {
  let finish!: () => void
  const pending = new Promise<void>((resolve) => {
    finish = resolve
  })
  vi.spyOn(api, 'get').mockImplementationOnce(async () => {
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
  expect(screen.getByRole('button', { name: 'Usage logs' })).toBeVisible()
  expect(screen.queryByText(/Gateway estimate/)).toBeNull()
})

test('leaving the channel page stops queued tests when the active requests finish', async () => {
  let finish!: () => void
  const pending = new Promise<void>((resolve) => {
    finish = resolve
  })
  const get = vi.spyOn(api, 'get').mockImplementation(async () => {
    await pending
    return { data: { success: true } }
  })
  const user = renderTestDialog('a,b,c,d,e,queued', ROLE.ADMIN)
  await user.click(
    await screen.findByRole('button', { name: 'Test all 6 models' })
  )
  expect(get).toHaveBeenCalledTimes(5)
  cleanup()
  vi.useFakeTimers()
  await act(async () => {
    finish()
    await pending
  })
  await vi.runOnlyPendingTimersAsync()
  expect(get).toHaveBeenCalledTimes(5)
})

test('changing display units keeps the provider receipt in exact USD and labels raw quota', async () => {
  vi.spyOn(api, 'get').mockResolvedValue({
    data: {
      success: true,
      usage_log: { ...usage, provider_cost_usd: '0.000000000000000001' },
    },
  })
  const user = renderTestDialog('model-a', ROLE.SUPER_ADMIN)
  await user.click(
    await screen.findByRole('button', { name: 'Test Connection' })
  )
  expect(await screen.findByText('Gateway estimate $0.000002')).toBeVisible()
  act(() =>
    useSystemConfigStore.getState().setConfig({
      currency: {
        ...DEFAULT_CURRENCY_CONFIG,
        quotaDisplayType: 'CNY',
        usdExchangeRate: 7,
      },
    })
  )
  expect(screen.getByText('Gateway estimate ¥0.000014')).toBeVisible()
  expect(screen.getByText('Upstream cost $0.000000000000000001')).toBeVisible()
  act(() =>
    useSystemConfigStore.getState().setConfig({
      currency: { ...DEFAULT_CURRENCY_CONFIG, quotaDisplayType: 'TOKENS' },
    })
  )
  expect(screen.getByText('Gateway estimate 1 quota')).toBeVisible()
  expect(screen.getByText('Account charge 0 quota')).toBeVisible()
  expect(screen.getByText('Upstream cost $0.000000000000000001')).toBeVisible()
})
