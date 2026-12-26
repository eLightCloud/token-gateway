import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { createInstance } from 'i18next'
import { I18nextProvider } from 'react-i18next'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'

import zh from '@/i18n/locales/zh.json'
import { api } from '@/lib/api'
import {
  DEFAULT_CURRENCY_CONFIG,
  useSystemConfigStore,
} from '@/stores/system-config-store'

import type { User } from '../../types'
import { UsersExportButton } from '../users-export-button'

const filters = { reseller_kind: '', agent_id: '' }
const member: User = {
  id: 1,
  username: 'alice',
  display_name: 'Alice',
  remark: '=1+2',
  group: 'default',
  organization_name: '研发, "南区"',
  request_count: 12,
  quota: 4420000,
  used_quota: 580000,
  role: 1,
  status: 1,
  aff_count: 2,
  aff_history_quota: 15000,
  inviter_id: 42,
  created_at: new Date(2026, 9, 2, 9, 30).getTime() / 1000,
  last_login_at: 0,
  email: 'hidden@example.com',
  password: 'not-for-export',
}
const createURL = vi.fn((_blob: Blob) => 'blob:users')

function userPage(items: User[], page = 1, total = items.length) {
  return {
    data: { success: true, data: { items, page, total, page_size: 100 } },
  }
}

beforeEach(() => {
  Object.defineProperty(URL, 'createObjectURL', {
    configurable: true,
    value: createURL,
  })
  Object.defineProperty(URL, 'revokeObjectURL', {
    configurable: true,
    value: vi.fn(),
  })
  vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(() => {})
  useSystemConfigStore
    .getState()
    .setConfig({ currency: DEFAULT_CURRENCY_CONFIG })
})

afterEach(() => {
  Reflect.deleteProperty(URL, 'createObjectURL')
  Reflect.deleteProperty(URL, 'revokeObjectURL')
  useSystemConfigStore
    .getState()
    .setConfig({ currency: DEFAULT_CURRENCY_CONFIG })
  localStorage.clear()
})

it('exports every page as one spreadsheet-friendly CSV containing only table fields', async () => {
  const user = userEvent.setup()
  const first = Array.from({ length: 100 }, (_, i) => ({
    ...member,
    id: i + 1,
  }))
  const last = {
    ...member,
    id: 101,
    organization_name: undefined,
    reseller_kind: 'agent_customer',
    agent_user_id: 81,
    DeletedAt: '2026-10-04',
    quota: -500000,
    used_quota: 0,
  }
  const get = vi
    .spyOn(api, 'get')
    .mockResolvedValueOnce(userPage(first, 1, 101))
    .mockResolvedValueOnce(userPage([last], 2, 101))
  render(
    <UsersExportButton
      filters={filters}
      total={101}
      disabled={false}
      refresh={vi.fn()}
    />
  )
  await user.click(screen.getByRole('button', { name: 'Export' }))
  expect(
    screen.getByRole('dialog', { name: 'Export users' })
  ).toHaveTextContent('Users (101) · CSV')
  expect(screen.queryByText('Date range')).not.toBeInTheDocument()
  await user.click(screen.getByRole('button', { name: 'Start export' }))

  await waitFor(() => expect(createURL).toHaveBeenCalledOnce())
  expect(get).toHaveBeenLastCalledWith(
    '/api/user/',
    expect.objectContaining({
      params: expect.objectContaining({ p: 2, page_size: 100 }),
    })
  )
  const file = createURL.mock.calls[0][0]
  expect([...new Uint8Array(await file.slice(0, 3).arrayBuffer())]).toEqual([
    239, 187, 191,
  ])
  const lines = (await file.text()).trimEnd().split('\r\n')
  expect(lines).toHaveLength(102)
  expect(lines[0]).toBe(
    '"ID","Username","Display Name","Remark","Account type","Parent reseller ID","Status","Requests","Available Balance ($)","Used amount ($)","Current organization","User Group","Role","Invited user count","Earnings ($)","Inviter ID","Created","Last Login"'
  )
  expect(lines[1]).toBe(
    `"1","alice","Alice","'=1+2","Ordinary user","","Enabled","12","8.84","1.16","研发, ""南区""","default","User","2","0.03","42","2026-10-02 09:30:00",""`
  )
  expect(lines[101]).toContain(
    `"Reseller customer","81","Deleted","12","-1","0","","default"`
  )
})

