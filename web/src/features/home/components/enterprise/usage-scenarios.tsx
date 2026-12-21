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
import { AppWindow, Bot, SlidersHorizontal } from 'lucide-react'
import { useTranslation } from 'react-i18next'

const TOOL_GROUPS = [
  {
    icon: AppWindow,
    labelKey: 'IDE and desktop tools',
    names: 'WorkBuddy · DSH · ZCode',
    descriptionKey:
      'Add the enterprise gateway in the tool’s model or provider settings, then choose from the models available to your account.',
  },
  {
    icon: Bot,
    labelKey: 'Coding agents',
    names: 'Claude Code · Codex · Qoder',
    descriptionKey:
      'Point the tool’s gateway address and API Key to Lighting while keeping familiar command-line and coding workflows.',
  },
  {
    icon: SlidersHorizontal,
    labelKey: 'Configuration tools',
    names: 'CC Switch',
    descriptionKey:
      'Save the enterprise address, key, and model as a separate profile, without distributing upstream provider accounts to employees.',
  },
] as const

export function UsageScenarios() {
  const { t } = useTranslation()

  return (
    <section
      className='home-section'
      id='scenarios'
      aria-labelledby='scenarios-title'
    >
      <div className='home-shell'>
        <div className='home-section-heading'>
          <div className='home-section-kicker'>
            {t('Keep existing workflows')}
          </div>
          <h2 className='home-section-title' id='scenarios-title'>
            {t(
              'From IDEs to coding agents, every tool uses one enterprise entry'
            )}
          </h2>
          <p className='home-section-copy'>
            {t(
              'Your tools provide the coding experience. Lighting provides model access and enterprise governance. Use each tool’s OpenAI-compatible or custom gateway settings as documented by that tool.'
            )}
          </p>
        </div>

        <div className='enterprise-tool-grid'>
          {TOOL_GROUPS.map((group) => {
            const Icon = group.icon
            return (
              <article className='enterprise-tool-card' key={group.labelKey}>
                <span className='enterprise-card-icon'>
                  <Icon aria-hidden='true' />
                </span>
                <span className='home-capability-label'>
                  {t(group.labelKey)}
                </span>
                <h3>{group.names}</h3>
                <p>{t(group.descriptionKey)}</p>
              </article>
            )
          })}
        </div>
        <p className='enterprise-section-note'>
          {t(
            'Field names and supported protocols vary by tool. Follow the tool’s documentation and use the models enabled by your enterprise administrator.'
          )}
        </p>
      </div>
    </section>
  )
}
