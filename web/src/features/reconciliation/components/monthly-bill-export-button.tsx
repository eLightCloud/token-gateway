import { useId, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Field, FieldTitle } from '@/components/ui/field'
import { ToggleGroup, ToggleGroupItem } from '@/components/ui/toggle-group'
import { BillingExportButton } from '@/features/billing-export/report-export-button'
import {
  getBeijingMonthDateRange,
  getBeijingMonthToDateRange,
  unixTimestampToBeijingDateInput,
} from '@/lib/beijing-time'
import { ROLE } from '@/lib/roles'
import { useAuthStore } from '@/stores/auth-store'

import { downloadMonthlyBill } from '../monthly-bill-download'

type MonthlyBillKind = 'customer' | 'channel'
type MonthlyBillPeriod = 'current' | 'previous'

export function MonthlyBillExportButton(props: {
  kind: MonthlyBillKind
  from: number
}) {
  const { t } = useTranslation()
  const isRoot = useAuthStore(
    (state) => state.auth.user?.role === ROLE.SUPER_ADMIN
  )
  const label = useId()
  const [openedAt, setOpenedAt] = useState(Date.now)
  const [period, setPeriod] = useState<MonthlyBillPeriod>('current')
  if (!isRoot) return null

  const current = getBeijingMonthToDateRange(openedAt)
  const previous = getBeijingMonthDateRange(openedAt, -1)
  const range = period === 'current' ? current : previous
  const title = t('Export monthly bill')
  const kinds: MonthlyBillKind[] =
    props.kind === 'channel' ? ['channel', 'customer'] : ['customer', 'channel']
  const files = kinds.map((kind) => {
    const url = `/api/reconciliation/transactions/monthly-export?kind=${kind}&period=${period}`
    return {
      file: kind === 'customer' ? t('Customer bill') : t('Channel bill'),
      url,
      run: (signal: AbortSignal) => {
        if (getBeijingMonthDateRange().startDate !== current.startDate) {
          throw new Error(
            'The billing month changed. Reopen the export dialog.'
          )
        }
        return downloadMonthlyBill(url, signal)
      },
    }
  })

  return (
    <BillingExportButton
      triggerLabel={title}
      report={{
        ...files[0],
        files,
        title,
        format: 'ZIP',
        description: t(
          'Download a platform-wide Excel summary and daily CSV files with one row per request. Page filters do not apply.'
        ),
        range: `${range.startDate} – ${range.endDate}`,
      }}
      selection={{
        onOpen: () => {
          const now = Date.now()
          const selected = unixTimestampToBeijingDateInput(props.from).slice(
            0,
            7
          )
          setOpenedAt(now)
          setPeriod(
            selected === getBeijingMonthDateRange(now, -1).effectiveMonth
              ? 'previous'
              : 'current'
          )
        },
        invalid: false,
        editor: (
          <Field orientation='horizontal' className='mb-4 flex-wrap'>
            <FieldTitle id={label}>{t('Billing period')}</FieldTitle>
            <ToggleGroup
              size='sm'
              variant='outline'
              aria-labelledby={label}
              value={[period]}
              onValueChange={([next]) => {
                if (next === 'current' || next === 'previous') setPeriod(next)
              }}
            >
              <ToggleGroupItem value='current'>
                {t('Current month')}
              </ToggleGroupItem>
              <ToggleGroupItem value='previous'>
                {t('Previous month')}
              </ToggleGroupItem>
            </ToggleGroup>
          </Field>
        ),
      }}
    />
  )
}
