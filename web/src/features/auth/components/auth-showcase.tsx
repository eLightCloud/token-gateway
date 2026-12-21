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
import { Activity, Layers3, ShieldCheck } from 'lucide-react'
import { useTranslation } from 'react-i18next'

const HIGHLIGHTS = [
  {
    icon: Layers3,
    titleKey: 'One API for every workflow',
    descriptionKey: 'Connect existing SDKs and tools through a compatible API.',
  },
  {
    icon: ShieldCheck,
    titleKey: 'Access with clear boundaries',
    descriptionKey: 'Manage identities, keys, quotas, and usage in one place.',
  },
  {
    icon: Activity,
    titleKey: 'Visibility at every request',
    descriptionKey: 'Keep routing, metering, and operations observable.',
  },
] as const

export function AuthShowcase() {
  const { t } = useTranslation()

  return (
    <aside className='auth-showcase' aria-label={t('Platform highlights')}>
      <div>
        <div className='auth-showcase-eyebrow'>
          <span aria-hidden='true' />
          {t('Enterprise AI access')}
        </div>
        <h2>{t('One secure gateway for every model.')}</h2>
        <p>
          {t(
            'A single place to connect models, manage access, and understand every request.'
          )}
        </p>
      </div>

      <ul className='auth-showcase-list'>
        {HIGHLIGHTS.map((item) => {
          const Icon = item.icon
          return (
            <li key={item.titleKey}>
              <span className='auth-showcase-icon'>
                <Icon aria-hidden='true' />
              </span>
              <div>
                <strong>{t(item.titleKey)}</strong>
                <p>{t(item.descriptionKey)}</p>
              </div>
            </li>
          )
        })}
      </ul>

      <div className='auth-showcase-endpoint'>
        <span>OPENAI-COMPATIBLE API</span>
        <code>POST /v1/chat/completions</code>
      </div>
    </aside>
  )
}
