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
import { Trans, useTranslation } from 'react-i18next'

import { useStatus } from '@/hooks/use-status'

import { AccessActions } from '../access-actions'
import { GatewayDiagram } from '../gateway-diagram'

interface HeroProps {
  className?: string
  isAuthenticated?: boolean
}

export function Hero(props: HeroProps) {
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

  return (
    <section className='home-hero'>
      <div className='public-shell home-hero-layout'>
        <div>
          <div className='home-eyebrow'>
            <span className='home-eyebrow-dot' />
            {t('Enterprise AI API access and operations platform')}
          </div>
          <h1 className='home-hero-title'>
            <Trans
              i18nKey='Build enterprise AI access<line/>that <accent>keeps running</accent>'
              components={{ line: <br />, accent: <span /> }}
            />
          </h1>
          <p className='home-hero-lede'>
            {t(
              'Connect models and channels through an OpenAI-compatible API. Manage failover, metering, organization reports and support in one platform so teams can focus on delivery.'
            )}
          </p>
          <div className='home-hero-actions' aria-label={t('Primary actions')}>
            <AccessActions
              isAuthenticated={props.isAuthenticated}
              showCatalog
            />
          </div>
          <dl className='home-proof-grid'>
            {[
              ['40+', t('Upstream models and providers')],
              [t('2 modes'), t('Private deployment and online service')],
              [t('3 types'), t('Relational database support')],
              [t('1 API'), t('OpenAI-compatible access')],
            ].map(([value, label]) => (
              <div key={label}>
                <dt className='home-proof-value'>{value}</dt>
                <dd className='home-proof-label'>{label}</dd>
              </div>
            ))}
          </dl>
        </div>
        <GatewayDiagram address={gatewayAddress} />
      </div>
    </section>
  )
}
