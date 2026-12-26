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
import { createInstance } from 'i18next'
import { describe, expect, test } from 'vitest'

import { useSystemConfigStore } from '@/stores/system-config-store'

import type { UsageLog } from '../../data/schema'
import { getLogCsvHeader, getLogCsvRow, toCsvLine } from '../export'

const consumeLog: UsageLog = {
  id: 1,
  user_id: 7,
  created_at: new Date(2026, 9, 12, 8, 30, 5).getTime() / 1000,
  type: 2,
  content: '',
  username: 'alice',
  token_name: 'prod',
  model_name: 'gpt-4o-mini',
  quota: 250000,
  prompt_tokens: 2008,
  completion_tokens: 16,
  use_time: 3,
  is_stream: true,
  channel: 162,
  channel_name: 'azure',
  token_id: 5,
  group: 'default',
  ip: '203.0.113.9',
  other: JSON.stringify({
    cache_tokens: 1906,
    cache_creation_tokens_5m: 10,
    cache_creation_tokens_1h: 5,
  }),
  request_id: 'req-1',
  upstream_request_id: '',
}

async function chineseTranslator() {
  const i18n = createInstance()
  await i18n.init({
    lng: 'zh',
    resources: {
      zh: {
        translation: {
          Time: '时间',
          User: '用户',
          Channel: '渠道',
          Consume: '消费',
          'Top-up': '充值',
          Yes: '是',
          'Recharged {{amount}}': '充值 {{amount}}',
        },
      },
    },
  })
  return i18n.t
}

