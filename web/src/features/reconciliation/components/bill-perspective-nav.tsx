import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'

import { BILL_PERSPECTIVES } from '../constants'
import type { BillPerspective } from '../types'

export function BillPerspectiveNav(props: {
  value?: BillPerspective
  onChange: (value: BillPerspective) => void
}) {
  const { t } = useTranslation()
  return (
    <div
      data-slot='bill-perspectives'
      className='border-border flex w-fit max-w-full flex-wrap rounded-lg border p-0.5'
    >
      {BILL_PERSPECTIVES.map((item) => (
        <Button
          key={item.value}
          type='button'
          size='sm'
          variant={props.value === item.value ? 'secondary' : 'ghost'}
          aria-pressed={props.value === item.value}
          onClick={() => props.onChange(item.value)}
        >
          {t(item.labelKey)}
        </Button>
      ))}
    </div>
  )
}
