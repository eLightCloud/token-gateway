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

import { AccessActions } from '../access-actions'
import { HomeLink } from '../home-link'
import { WorkspaceDiagram } from './workspace-diagram'

export function EnterpriseHero(props: { isAuthenticated?: boolean }) {
  const { t } = useTranslation()

  return (
    <section className='home-hero'>
      <div className='public-shell home-hero-layout'>
        <div>
          <div className='home-eyebrow'>
            <span className='home-eyebrow-dot' aria-hidden='true' />
            {t('A unified AI API gateway for enterprise teams')}
          </div>
          <h1 className='home-hero-title'>
            <Trans
              i18nKey='Keep your tools.<line/><accent>Unify enterprise AI access.</accent>'
              components={{ line: <br />, accent: <span /> }}
            />
          </h1>
          <p className='home-hero-lede'>
            {t(
              'Lighting is not another IDE. It sits between your coding tools and model services, so employees keep their workflows while the enterprise manages keys, permissions, metering, and logs through one gateway.'
            )}
          </p>
          <div className='home-hero-actions' aria-label={t('Primary actions')}>
            <AccessActions isAuthenticated={props.isAuthenticated} />
            <HomeLink
              href='#quickstart'
              className='home-button home-button-secondary home-button-large'
            >
              {t('View integration steps')}
            </HomeLink>
          </div>
          <dl className='home-proof-grid'>
            {[
              ['1', t('Enterprise API entry point')],
              ['40+', t('Upstream models and providers')],
              ['3', t('IDE, coding, and configuration tools')],
              [t('End-to-end'), t('Identity, metering, and request logs')],
            ].map(([value, label]) => (
              <div key={label}>
                <dt className='home-proof-value'>{value}</dt>
                <dd className='home-proof-label'>{label}</dd>
              </div>
            ))}
          </dl>
        </div>
        <WorkspaceDiagram />
      </div>
    </section>
  )
}