it('exports Chinese headings and unabridged amounts in the configured currency', async () => {
  const i18n = createInstance()
  await i18n.init({ lng: 'zh', resources: { zh } })
  useSystemConfigStore.getState().setConfig({
    currency: {
      ...DEFAULT_CURRENCY_CONFIG,
      quotaDisplayType: 'CNY',
      usdExchangeRate: 7,
    },
  })
  vi.spyOn(api, 'get').mockResolvedValue(
    userPage([{ ...member, quota: 100000000 }])
  )
  render(
    <I18nextProvider i18n={i18n}>
      <UsersExportButton
        filters={filters}
        total={1}
        disabled={false}
        refresh={vi.fn()}
      />
    </I18nextProvider>
  )
  const user = userEvent.setup()
  await user.click(screen.getByRole('button', { name: '导出' }))
  await user.click(screen.getByRole('button', { name: '开始导出' }))
  await waitFor(() => expect(createURL).toHaveBeenCalledOnce())
  const csv = await createURL.mock.calls[0][0].text()
  expect(csv).toContain('"可用余额 (¥)","已用 (¥)","所属组织"')
  expect(csv).toContain('"1400","8.12","研发, ""南区"""')
})

it.each([
  ['a duplicate user', userPage([member, member])],
  ['a missing row', userPage([member], 1, 2)],
  ['a changed result count', userPage([member])],
] as const)(
  'offers refresh without downloading when the export encounters %s',
  async (_, response) => {
    const user = userEvent.setup()
    const refresh = vi.fn()
    vi.spyOn(api, 'get').mockResolvedValue(response)
    render(
      <UsersExportButton
        filters={filters}
        total={2}
        disabled={false}
        refresh={refresh}
      />
    )
    await user.click(screen.getByRole('button', { name: 'Export' }))
    await user.click(screen.getByRole('button', { name: 'Start export' }))
    await user.click(
      await screen.findByRole('button', { name: 'Refresh results' })
    )
    expect(refresh).toHaveBeenCalledOnce()
    expect(createURL).not.toHaveBeenCalled()
  }
)

it('disables export while loading and when no users match', () => {
  const props = { filters, refresh: vi.fn() }
  const view = render(<UsersExportButton {...props} total={1} disabled />)
  expect(screen.getByRole('button', { name: 'Export' })).toBeDisabled()
  view.rerender(<UsersExportButton {...props} total={0} disabled={false} />)
  expect(screen.getByRole('button', { name: 'Export' })).toBeDisabled()
})

it('does not label a balance with a currency that changed during the export', async () => {
  const user = userEvent.setup()
  vi.spyOn(api, 'get').mockImplementationOnce(async () => {
    useSystemConfigStore.getState().setConfig({
      currency: { ...DEFAULT_CURRENCY_CONFIG, quotaDisplayType: 'TOKENS' },
    })
    return userPage([member])
  })
  render(
    <UsersExportButton
      filters={filters}
      total={1}
      disabled={false}
      refresh={vi.fn()}
    />
  )
  await user.click(screen.getByRole('button', { name: 'Export' }))
  await user.click(screen.getByRole('button', { name: 'Start export' }))
  expect(await screen.findByRole('alert')).toHaveTextContent(
    /report has changed/
  )
  expect(createURL).not.toHaveBeenCalled()
})

it('aborts an in-flight search when canceled and allows retry without a partial file', async () => {
  const user = userEvent.setup()
  const get = vi
    .spyOn(api, 'get')
    .mockImplementationOnce(
      (_, config) =>
        new Promise((_, reject) => {
          config?.signal?.addEventListener?.('abort', () =>
            reject(new Error('Canceled'))
          )
        })
    )
    .mockResolvedValueOnce(userPage([member]))
  render(
    <UsersExportButton
      filters={{ ...filters, group: 'default', role: '1', status: '1' }}
      total={1}
      disabled={false}
      refresh={vi.fn()}
    />
  )
  await user.click(screen.getByRole('button', { name: 'Export' }))
  await user.click(screen.getByRole('button', { name: 'Start export' }))
  await waitFor(() => expect(get).toHaveBeenCalledOnce())
  const [url, config] = get.mock.calls[0]
  expect(url).toBe(
    '/api/user/search?keyword=&group=default&role=1&status=1&p=1&page_size=100'
  )
  expect(screen.getByRole('button', { name: 'Start export' })).toBeDisabled()
  await user.click(screen.getByRole('button', { name: 'Cancel export' }))
  expect(config?.signal?.aborted).toBe(true)
  expect(createURL).not.toHaveBeenCalled()
  await user.click(screen.getByRole('button', { name: 'Start export' }))
  await waitFor(() => expect(createURL).toHaveBeenCalledOnce())
})
