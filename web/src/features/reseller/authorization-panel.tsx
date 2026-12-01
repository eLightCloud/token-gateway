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
import { useState, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import {
  Collapsible,
  CollapsibleContent,
  CollapsibleTrigger,
} from '@/components/ui/collapsible'

export function ResellerAuthorizationPanel(props: {
  children: ReactNode
  summary: ReactNode
  readOnly?: boolean
  notice?: string
}) {
  const { t } = useTranslation()
  // Mount the editor on demand, then keep its draft when it is collapsed.
  const [editing, setEditing] = useState<boolean | null>(null)
  const open = editing === true && !props.readOnly
  return (
    <Collapsible open={open} onOpenChange={setEditing} className='space-y-3'>
      <CollapsibleTrigger
        disabled={props.readOnly}
        render={<Button variant='outline' />}
      >
        {open ? t('Collapse') : t('Edit')}
      </CollapsibleTrigger>
      {props.notice && (
        <p role='status' className='text-muted-foreground text-sm'>
          {props.notice}
        </p>
      )}
      {!open && props.summary}
      <CollapsibleContent keepMounted={editing !== null}>
        {props.children}
      </CollapsibleContent>
    </Collapsible>
  )
}
