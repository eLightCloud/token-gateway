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

import { formatTimestampInBeijingTime } from '@/lib/beijing-time'

import type { OrganizationInvoice } from './invoice-types'

export function OrganizationInvoiceFinancialNotes(props: {
  invoice: OrganizationInvoice
}) {
  const { t } = useTranslation()
  const coverage = props.invoice.coverage
  return (
    <div className='text-muted-foreground max-w-prose space-y-1 px-4 pb-3 text-sm'>
      <p>
        {t(
          'Confirmed consumption includes confirmed task fees awaiting settlement. Wallet flows show only amounts posted on the covered dates.'
        )}
      </p>
      <p>
        {t(
          'Wallet charges cover AI usage, including recorded task precharges and extra charges, before refunds. Deduction totals also include administrator and other deductions.'
        )}{' '}
        {t(
          'Refunds are included in other inflow, not added again. Unresolved expenses are described in the review notice.'
        )}
      </p>
      {coverage.as_of ? (
        <p>
          {t(
            'Balances are shown through {{cutoff}} (Beijing time). Opening and closing balances are unavailable across gaps.',
            { cutoff: formatTimestampInBeijingTime(coverage.as_of) }
          )}
        </p>
      ) : null}
    </div>
  )
}
