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

import { AccessActions } from '../access-actions'
import { HomeLink } from '../home-link'

export function EnterpriseCTA(props: { isAuthenticated?: boolean }) {
  const { t } = useTranslation()

  return (
    <section className='home-cta' id='contact'>
      <div className='home-shell'>
        <div className='home-cta-box'>
          <div>
            <h2>
              {t(
                'Keep the tools employees know. Give the enterprise one control point.'
              )}
            </h2>
            <p>
              {t(
                'Start with an API Key, connect your IDE or coding agent, and return to the console for permissions, metering, and request monitoring.'
              )}
            </p>
          </div>
          <div className='home-cta-actions'>
            <AccessActions isAuthenticated={props.isAuthenticated} />
            <HomeLink
              href='#quickstart'
              className='home-button home-button-secondary home-button-large'
            >
              {t('View integration steps')}
            </HomeLink>
          </div>
        </div>
      </div>
    </section>
  )
}
