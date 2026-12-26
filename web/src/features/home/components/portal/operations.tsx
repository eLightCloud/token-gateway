import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import { NativeSelect, NativeSelectOption } from '@/components/ui/native-select'
import { formatNumber } from '@/lib/format'

import { paths } from './connection'
import { Choices } from './samples'

export function Governance() {
  const { t } = useTranslation()
  const [role, setRole] = useState(0)
  const examples = [
    {
      title: t('Allocate credit to three colleagues'),
      steps: [
        t(
          'Adjust individual wallet balances in User management. Allocate 500 and 300 units to two developers and 200 to a tester.'
        ),
        t(
          'Create a separate key per use case. Set a limit, model allowlist, IP restrictions and expiry. Key limits do not add funds.'
        ),
        t(
          'Disable the relevant account or key when a member leaves or a project ends. Check the last usage record.'
        ),
      ],
      heading: t('Engineering · Wallet usage'),
      total: `${formatNumber(480)} / ${formatNumber(1000)}`,
      label: t('Used / Total allocated'),
      rows: [
        [t('Engineering · Lin'), 312, 500],
        [t('Engineering · Chen'), 130, 300],
        [t('QA · Li'), 38, 200],
      ],
    },
    {
      title: t('Review engineering usage and cost'),
      steps: [
        t(
          'Filter organization usage by membership period, model and time. Group by model to identify cost increases.'
        ),
        t(
          'Find unusual requests in organization logs. Reconcile confirmed spending and refunds against the statement for that period.'
        ),
        t(
          'The 1,000 units are the sum of initial allocations. Charges use individual wallets or subscriptions. Organization reports aggregate costs without resetting monthly budgets.'
        ),
      ],
      heading: t('Engineering · By model'),
      total: formatNumber(480),
      label: t('Confirmed spending in this period'),
      rows: [
        [t('Coding model'), 288, 480],
        [t('Chat model'), 144, 480],
        [t('Other models'), 48, 480],
      ],
    },
    {
      title: t('Check a single charge'),
      steps: [
        t(
          'Create separate keys for Codex and chat. Set a 120 unit limit for Codex against a wallet with 500 units.'
        ),
        t(
          'Check request ID, status, model, input and output tokens, latency and cost in usage logs. Cache, per-call and tiered pricing vary by model.'
        ),
        t(
          'A single wallet charge of 2 reduces the wallet balance and the remaining key limit by 2 each.'
        ),
      ],
      heading: t('Usage log · One request'),
      total: formatNumber(2),
      label: t('Credit spent · req_demo_01'),
      rows: [
        [t('Wallet balance'), 498, 500],
        [t('Codex key · Remaining'), 118, 120],
      ],
    },
  ] as const
  const example = examples[role]
  return (
    <section id='govern'>
      <div className='wrap'>
        <div className='k'>03　/　{t('Governance and metering')}</div>
        <h2>{t('Who gets the budget and where does it go?')}</h2>
        <Choices
          labels={[t('Platform admin'), t('Organization owner'), t('Member')]}
          current={role}
          onSelect={setRole}
        />
        <div className='pair'>
          <div>
            <h3>{example.title}</h3>
            <ol>
              {example.steps.map((step) => (
                <li key={step}>{step}</li>
              ))}
            </ol>
            <small>
              {t(
                'Example credit amounts. Visibility depends on role permissions.'
              )}
            </small>
          </div>
          <div className='panel'>
            <div className='row'>
              <b>{example.heading}</b>
              <span className='tag'>{t('Demo data')}</span>
            </div>
            <div className='stat'>{example.total}</div>
            <small>{example.label}</small>
            {example.rows.map(([label, value, limit]) => (
              <div key={label} className='people'>
                <div className='row'>
                  {label}
                  <small>
                    {formatNumber(value)} / {formatNumber(limit)}
                  </small>
                </div>
                <div className='bar'>
                  <i style={{ width: `${(value / limit) * 100}%` }} />
                </div>
              </div>
            ))}
          </div>
        </div>
      </div>
    </section>
  )
}

