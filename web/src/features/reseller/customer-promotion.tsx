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

export function CustomerPromotionHelp() {
  const { t } = useTranslation()
  return (
    <div className='text-muted-foreground space-y-1 text-sm'>
      <p>
        {t(
          'Customers pay your settlement rate for each channel by default. You can set a customer rate up to 0.10 below your settlement rate on each eligible channel. You cover the difference.'
        )}
      </p>
      <p>
        {t(
          'If a higher settlement rate raises the minimum above your saved customer rate, new requests use the new minimum.'
        )}
      </p>
    </div>
  )
}
