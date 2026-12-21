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
import {
  Activity,
  CircleCheck,
  CircleGauge,
  ListFilter,
  WalletCards,
} from 'lucide-react'
import { useTranslation } from 'react-i18next'

const MONITORING_ITEMS = [
  {
    icon: CircleCheck,
    titleKey: 'Did the request succeed?',
    descriptionKey: 'Filter by status code and inspect failure reasons.',
  },
  {
    icon: CircleGauge,
    titleKey: 'Where is the latency?',
    descriptionKey: 'Compare response time by model and channel.',
  },
  {
    icon: WalletCards,
    titleKey: 'How much was used?',
    descriptionKey: 'Review tokens, charges, and usage trends.',
  },
  {
    icon: ListFilter,
    titleKey: 'Which channel needs attention?',
    descriptionKey: 'Trace requests and review channel health.',
  },
] as const

const EXAMPLE_LOGS = [
  {
    status: '200',
    model: 'Claude / Sonnet',
    tokens: '8,420',
    latency: '1.8s',
    channel: 'A',
  },
  {
    status: '200',
    model: 'GPT / Codex',
    tokens: '12,680',
    latency: '2.4s',
    channel: 'B',
  },
  {
    status: '200',
    model: 'Gemini / Pro',
    tokens: '6,240',
    latency: '1.2s',
    channel: 'A',
  },
  {
    status: '429',
    model: 'Claude / Sonnet',
    tokens: '—',
    latency: '0.6s',
    channel: 'B',
  },
] as const

export function MonitoringSection() {
  const { t } = useTranslation()

  return (
    <section
      className='home-section home-section-muted'
      id='monitoring'
      aria-labelledby='monitoring-title'
    >
      <div className='home-shell enterprise-monitoring'>
        <div>
          <div className='home-section-heading'>
            <div className='home-section-kicker'>
              {t('Monitoring and observability')}
            </div>
            <h2 className='home-section-title' id='monitoring-title'>
              {t('See every request from employee tool to model channel')}
            </h2>
            <p className='home-section-copy'>
              {t(
                'The console connects operational and usage data. Employees can review their own activity, while authorized administrators can investigate organization usage and channel behavior.'
              )}
            </p>
          </div>
          <div className='enterprise-monitoring-list'>
            {MONITORING_ITEMS.map((item) => {
              const Icon = item.icon
              return (
                <article key={item.titleKey}>
                  <Icon aria-hidden='true' />
                  <div>
                    <h3>{t(item.titleKey)}</h3>
                    <p>{t(item.descriptionKey)}</p>
                  </div>
                </article>
              )
            })}
          </div>
        </div>

        <div className='enterprise-log-card'>
          <div className='enterprise-log-heading'>
            <div>
              <Activity aria-hidden='true' />
              <strong>{t('Usage Logs')}</strong>
            </div>
            <span>{t('Example data')}</span>
          </div>
          <div className='enterprise-log-table-wrap'>
            <table>
              <caption className='sr-only'>
                {t('Example request log fields and values')}
              </caption>
              <thead>
                <tr>
                  <th scope='col'>{t('Status')}</th>
                  <th scope='col'>{t('Model')}</th>
                  <th scope='col'>{t('Tokens')}</th>
                  <th scope='col'>{t('Latency')}</th>
                  <th scope='col'>{t('Channel')}</th>
                </tr>
              </thead>
              <tbody>
                {EXAMPLE_LOGS.map((log) => (
                  <tr key={`${log.status}-${log.model}`}>
                    <td>
                      <span
                        className={
                          log.status === '200'
                            ? 'enterprise-status-success'
                            : 'enterprise-status-error'
                        }
                      >
                        {log.status}
                      </span>
                    </td>
                    <td>{log.model}</td>
                    <td>{log.tokens}</td>
                    <td>{log.latency}</td>
                    <td>{log.channel}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
          <div className='enterprise-log-footer'>
            <span>{t('Model · Channel · Tokens · Latency · Status')}</span>
            <strong>{t('Filterable and traceable')}</strong>
          </div>
        </div>
      </div>
    </section>
  )
}