describe('usage log CSV export', () => {
  test.each([
    ['USD', 1e10, '0.0000000001', 'USD'],
    ['CNY', 1e14, '1', 'Billing quota'],
    ['TOKENS', 500000, '1', 'Billing quota'],
  ] as const)(
    'marks a channel test and retains its exported charge in %s mode',
    (unit, quotaPerUnit, amount, amountUnit) => {
      const config = useSystemConfigStore.getState().config
      useSystemConfigStore.getState().setConfig({
        currency: { ...config.currency, quotaDisplayType: unit, quotaPerUnit },
      })
      try {
        const t = (key: string) => key
        const header = getLogCsvHeader(true, t)
        const row = getLogCsvRow(
          {
            ...consumeLog,
            quota: 1,
            other: JSON.stringify({ channel_test: true }),
          },
          true,
          t
        )
        expect(row[header.indexOf('Type')]).toBe('Consume')
        expect(row[header.indexOf('Recorded consumption amount')]).toBe(amount)
        expect(row[header.indexOf('Amount unit')]).toBe(amountUnit)
        expect(row[header.indexOf('Details')]).toBe('Channel test')
      } finally {
        useSystemConfigStore.getState().setConfig(config)
      }
    }
  )

  test.each(['USD', 'CNY', 'CUSTOM', 'TOKENS'] as const)(
    'stage rows sum to the visible net charge in %s and assign tokens to generation only',
    (unit) => {
      const config = useSystemConfigStore.getState().config
      useSystemConfigStore.getState().setConfig({
        currency: {
          ...config.currency,
          quotaDisplayType: unit,
          quotaPerUnit: 3,
          usdExchangeRate: 2,
          customCurrencyExchangeRate: 7,
        },
      })
      try {
        const t = (s: string) => s
        const header = getLogCsvHeader(true, t)
        const project = (stage: string, quota: number) =>
          getLogCsvRow(
            {
              ...consumeLog,
              model_name: 'seedance-enhance',
              quota,
              other: JSON.stringify({
                seedance_usage_stage: stage,
                seedance_total_quota: 2,
                seedance_generation_quota: 1,
                seedance_base_model: 'seedance',
                money_snapshot: { amount: '3.45' },
              }),
            },
            true,
            t
          )
        const generation = project('generation', 1)
        const enhancement = project('enhancement', 1)
        const total = project('total', 2)
        const amount = header.indexOf('Recorded consumption amount')
        const scale = (cell: string) => Math.round(Number(cell) * 1e8)
        expect(scale(generation[amount]) + scale(enhancement[amount])).toBe(
          scale(total[amount])
        )
        expect(generation[header.indexOf('Model')]).toBe('seedance')
        expect(enhancement[header.indexOf('Model')]).toBe('seedance-enhance')
        expect(generation[header.indexOf('Output Tokens')]).toBe('16')
        expect(enhancement[header.indexOf('Output Tokens')]).toBe('')
        expect(generation[header.indexOf('Details')]).toBe(
          'Source video generation'
        )
        expect(enhancement[header.indexOf('Details')]).toBe('Video enhancement')
        expect(enhancement[header.indexOf('Historical CNY amount')]).toBe(
          '3.45'
        )
      } finally {
        useSystemConfigStore.getState().setConfig(config)
      }
    }
  )
  test('header in the user view has no user or channel column', async () => {
    const t = await chineseTranslator()

    const header = getLogCsvHeader(false, t)

    expect(header[0]).toBe('时间')
    expect(header).not.toContain('用户')
    expect(header).not.toContain('渠道')
  })

  test('administrator row shows the user and channel next to the matching header', async () => {
    const t = await chineseTranslator()

    const header = getLogCsvHeader(true, t)
    const row = getLogCsvRow(consumeLog, true, t)

    expect(row).toHaveLength(header.length)
    expect(row[header.indexOf('用户')]).toBe('alice')
    expect(row[header.indexOf('渠道')]).toBe('#162 azure')
  })

  test('consume log row matches the log table values', async () => {
    const t = await chineseTranslator()

    expect(getLogCsvRow(consumeLog, false, t)).toEqual([
      '2026-10-12 08:30:05',
      '消费',
      'prod',
      'default',
      'gpt-4o-mini',
      '是',
      '2008',
      '16',
      '1906',
      '15',
      '0.5',
      'USD',
      '3s',
      '203.0.113.9',
      'req-1',
      '',
      'Historical exchange rate unavailable',
      '',
    ])
  })

  test('refund exports signed amounts and retains the recorded CNY snapshot', async () => {
    const t = await chineseTranslator()
    const header = getLogCsvHeader(false, t)
    const row = getLogCsvRow(
      {
        ...consumeLog,
        type: 6,
        other: JSON.stringify({
          money_snapshot: {
            exchange_rate: '7.3',
            quota_per_unit: '500000',
            amount: '-3.65000000',
          },
        }),
      },
      false,
      t
    )
    expect(row[header.indexOf('Recorded consumption amount')]).toBe('-0.5')
    expect(row[header.indexOf('Historical CNY amount')]).toBe('-3.65000000')
    expect(row[header.indexOf('Historical conversion note')]).toBe('')
  })

  test('cache write cell counts OpenAI 12-hour writes once as part of the total', async () => {
    const t = await chineseTranslator()
    const header = getLogCsvHeader(false, t)

    const row = getLogCsvRow(
      {
        ...consumeLog,
        other: JSON.stringify({
          cache_tokens: 1906,
          cache_creation_tokens: 1500,
          cache_creation_ratio: 1.25,
          cache_creation_tokens_12h: 1000,
          cache_creation_ratio_12h: 2.5,
        }),
      },
      false,
      t
    )

    expect(row[header.indexOf('Cache Write')]).toBe('1500')
  })

  test('top-up log row leaves usage cells empty and shows the translated content', async () => {
    const t = await chineseTranslator()
    const topup: UsageLog = {
      ...consumeLog,
      type: 1,
      content: 'Recharged $5',
      other: JSON.stringify({
        content_parts: [
          { key: 'Recharged {{amount}}', params: { amount: '$5' } },
        ],
      }),
    }

    const row = getLogCsvRow(topup, false, t)

    expect(row.slice(1, 2)).toEqual(['充值'])
    expect(row.slice(5, 12)).toEqual(['', '', '', '', '', '', ''])
    expect(row.at(-1)).toBe('充值 $5')
  })

  test('cells are quoted and text that starts a formula stays text', () => {
    expect(
      toCsvLine(['=HYPERLINK("x")', '-12.5', '+cmd', 'a"b', 'two\nlines'])
    ).toBe(`"'=HYPERLINK(""x"")","-12.5","'+cmd","a""b","two\nlines"\r\n`)
  })

  test('spreadsheet formula prefixes stay text after whitespace and in full-width input', () => {
    expect(toCsvLine(['  =1+1', '\n@name', '＋123', '＝1', '研发组'])).toBe(
      `"'  =1+1","'\n@name","'＋123","'＝1","研发组"\r\n`
    )
  })
})
