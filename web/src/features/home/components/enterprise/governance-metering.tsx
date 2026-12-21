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
import { KeyRound, ReceiptText, Route, UsersRound } from 'lucide-react'
import { useTranslation } from 'react-i18next'

const GOVERNANCE_ITEMS = [
  {
    icon: UsersRound,
    titleKey: 'Accounts and permissions',
    descriptionKey:
      'Employees sign in with enterprise accounts and use their own API Keys. Administrators manage members, roles, and organization visibility without sharing upstream accounts.',
  },
  {
    icon: KeyRound,
    titleKey: 'Key-level boundaries',
    descriptionKey:
      'Set quotas, available models, IP restrictions, and expiry on each key. A lost or offboarded employee’s key can be disabled independently.',
  },
  {
    icon: Route,
    titleKey: 'Channels and continuity',
    descriptionKey:
      'Administrators manage model channels, priorities, and weights. Retry and failover policies are handled by the gateway instead of each employee’s tool.',
  },
  {
    icon: ReceiptText,
    titleKey: 'Metering and attribution',
    descriptionKey:
      'Record input and output tokens, model, channel, and charges for each request. Organization reports aggregate member usage during valid membership periods.',
  },
] as const

export function GovernanceMetering() {
  const { t } = useTranslation()

  return (
    <section
      className='home-section'
      id='governance'
      aria-labelledby='governance-title'
    >
      <div className='home-shell'>
        <div className='home-section-heading'>
          <div className='home-section-kicker'>
            {t('Governance and metering')}
          </div>
          <h2 className='home-section-title' id='governance-title'>
            {t(
              'Control who can use AI, how much they can use, and what each request costs'
            )}
          </h2>
          <p className='home-section-copy'>
            {t(
              'The enterprise manages policies centrally; employees see their own keys and usage. Organizations provide reporting views and do not replace personal accounts as the deduction subject.'
            )}
          </p>
        </div>

        <div className='enterprise-governance-grid'>
          {GOVERNANCE_ITEMS.map((item) => {
            const Icon = item.icon
            return (
              <article
                className='enterprise-governance-card'
                key={item.titleKey}
              >
                <span className='enterprise-card-icon'>
                  <Icon aria-hidden='true' />
                </span>
                <h3>{t(item.titleKey)}</h3>
                <p>{t(item.descriptionKey)}</p>
              </article>
            )
          })}
        </div>

        <div className='enterprise-role-grid'>
          <article>
            <span>{t('For enterprise administrators')}</span>
            <h3>{t('One place for policies and oversight')}</h3>
            <p>
              {t(
                'Manage members, model channels, key policies, usage reports, and request investigations.'
              )}
            </p>
          </article>
          <article>
            <span>{t('For employees')}</span>
            <h3>{t('One key for daily coding tools')}</h3>
            <p>
              {t(
                'Create and protect a personal API Key, configure approved tools, and review personal usage and request results.'
              )}
            </p>
          </article>
        </div>
      </div>
    </section>
  )
}