export function Monitoring({
  onProtocol,
}: {
  onProtocol: (i: number) => void
}) {
  const { t } = useTranslation()
  const [filter, setFilter] = useState('all')
  const [selected, setSelected] = useState(0)
  const coding = t('Coding model'),
    chat = t('Chat model')
  const records = [
    {
      time: '10:42:16',
      model: coding,
      protocol: 1,
      status: 200,
      latency: '1.4 s',
      input: 1280,
      output: 296,
      cost: 2,
      note: t(
        'Check pricing details by request ID and compare the wallet balance with the remaining key limit.'
      ),
    },
    {
      time: '10:39:20',
      model: chat,
      protocol: 2,
      status: 429,
      latency: '0.2 s',
      note: t(
        'Rate limit reached. Reduce concurrency and wait before retrying.'
      ),
    },
    {
      time: '10:35:08',
      model: chat,
      protocol: 0,
      status: 200,
      latency: '0.9 s',
      input: 864,
      output: 156,
      cost: 1,
      note: t(
        'Request succeeded. If the tool still fails, check its protocol, streaming and tool support.'
      ),
    },
    {
      time: '10:28:43',
      model: coding,
      protocol: 1,
      status: 403,
      latency: '0.1 s',
      note: t(
        'The model is missing from the key allowlist. Check permissions or select an authorized model.'
      ),
    },
  ]
  const visible = records
    .map((item, i) => ({ ...item, i }))
    .filter(
      (item) =>
        filter === 'all' || (item.status === 200) === (filter === 'success')
    )
  const row = visible.find((r) => r.i === selected) ?? visible[0]
  const fields = [
    [t('Request ID'), `req_demo_0${row.i + 1}`],
    [t('Latency'), row.latency],
    [
      t('Input / output tokens'),
      row.input
        ? `${formatNumber(row.input)} / ${formatNumber(row.output)}`
        : '—',
    ],
    [t('Credit spent'), row.cost ? formatNumber(row.cost) : '—'],
  ]
  return (
    <section id='monitor'>
      <div className='wrap'>
        <div className='row'>
          <div>
            <div className='k'>04　/　{t('Usage monitoring')}</div>
            <h2>{t('Trace request latency and cost')}</h2>
          </div>
          <div className='flex items-center gap-3'>
            <span className='tag'>{t('Demo data')}</span>
            <a className='btn' href='/usage-logs'>
              {t('View my logs')} ↗
            </a>
          </div>
        </div>
        <p className='lead'>
          {t(
            'Select a sample request to see its endpoint, token usage or failure reason. Your actual logs are available in the console according to your permissions.'
          )}
        </p>
        <div className='trace-grid'>
          <div className='panel'>
            <div className='row'>
              <h3>{t('Recent requests')}</h3>
              <label className='flex'>
                {t('Status')}
                <NativeSelect
                  id='filter'
                  value={filter}
                  onChange={(e) => setFilter(e.target.value)}
                >
                  <NativeSelectOption value='all'>
                    {t('All')}
                  </NativeSelectOption>
                  <NativeSelectOption value='success'>
                    {t('Success')}
                  </NativeSelectOption>
                  <NativeSelectOption value='failed'>
                    {t('Failed')}
                  </NativeSelectOption>
                </NativeSelect>
              </label>
            </div>
            <div id='records'>
              {visible.map((r) => (
                <Button
                  variant='outline'
                  key={r.time}
                  aria-pressed={row.i === r.i}
                  onClick={() => setSelected(r.i)}
                >
                  <span>
                    {r.model}
                    <small>
                      {r.time}　·　{r.latency}
                    </small>
                  </span>
                  <span className={r.status === 200 ? 'tag' : 'tag warn'}>
                    {r.status}
                  </span>
                </Button>
              ))}
            </div>
          </div>
          <div className='panel' id='trace' aria-live='polite'>
            <div className='row'>
              <h3>{t('Request details')}</h3>
              <span className={row.status === 200 ? 'tag' : 'tag warn'}>
                {row.status} {row.status === 200 ? t('Success') : t('Failed')}
              </span>
            </div>
            <pre>POST {paths('')[row.protocol]}</pre>
            <dl>
              {fields.map(([name, value]) => (
                <div key={name} className='row'>
                  <dt>{name}</dt>
                  <dd>{value}</dd>
                </div>
              ))}
            </dl>
            <p className='note'>{row.note}</p>
            <a href='#test' onClick={() => onProtocol(row.protocol)}>
              {t('View a test for this protocol')} ↑
            </a>
          </div>
        </div>
      </div>
    </section>
  )
}
