import { useQueryClient } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'

import {
  billingDailyPilotAvailabilityKey,
  billingDailyPilotReportKey,
} from '@/features/billing-statements/query-keys'

import { SettingsSwitchField } from '../components/settings-form-layout'
import { useUpdateOption } from '../hooks/use-update-option'

export function BillingReportSettings(props: {
  enabled: boolean
  issuanceEnabled: boolean
  channelSnapshotEnabled: boolean
}) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const update = useUpdateOption()

  return (
    <div className='space-y-3'>
      <SettingsSwitchField
        controlId='channel-bill-snapshot-enabled'
        checked={props.channelSnapshotEnabled}
        disabled={update.isPending}
        label={t('Channel bill snapshots')}
        description={t('Update channel bills in the background')}
        onCheckedChange={(checked) => {
          update.mutate({
            key: 'billing_report_setting.channel_bill_snapshot_enabled',
            value: checked,
          })
        }}
      />
      <SettingsSwitchField
        controlId='billing-daily-pilot-enabled'
        checked={props.enabled}
        disabled={update.isPending}
        label={t('Daily billing summary pilot')}
        description={t(
          'Verified agent customer billing events only. Usage and historical currency amounts are outside this pilot.'
        )}
        onCheckedChange={(checked) => {
          update.mutate(
            {
              key: 'billing_report_setting.daily_pilot_enabled',
              value: checked,
            },
            {
              onSuccess: () => {
                void queryClient.invalidateQueries({
                  queryKey: billingDailyPilotAvailabilityKey,
                })
                void queryClient.invalidateQueries({
                  queryKey: billingDailyPilotReportKey,
                })
              },
            }
          )
        }}
      />
      <SettingsSwitchField
        controlId='organization-invoice-issuance-enabled'
        checked={props.issuanceEnabled}
        disabled={update.isPending}
        label={t('Official organization invoice issuance')}
        description={t(
          'Allow issuing completed organization invoices. Existing originals remain available for download.'
        )}
        onCheckedChange={(checked) => {
          update.mutate({
            key: 'billing_report_setting.organization_invoice_issuance_enabled',
            value: checked,
          })
        }}
      />
    </div>
  )
}
