import { downloadBillingReport } from '@/features/billing-export/download'
import { api } from '@/lib/api'
import { requireServerSuccess } from '@/lib/server-error-message'

const endpoint = '/api/reconciliation/transactions/channel-bill'

export type ChannelBillScope = {
  from: number
  until: number
  channel_id?: number
}

export type ChannelBillTotals = {
  amount: string
  records: number
  prompt_tokens: number
  completion_tokens: number
}

export type ChannelBillGroup = ChannelBillTotals & {
  channel_id: number
  channel: string
  model: string
}

export type ChannelBillEntry = ChannelBillGroup & {
  key: number
  at: number
  request_id: string
  upstream_request_id: string
  attempt_id?: string
  outcome?: string
  cost?: {
    source: 'reconciled' | 'provider' | 'estimate'
    original_amount: string
    currency: string
  }
}

export type ChannelBillMonth = {
  from: number
  until: number
  limited: boolean
  pending: boolean
  totals: ChannelBillTotals
}

export type ChannelBill = ChannelBillMonth & {
  as_of: number
  version: string
  groups: ChannelBillGroup[]
  entries: ChannelBillEntry[]
  more: boolean
}

export type ChannelBillOption = {
  id: number
  name: string
  disabled: boolean
  deleted: boolean
}

type ReadOptions = {
  view: 'groups' | 'entries'
  source?: 'tests'
  page: number
  version?: string
  as_of?: number
  model_name?: string
  request_id?: string
}

export async function getChannelBill(
  scope: ChannelBillScope,
  read: ReadOptions,
  signal: AbortSignal
) {
  const result = await api.get<{
    success: boolean
    message: string
    data: ChannelBill
  }>(endpoint, {
    params: { ...scope, ...read },
    signal,
    disableDuplicate: true,
  })
  return requireServerSuccess(result.data).data
}

export async function getChannelBillCatalog(signal: AbortSignal) {
  const result = await api.get<{
    success: boolean
    message: string
    data: ChannelBillOption[]
  }>(`${endpoint}/catalog`, { signal, disableDuplicate: true })
  return requireServerSuccess(result.data).data
}

export async function getChannelBillHistory(
  channelId: number | undefined,
  page: number,
  signal: AbortSignal
) {
  const result = await api.get<{
    success: boolean
    message: string
    data: { items: ChannelBillMonth[]; more: boolean }
  }>(`${endpoint}/history`, {
    params: { channel_id: channelId, page },
    signal,
    disableDuplicate: true,
  })
  return requireServerSuccess(result.data).data
}

export function channelBillExportUrl(
  scope: ChannelBillScope,
  bill: ChannelBill,
  file: string
) {
  const params = new URLSearchParams({
    from: String(bill.from),
    until: String(bill.until),
    as_of: String(bill.as_of),
    version: bill.version,
    file,
  })
  if (scope.channel_id !== undefined) {
    params.set('channel_id', String(scope.channel_id))
  }
  return `${endpoint}/export?${params}`
}

export async function downloadChannelBillDetails(
  scope: ChannelBillScope,
  bill: ChannelBill,
  callerSignal: AbortSignal
): Promise<void> {
  const timeout = AbortSignal.timeout(120_000)
  const signal = AbortSignal.any([callerSignal, timeout])
  const query = channelBillExportUrl(scope, bill, 'details').split('?')[1]
  const prepare = `${endpoint}/export/prepare?${query}`
  try {
    while (!signal.aborted) {
      const response = await api.post<{
        success: boolean
        message: string
        data: { ready: boolean }
      }>(prepare, undefined, { signal })
      if (requireServerSuccess(response.data).data.ready) {
        await downloadBillingReport(
          `${endpoint}/export?${query}&prepared=true`,
          signal
        )
        return
      }
      await new Promise<void>((resolve) => {
        const finish = () => {
          window.clearTimeout(timer)
          signal.removeEventListener('abort', finish)
          resolve()
        }
        const timer = window.setTimeout(finish, 3000)
        signal.addEventListener('abort', finish, { once: true })
        if (signal.aborted) finish()
      })
    }
    signal.throwIfAborted()
  } catch (error) {
    if (timeout.aborted && !callerSignal.aborted) {
      throw new Error(
        'Export timed out. Shorten the date range or narrow the filters.'
      )
    }
    throw error
  }
}
