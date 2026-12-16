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
import { useId } from 'react'
import { useTranslation } from 'react-i18next'

import { Combobox } from '@/components/ui/combobox'
import {
  Field,
  FieldDescription,
  FieldError,
  FieldLabel,
} from '@/components/ui/field'

import type { AssetKey } from '../api'

export function AssetKeyField(props: {
  keys: AssetKey[]
  value: string | null
  onChange: (value: string | null) => void
  disabled?: boolean
  error?: string
}) {
  const { t } = useTranslation()
  const id = useId()
  const disabled = props.disabled || !props.keys.length
  return (
    <Field data-disabled={disabled} data-invalid={!!props.error}>
      <FieldLabel htmlFor={id}>{t('API key')}</FieldLabel>
      <Combobox
        id={id}
        aria-label={t('API key')}
        value={props.value}
        onValueChange={props.onChange}
        options={props.keys.map((key) => ({
          value: String(key.id),
          label: `${key.name} #${key.id}`,
        }))}
        placeholder={t('Select an API key')}
        disabled={disabled}
        aria-invalid={!!props.error}
      />
      {!props.keys.length && (
        <FieldDescription>
          {t('No active API keys. Create or enable one in API Keys.')}
        </FieldDescription>
      )}
      <FieldError>{props.error}</FieldError>
    </Field>
  )
}
