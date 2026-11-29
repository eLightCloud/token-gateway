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

import { toIntlLocale } from '@/i18n/languages'
import { formatNumber } from '@/lib/format'

export function ResellerUsageFacts({
  usage,
}: {
  usage?: Record<string, number> | null
}) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  if (!usage || Object.keys(usage).length === 0) return <>—</>
  const facts = [
    { label: t('Input Tokens'), value: usage.input_tokens },
    { label: t('Output Tokens'), value: usage.output_tokens },
    {
      label: t('Image count'),
      value:
        usage.image_count_used ??
        usage.image_count_returned ??
        usage.image_count,
    },
    {
      label: t('Duration (s)'),
      value:
        usage.seconds ??
        usage.duration_seconds ??
        usage.video_seconds ??
        usage.duration,
    },
    { label: t('Usage units'), value: usage.units },
    { label: t('Count'), value: usage.count },
    { label: t('Used tokens'), value: usage.tokens },
  ].filter(({ value }) => value !== undefined)
  if (!facts.length) return <>—</>
  return (
    <div className='min-w-32 space-y-1 whitespace-normal'>
      {facts.map(({ label, value }) => (
        <p key={label}>
          {label}: {formatNumber(value, locale)}
        </p>
      ))}
    </div>
  )
}
