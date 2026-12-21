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
import { ChevronDown, ListFilter } from 'lucide-react'
import type { ReactNode } from 'react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import {
  Collapsible,
  CollapsibleContent,
  CollapsibleTrigger,
} from '@/components/ui/collapsible'

type BillingFilterPanelProps = {
  children: ReactNode
  actions?: ReactNode
  leading?: ReactNode
  dateRange?: string
  activeCount?: number
  status?: ReactNode
}

export function BillingFilterPanel(props: BillingFilterPanelProps) {
  const { t } = useTranslation()
  return (
    <Collapsible data-slot='table-filters' className='min-w-0'>
      <div className='flex min-w-0 flex-wrap items-center gap-x-3 gap-y-1.5'>
        {props.leading}
        <CollapsibleTrigger
          render={
            <Button
              type='button'
              variant='outline'
              className='group h-9 sm:h-8'
            />
          }
        >
          <ListFilter data-icon='inline-start' aria-hidden='true' />
          {t('Filters')}
          {Boolean(props.activeCount) && (
            <span className='bg-muted rounded-full px-1.5 text-xs tabular-nums'>
              {props.activeCount}
            </span>
          )}
          <ChevronDown
            data-icon='inline-end'
            aria-hidden='true'
            className='group-aria-expanded:rotate-180'
          />
        </CollapsibleTrigger>
        {props.dateRange && (
          <span className='text-muted-foreground text-xs tabular-nums'>
            <span className='sr-only'>
              {t('Billing period (Beijing time)')}{' '}
            </span>
            {props.dateRange}
          </span>
        )}
        {props.actions && (
          <div className='ml-auto flex min-w-0 flex-wrap items-center gap-1.5'>
            {props.actions}
          </div>
        )}
      </div>
      {props.status}
      <CollapsibleContent
        keepMounted
        className='bg-muted/25 mt-2 rounded-lg border p-2.5'
      >
        {props.children}
      </CollapsibleContent>
    </Collapsible>
  )
}
