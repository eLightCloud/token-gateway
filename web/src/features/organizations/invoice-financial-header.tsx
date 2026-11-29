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
import { ChevronDown } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import { CardHeader, CardTitle } from '@/components/ui/card'
import {
  Collapsible,
  CollapsibleContent,
  CollapsibleTrigger,
} from '@/components/ui/collapsible'

import { OrganizationInvoiceFinancialNotes } from './invoice-financial-notes'
import type { OrganizationInvoice } from './invoice-types'

export function OrganizationInvoiceFinancialHeader(props: {
  invoice?: OrganizationInvoice
  isLoading: boolean
}) {
  const { t } = useTranslation()
  const invoice = props.isLoading ? undefined : props.invoice

  return (
    <Collapsible
      key={
        invoice
          ? `${invoice.period.start_date}:${invoice.period.end_date}`
          : undefined
      }
    >
      <CardHeader className='flex min-h-10 flex-wrap items-center justify-between gap-x-2 gap-y-0 py-1'>
        <CardTitle>
          <h3>{t('Account financial summary')}</h3>
        </CardTitle>
        {invoice ? (
          <CollapsibleTrigger
            render={
              <Button
                variant='ghost'
                size='sm'
                className='group/notes text-muted-foreground'
              />
            }
          >
            {t('Accounting notes')}
            <ChevronDown
              aria-hidden='true'
              data-icon='inline-end'
              className='group-aria-expanded/notes:rotate-180'
            />
          </CollapsibleTrigger>
        ) : null}
      </CardHeader>
      {invoice ? (
        <CollapsibleContent>
          <OrganizationInvoiceFinancialNotes invoice={invoice} />
        </CollapsibleContent>
      ) : null}
    </Collapsible>
  )
}
