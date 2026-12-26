import { useFormContext } from 'react-hook-form'
import { useTranslation } from 'react-i18next'

import {
  FormControl,
  FormDescription,
  FormField,
  FormItem,
  FormLabel,
  FormMessage,
} from '@/components/ui/form'
import { Input } from '@/components/ui/input'

import { SettingsCard } from '../components/settings-card'
import {
  SettingsControlChildren,
  SettingsSwitchField,
} from '../components/settings-form-layout'
import type { RoutingPolicyFormValues } from './routing-form'

export function ClaudeRecoverySection() {
  const { t } = useTranslation()
  const form = useFormContext<RoutingPolicyFormValues>()
  return (
    <SettingsCard
      title={t('Claude conversation recovery')}
      className='shadow-none'
    >
      <FormField
        control={form.control}
        name='claude_recovery.enabled'
        render={({ field }) => (
          <SettingsSwitchField
            controlId={field.name}
            checked={field.value}
            onCheckedChange={field.onChange}
            label={t('Recover automatically from thinking signature errors')}
            description={t(
              'If the upstream rejects a thinking signature, the gateway retries once on the same channel using the visible conversation. This may rewrite the prompt cache. Pending tool calls are never replayed.'
            )}
          />
        )}
      />
      <SettingsControlChildren className='mt-3'>
        <FormField
          control={form.control}
          name='claude_recovery.channel_ids'
          render={({ field }) => (
            <FormItem>
              <FormLabel>{t('Recovery channel IDs')}</FormLabel>
              <FormControl>
                <Input {...field} />
              </FormControl>
              <FormDescription>
                {t('Separate IDs with commas. Leave blank for all channels.')}
              </FormDescription>
              <FormMessage />
            </FormItem>
          )}
        />
      </SettingsControlChildren>
    </SettingsCard>
  )
}
