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
import { useTranslation } from 'react-i18next'

import { CopyButton } from '@/components/copy-button'
import { useStatus } from '@/hooks/use-status'

const STEPS = [
  {
    titleKey: 'Sign in and create an API Key',
    descriptionKey:
      'Use your enterprise account to create a key under API Keys. Set its quota, available models, IP restrictions, and expiry as required by your role.',
  },
  {
    titleKey: 'Enter the connection details in your tool',
    descriptionKey:
      'Use this site as the gateway and the new key as the API Key. Select the OpenAI-compatible protocol when the tool asks for one.',
  },
  {
    titleKey: 'Choose a model and start coding',
    descriptionKey:
      'Select a model enabled by your administrator in your IDE, coding agent, or CC Switch profile. Your existing coding workflow stays the same.',
  },
  {
    titleKey: 'Return to the console to review usage',
    descriptionKey:
      'Check request status, model, tokens, latency, and charges in Usage Logs. Authorized administrators can review organization summaries.',
  },
] as const

export function QuickstartSection() {
  const { t } = useTranslation()
  const { status } = useStatus()
  let configuredServerAddress = ''
  if (typeof status?.server_address === 'string') {
    configuredServerAddress = status.server_address
  } else if (typeof status?.data?.server_address === 'string') {
    configuredServerAddress = status.data.server_address
  }
  const gatewayAddress = (
    configuredServerAddress ||
    (typeof window !== 'undefined' ? window.location.origin : '') ||
    'https://yourdomain.com'
  ).replace(/\/+$/, '')
  const openAIBaseUrl = `${gatewayAddress}/v1`

  return (
    <section
      className='home-section home-section-muted'
      id='quickstart'
      aria-labelledby='quickstart-title'
    >
      <div className='home-shell enterprise-quickstart'>
        <div>
          <div className='home-section-heading'>
            <div className='home-section-kicker'>
              {t('Employee quickstart')}
            </div>
            <h2 className='home-section-title' id='quickstart-title'>
              {t('From API Key to the first coding request in four steps')}
            </h2>
            <p className='home-section-copy'>
              {t(
                'Employees only need their enterprise account and a personal API Key. Upstream channels and provider credentials remain with the administrator.'
              )}
            </p>
          </div>
          <ol className='enterprise-step-list'>
            {STEPS.map((step, index) => (
              <li key={step.titleKey}>
                <span>{String(index + 1).padStart(2, '0')}</span>
                <div>
                  <h3>{t(step.titleKey)}</h3>
                  <p>{t(step.descriptionKey)}</p>
                </div>
              </li>
            ))}
          </ol>
        </div>

        <aside
          className='enterprise-config-card'
          aria-label={t('Example connection details')}
        >
          <div className='enterprise-config-heading'>
            <span>{t('Connection details')}</span>
            <strong>{t('Current site example')}</strong>
          </div>
          <dl>
            <div>
              <dt>{t('Gateway address')}</dt>
              <dd>
                <code>{gatewayAddress}</code>
              </dd>
            </div>
            <div>
              <dt>OpenAI Base URL</dt>
              <dd>
                <code>{openAIBaseUrl}</code>
                <CopyButton
                  value={openAIBaseUrl}
                  variant='outline'
                  size='sm'
                  tooltip={t('Copy OpenAI Base URL')}
                  successTooltip={t('Copied!')}
                />
              </dd>
            </div>
            <div>
              <dt>API Key</dt>
              <dd>{t('Created separately in the console')}</dd>
            </div>
            <div>
              <dt>{t('Available models')}</dt>
              <dd>{t('Subject to your account and key permissions')}</dd>
            </div>
          </dl>
          <div className='enterprise-config-endpoint'>
            <span>{t('Chat request endpoint')}</span>
            <code>POST /v1/chat/completions</code>
          </div>
          <p>
            {t(
              'If a tool only asks for a gateway domain, use the gateway address without /v1. Keep your API Key private and never commit it to a repository.'
            )}
          </p>
        </aside>
      </div>
    </section>
  )
}
