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
import { ArrowRight, Cloud, Laptop, Orbit } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { DEFAULT_LOGO } from '@/lib/constants'

export function WorkspaceDiagram() {
  const { t } = useTranslation()

  return (
    <div
      className='home-gateway workspace-diagram'
      role='group'
      aria-label={t('Employee tools, enterprise gateway, and model services')}
    >
      <div className='home-gateway-top'>
        <div className='home-gateway-product'>
          <img className='lighting-mark' src={DEFAULT_LOGO} alt='' />
          <div>
            <small>Lighting gateway</small>
            <strong>{t('Enterprise AI workspace')}</strong>
          </div>
        </div>
        <span className='home-live'>{t('Unified access')}</span>
      </div>
      <div className='home-gateway-body'>
        <div className='home-flow-nodes'>
          <div className='home-node'>
            <span className='home-node-icon'>
              <Laptop aria-hidden='true' />
            </span>
            <small>{t('Employee tools')}</small>
            <strong>IDE · Coding agents</strong>
            <p>WorkBuddy · Claude Code · Codex</p>
          </div>
          <div className='home-flow-arrow' aria-hidden='true'>
            <ArrowRight />
            <span>{t('API Key')}</span>
          </div>
          <div className='home-node home-node-primary'>
            <span className='home-node-icon'>
              <Orbit aria-hidden='true' />
            </span>
            <small>{t('Enterprise control plane')}</small>
            <strong>Lighting</strong>
            <div className='home-route-tags'>
              <span>{t('Identity')}</span>
              <span>{t('Routing')}</span>
              <span>{t('Metering')}</span>
            </div>
          </div>
          <div className='home-flow-arrow' aria-hidden='true'>
            <ArrowRight />
            <span>{t('Unified API')}</span>
          </div>
          <div className='home-node'>
            <span className='home-node-icon'>
              <Cloud aria-hidden='true' />
            </span>
            <small>{t('Model services')}</small>
            <strong>OpenAI · Claude · Gemini</strong>
            <p>{t('Channels managed by administrators')}</p>
          </div>
        </div>
        <div className='home-endpoint'>
          <span>{t('One request path for every tool')}</span>
          <code>POST /v1/chat/completions</code>
          <div className='home-endpoint-meta'>
            <span>{t('Identity and permission checks')}</span>
            <strong>{t('Usage and request logs')}</strong>
          </div>
        </div>
      </div>
    </div>
  )
}
