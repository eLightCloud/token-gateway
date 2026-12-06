import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import type { UseFormReturn } from 'react-hook-form'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import {
  FormControl,
  FormField,
  FormItem,
  FormLabel,
  FormMessage,
} from '@/components/ui/form'
import {
  Select,
  SelectContent,
  SelectGroup,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { api } from '@/lib/api'
import { requireServerSuccess } from '@/lib/server-error-message'

import type { ChannelFormValues } from '../../lib/channel-form'

type AssetStatus = { state: string; protocol: string; last_request_id?: string }
type AssetResponse = { success: boolean; message?: string; data: AssetStatus }

export function SeedanceAssetSettings(props: {
  form: UseFormReturn<ChannelFormValues>
  channelId: number | null
  locked: boolean
  canOperate: boolean
}) {
  const { t } = useTranslation()
  const client = useQueryClient()
  const key = ['channels', props.channelId, 'seedance-assets']
  const path = `/api/channel/${props.channelId}/seedance_assets`
  const status = useQuery({
    queryKey: key,
    enabled: props.channelId !== null,
    queryFn: async () =>
      requireServerSuccess((await api.get<AssetResponse>(path)).data).data,
  })
  const verify = useMutation({
    mutationFn: async () =>
      requireServerSuccess(
        (await api.post<AssetResponse>(`${path}/retry`)).data
      ).data,
    onSettled: () => client.invalidateQueries({ queryKey: key }),
  })
  const states: Record<string, string> = {
    uninitialized: t('Default group will be created on the first upload'),
    unavailable: t('Asset management is unavailable'),
    verification_required: t('Verification required'),
    ready: t('Ready'),
    provisioning: t('Initializing'),
    conflict: t(
      'The upstream asset group is already assigned to another channel'
    ),
    error: t('Seedance asset initialization failed'),
  }
  const options = [
    { value: 'auto', label: t('Auto') },
    { value: 'kopix', label: 'Kopix' },
    { value: 'disabled', label: t('Disabled') },
  ]
  return (
    <div className='space-y-2'>
      <FormField
        control={props.form.control}
        name='seedance_asset_protocol'
        render={({ field }) => (
          <FormItem>
            <FormLabel>{t('Seedance asset protocol')}</FormLabel>
            <Select
              disabled={props.locked}
              value={field.value || 'auto'}
              items={options}
              onValueChange={(value) =>
                field.onChange(value === 'auto' ? '' : value)
              }
            >
              <FormControl>
                <SelectTrigger ref={field.ref} onBlur={field.onBlur}>
                  <SelectValue />
                </SelectTrigger>
              </FormControl>
              <SelectContent>
                <SelectGroup>
                  {options.map((option) => (
                    <SelectItem key={option.value} value={option.value}>
                      {option.label}
                    </SelectItem>
                  ))}
                </SelectGroup>
              </SelectContent>
            </Select>
            <FormMessage />
          </FormItem>
        )}
      />
      {props.channelId !== null && (
        <div
          className='flex flex-wrap items-center gap-2 text-sm'
          aria-live='polite'
        >
          {status.data && (
            <span>{states[status.data.state] ?? status.data.state}</span>
          )}
          {status.data?.last_request_id && (
            <span>
              {t('Request ID')} <code>{status.data.last_request_id}</code>
            </span>
          )}
          {status.isError && (
            <span>{t('Unable to read Seedance asset channel')}</span>
          )}
          {verify.isError && (
            <span>{t('Seedance asset initialization failed')}</span>
          )}
          {props.canOperate && status.data?.protocol === 'kopix' && (
            <Button
              type='button'
              size='sm'
              variant='outline'
              disabled={verify.isPending || props.form.formState.isDirty}
              onClick={() => verify.mutate()}
            >
              {t('Verify default asset group')}
            </Button>
          )}
        </div>
      )}
    </div>
  )
}
